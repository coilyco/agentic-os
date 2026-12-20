package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The decisions kind: items with options, told to the seat as they are made, with
// defaults the daemon applies at a deadline. See references/page-typed.md.

const (
	pageKindDecisions = "decisions"
	decisionKeyPrefix = "d."

	maxDecisions       = 100
	maxDecisionOptions = 8

	// byDefault marks an answer the daemon wrote at the deadline.
	byDefault = "default"
)

type decisionOption struct {
	ID          string `json:"id" jsonschema:"1 to 40 of letters, digits, _ and -"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

type decisionItem struct {
	ID          string           `json:"id" jsonschema:"unique on the page, 1 to 40 of letters, digits, _ and -"`
	Title       string           `json:"title" jsonschema:"what is being decided, one line"`
	Detail      string           `json:"detail,omitempty" jsonschema:"markdown under the title"`
	Options     []decisionOption `json:"options,omitempty" jsonschema:"1 to 8. Omitted means approve, reject and defer"`
	Recommended string           `json:"recommended,omitempty" jsonschema:"the id of the option you recommend"`
	Default     string           `json:"default,omitempty" jsonschema:"the id of the option applied if the deadline passes undecided. Needs spec.deadline"`
	AllowCustom bool             `json:"allow_custom,omitempty" jsonschema:"the owner may type a decision of their own"`
}

func (i decisionItem) options() []decisionOption {
	if len(i.Options) > 0 {
		return i.Options
	}
	return []decisionOption{{ID: "approve", Label: "Approve"}, {ID: "reject", Label: "Reject"}, {ID: "defer", Label: "Defer"}}
}

func (i decisionItem) has(option string) bool {
	return slices.ContainsFunc(i.options(), func(o decisionOption) bool { return o.ID == option })
}

// decisionAnswer is the value of a d.<id> key.
type decisionAnswer struct {
	Option string `json:"option,omitempty"`
	Custom string `json:"custom,omitempty"`
	Note   string `json:"note,omitempty"`
	By     string `json:"by,omitempty"`
}

func (a decisionAnswer) decided() bool { return a.Option != "" || a.Custom != "" }

func decisionOf(entry storeEntry) decisionAnswer {
	var answer decisionAnswer
	if entry.Value != nil && !entry.deleted() {
		_ = json.Unmarshal(entry.Value, &answer)
	}
	return answer
}

func (s typedSpec) deadline() (time.Time, bool) {
	at, err := time.Parse(time.RFC3339, s.Deadline)
	return at, err == nil
}

func (s typedSpec) item(id string) (decisionItem, bool) {
	at := slices.IndexFunc(s.Items, func(i decisionItem) bool { return i.ID == id })
	if at < 0 {
		return decisionItem{}, false
	}
	return s.Items[at], true
}

func (s typedSpec) validateDecisions(now time.Time) error {
	switch {
	case len(s.Items) == 0:
		return errors.New("a decision list needs at least one item")
	case len(s.Items) > maxDecisions:
		return fmt.Errorf("a decision list takes at most %d items", maxDecisions)
	}
	if s.Deadline != "" {
		at, ok := s.deadline()
		if !ok {
			return errors.New("the deadline is an RFC3339 time, as 2026-12-21T17:00:00Z")
		}
		if !at.After(now) {
			return fmt.Errorf("the deadline %s has passed", s.Deadline)
		}
	}
	seen := map[string]bool{}
	for number, item := range s.Items {
		label := fmt.Sprintf("item %d", number+1)
		if err := typedID(seen, label, item.ID); err != nil {
			return err
		}
		if err := typedLine(label+" title", item.Title); err != nil {
			return err
		}
		if utf8.RuneCountInString(item.Detail) > maxPageText {
			return fmt.Errorf("%s detail is over %d characters", label, maxPageText)
		}
		if len(item.Options) > maxDecisionOptions {
			return fmt.Errorf("%s takes at most %d options", label, maxDecisionOptions)
		}
		options := map[string]bool{}
		for _, option := range item.Options {
			if err := typedID(options, label+" option", option.ID); err != nil {
				return err
			}
			if err := typedLine(label+" option label", option.Label); err != nil {
				return err
			}
			if err := lineTooLong(label+" option description", option.Description); err != nil {
				return err
			}
		}
		for name, id := range map[string]string{"recommended": item.Recommended, "default": item.Default} {
			if id != "" && !item.has(id) {
				return fmt.Errorf("%s: %s %q is not one of its options", label, name, id)
			}
		}
		if item.Default != "" && s.Deadline == "" {
			return fmt.Errorf("%s has a default, and the page has no deadline to apply it at", label)
		}
	}
	return nil
}

// check holds a decision to its item. held is what the key has now, since only the
// daemon makes a default, and a writer may carry one over only unchanged.
func (i decisionItem) check(value json.RawMessage, by string, held storeEntry) error {
	var answer decisionAnswer
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil {
		return badValue("%s takes {option or custom, note?, by?}", i.ID)
	}
	earlier := decisionOf(held)
	switch {
	case answer.Option != "" && answer.Custom != "":
		return badValue("%s takes an option or custom words, not both", i.ID)
	case answer.Option != "" && !i.has(answer.Option):
		return badValue("%s has no option %q", i.ID, answer.Option)
	case answer.Custom != "" && !i.AllowCustom:
		return badValue("%s takes no custom decision", i.ID)
	case utf8.RuneCountInString(answer.Custom) > maxPageLine, utf8.RuneCountInString(answer.Note) > maxPageLine:
		return badValue("%s: custom and note are at most %d characters", i.ID, maxPageLine)
	case answer.By == byDefault && earlier.By == byDefault && earlier.Option == answer.Option && answer.Custom == "":
		return nil
	case answer.By != "" && (by != byPerson || answer.By != byPerson):
		return badValue("%s: by is %q from the owner's page and otherwise absent", i.ID, byPerson)
	}
	return nil
}

// decisionText is one decision on one line.
func decisionText(answer decisionAnswer) string {
	text := "undecided"
	switch {
	case answer.Option != "":
		text = answer.Option
	case answer.Custom != "":
		quoted, _ := json.Marshal(answer.Custom)
		text = "custom " + string(quoted)
	}
	if note := strings.TrimSpace(answer.Note); note != "" {
		quoted, _ := json.Marshal(note)
		text += ", note " + string(quoted)
	}
	if answer.By == byDefault {
		text += " (default)"
	}
	return text
}

// scheduleDecisionLocked groups the decisions of one window into one typed line, so
// thirty taps are not thirty lines. Caller holds apps.mu.
func (d *daemon) scheduleDecisionLocked(entry *artifactEntry, store *pageStore, key string) {
	if store.decided != nil {
		store.decided.keys[key] = true
		return
	}
	window := &answerNotice{keys: map[string]bool{key: true}}
	store.decided = window
	id := entry.ID
	window.timer = time.AfterFunc(answerNoticeDelay, func() {
		defer d.guard("page decisions")
		d.apps.mu.Lock()
		current := d.apps.artifacts[id]
		if store.decided != window || current == nil || current.Typed == nil {
			d.apps.mu.Unlock()
			return
		}
		store.decided = nil
		body := "decided. Read it all with read_typed_page " + id +
			current.Typed.answerLines(store.Entries, func(key string) bool { return window.keys[key] })
		d.apps.mu.Unlock()
		d.typeAsOwner(id, body)
	})
}

// stopWindow drops a window not yet typed. Caller holds apps.mu.
func (p *pageStore) stopWindow() {
	if p.decided != nil {
		p.decided.timer.Stop()
		p.decided = nil
	}
}

// fireDeadlines applies the defaults of each decision list whose deadline has passed,
// once, on the wall clock, so one that passed while the daemon was down still fires.
func (d *daemon) fireDeadlines(now time.Time) {
	if d.requireDurable() != nil {
		return
	}
	lines := map[string]string{}
	d.apps.mu.Lock()
	for id, entry := range d.apps.artifacts {
		if entry.Typed == nil || entry.Typed.DeadlinePassed {
			continue
		}
		if at, ok := entry.Typed.Spec.deadline(); !ok || now.Before(at) {
			continue
		}
		entry.Typed.DeadlinePassed = true
		if body := d.applyDefaultsLocked(entry); body != "" {
			lines[id] = body
		}
		d.persistArtifact(entry)
	}
	d.apps.mu.Unlock()
	for id, body := range lines {
		d.typeAsDaemon(id, body)
	}
}

// applyDefaultsLocked writes the default of each undecided item, and says what it did,
// empty when nothing was undecided. Caller holds apps.mu.
func (d *daemon) applyDefaultsLocked(entry *artifactEntry) string {
	store := d.storeLocked(entry.ID)
	var applied, open []string
	for _, item := range entry.Typed.Spec.Items {
		key := decisionKeyPrefix + item.ID
		answer := decisionOf(store.Entries[key])
		if answer.decided() {
			continue
		}
		if item.Default == "" {
			open = append(open, item.ID)
			continue
		}
		answer.Option, answer.By = item.Default, byDefault
		value, err := json.Marshal(answer)
		if err != nil {
			continue
		}
		d.setStoreLocked(entry, key, value)
		applied = append(applied, "\n"+item.ID+": "+decisionText(answer))
	}
	if len(applied) == 0 && len(open) == 0 {
		return ""
	}
	if len(open) == 0 {
		d.stopWaitingLocked(entry)
	}
	body := fmt.Sprintf("its deadline %s passed. Read it all with read_typed_page %s%s",
		entry.Typed.Spec.Deadline, entry.ID, strings.Join(applied, ""))
	if len(open) > 0 {
		body += "\nstill open, with no default: " + strings.Join(open, ", ")
	}
	return body
}
