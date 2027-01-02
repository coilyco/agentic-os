package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A typed page is published as data: the daemon renders it, checks every store write
// and tells a seat on Submit (COI-5572): references/page-typed.md, tooling-aterm-client.

// typedPageFeature is in welcome beside page-store.
const typedPageFeature = "typed-page"

const (
	pageKindChecklist = "checklist"
	pageKindForm      = "form"

	checklistKeyPrefix = "c."
	formKeyPrefix      = "f."
	// receiptKey is the daemon's own: how the last submit was delivered.
	receiptKey = "receipt"

	maxChecklistItems = 120
	maxFormFields     = 60
	maxFieldOptions   = 50

	reasonBadValue = "bad_value"

	fieldText     = "text"
	fieldLongText = "longtext"
	fieldNumber   = "number"
	fieldDate     = "date"
	fieldBool     = "bool"
	fieldChoice   = "choice"

	typedOpen      = "open"
	typedSubmitted = "submitted"
)

var typedIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

type checklistItem struct {
	ID       string `json:"id" jsonschema:"unique on the page, 1 to 40 of letters, digits, _ and -"`
	Text     string `json:"text" jsonschema:"what the owner is checking, one line"`
	Inferred bool   `json:"inferred,omitempty" jsonschema:"you inferred this item rather than reading it from a source, shown as a badge"`
}

type checklistGroup struct {
	Heading string          `json:"heading,omitempty"`
	Items   []checklistItem `json:"items"`
}

type formField struct {
	ID       string   `json:"id" jsonschema:"unique on the page, 1 to 40 of letters, digits, _ and -"`
	Label    string   `json:"label"`
	Type     string   `json:"type" jsonschema:"text, longtext, number, date (YYYY-MM-DD), bool (a tick box) or choice"`
	Hint     string   `json:"hint,omitempty" jsonschema:"a line of help under the field"`
	Required bool     `json:"required,omitempty" jsonschema:"Submit stays off until it is filled. A required bool must be ticked"`
	Options  []string `json:"options,omitempty" jsonschema:"the choices of a choice field, up to 50"`
}

// typedSpec is what a seat publishes. A kind uses its own list and no other.
type typedSpec struct {
	Sections []formSection    `json:"sections,omitempty" jsonschema:"markdown context, each with an optional heading, and before: the group or field number it sits above, or 0 or absent for the top"`
	Groups   []checklistGroup `json:"groups,omitempty" jsonschema:"checklist only: groups of items, 120 items in all"`
	Fields   []formField      `json:"fields,omitempty" jsonschema:"form only: up to 60 fields"`
	Items    []decisionItem   `json:"items,omitempty" jsonschema:"decisions only: up to 100 items"`
	Deadline string           `json:"deadline,omitempty" jsonschema:"decisions only: an RFC3339 UTC time when each undecided item takes its default"`
}

// typedPage is what the daemon keeps with the hosted page, to check writes against.
type typedPage struct {
	Kind string    `json:"kind"`
	Spec typedSpec `json:"spec"`
	// DeadlinePassed says a decision list's defaults were applied.
	DeadlinePassed bool `json:"deadline_passed,omitempty"`
}

func (p typedPage) validate() error {
	anchors, noun, body := len(p.Spec.Groups), "group", p.Spec.validateChecklist
	switch p.Kind {
	case pageKindChecklist:
		if len(p.Spec.Fields) > 0 {
			return errors.New("a checklist takes groups, not fields")
		}
	case pageKindForm:
		if len(p.Spec.Groups) > 0 {
			return errors.New("a form takes fields, not groups")
		}
		anchors, noun, body = len(p.Spec.Fields), "field", p.Spec.validateForm
	case pageKindDecisions:
		if len(p.Spec.Groups) > 0 || len(p.Spec.Fields) > 0 {
			return errors.New("a decision list takes items, not groups or fields")
		}
		anchors, noun = len(p.Spec.Items), "item"
		body = func() error { return p.Spec.validateDecisions(time.Now()) }
	default:
		return fmt.Errorf("kind is %s, %s or %s, not %q", pageKindChecklist, pageKindDecisions, pageKindForm, p.Kind)
	}
	if p.Kind != pageKindDecisions && (len(p.Spec.Items) > 0 || p.Spec.Deadline != "") {
		return errors.New("only a decision list takes items and a deadline")
	}
	if err := validateSections(p.Spec.Sections, anchors, noun); err != nil {
		return err
	}
	return body()
}

func typedID(seen map[string]bool, label, id string) error {
	if !typedIDPattern.MatchString(id) {
		return fmt.Errorf("%s needs an id matching %s", label, typedIDPattern)
	}
	if seen[id] {
		return fmt.Errorf("%s repeats the id %q", label, id)
	}
	seen[id] = true
	return nil
}

func typedLine(label, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is empty", label)
	}
	return lineTooLong(label, value)
}

func (s typedSpec) validateChecklist() error {
	seen := map[string]bool{}
	for number, group := range s.Groups {
		if len(group.Items) == 0 {
			return fmt.Errorf("group %d has no items", number+1)
		}
		if err := lineTooLong(fmt.Sprintf("group %d heading", number+1), group.Heading); err != nil {
			return err
		}
		for position, item := range group.Items {
			label := fmt.Sprintf("group %d item %d", number+1, position+1)
			if err := typedID(seen, label, item.ID); err != nil {
				return err
			}
			if err := typedLine(label+" text", item.Text); err != nil {
				return err
			}
		}
	}
	switch {
	case len(seen) == 0:
		return errors.New("a checklist needs at least one item")
	case len(seen) > maxChecklistItems:
		return fmt.Errorf("a checklist takes at most %d items", maxChecklistItems)
	}
	return nil
}

func (s typedSpec) validateForm() error {
	switch {
	case len(s.Fields) == 0:
		return errors.New("a form needs at least one field")
	case len(s.Fields) > maxFormFields:
		return fmt.Errorf("a form takes at most %d fields", maxFormFields)
	}
	seen := map[string]bool{}
	for number, field := range s.Fields {
		label := fmt.Sprintf("field %d", number+1)
		if err := typedID(seen, label, field.ID); err != nil {
			return err
		}
		if err := typedLine(label+" label", field.Label); err != nil {
			return err
		}
		if err := lineTooLong(label+" hint", field.Hint); err != nil {
			return err
		}
		switch field.Type {
		case fieldChoice:
			if len(field.Options) == 0 || len(field.Options) > maxFieldOptions {
				return fmt.Errorf("%s takes 1 to %d options", label, maxFieldOptions)
			}
			options := map[string]bool{}
			for _, option := range field.Options {
				if err := typedLine(label+" option", option); err != nil {
					return err
				}
				if options[option] {
					return fmt.Errorf("%s repeats the option %q", label, option)
				}
				options[option] = true
			}
		case fieldText, fieldLongText, fieldNumber, fieldDate, fieldBool:
			if len(field.Options) > 0 {
				return fmt.Errorf("%s is %s, which takes no options", label, field.Type)
			}
		default:
			return fmt.Errorf("%s: type is text, longtext, number, date, bool or choice, not %q", label, field.Type)
		}
	}
	return nil
}

func (p typedPage) keyPrefix() string {
	switch p.Kind {
	case pageKindForm:
		return formKeyPrefix
	case pageKindDecisions:
		return decisionKeyPrefix
	}
	return checklistKeyPrefix
}

func (s typedSpec) field(id string) (formField, bool) {
	at := slices.IndexFunc(s.Fields, func(f formField) bool { return f.ID == id })
	if at < 0 {
		return formField{}, false
	}
	return s.Fields[at], true
}

func (s typedSpec) hasItem(id string) bool {
	return slices.ContainsFunc(s.Groups, func(g checklistGroup) bool {
		return slices.ContainsFunc(g.Items, func(i checklistItem) bool { return i.ID == id })
	})
}

// check holds one write to the spec, by a person or a seat. entries is the store as
// it stands, which a submit is judged against. A null value deletes, and passes.
func (p typedPage) check(key string, value json.RawMessage, by string, entries map[string]storeEntry) error {
	if key == receiptKey {
		return withReason(reasonBadKey, fmt.Errorf("%s is written by the daemon only", receiptKey))
	}
	if value == nil || len(value) > maxStoreValue {
		return nil // the store refuses both in its own words
	}
	if key == questionSubmittedKey {
		if isJSONNull(value) {
			return nil
		}
		var body map[string]any
		if json.Unmarshal(value, &body) != nil || body == nil {
			return badValue("%s takes an object", key)
		}
		return p.checkRequired(entries)
	}
	id, ours := strings.CutPrefix(key, p.keyPrefix())
	if !ours {
		return withReason(reasonBadKey, fmt.Errorf("this %s takes no key %q", p.Kind, key))
	}
	field, isField := p.Spec.field(id)
	item, isItem := p.Spec.item(id)
	known := map[string]bool{pageKindForm: isField, pageKindDecisions: isItem, pageKindChecklist: p.Spec.hasItem(id)}
	if !known[p.Kind] {
		return badValue("this %s has no %q", p.Kind, id)
	}
	switch {
	case isJSONNull(value):
		return nil
	case p.Kind == pageKindChecklist:
		return checkTick(key, value)
	case p.Kind == pageKindDecisions:
		return item.check(value, by, entries[key])
	}
	return field.check(value)
}

func badValue(format string, args ...any) error {
	return withReason(reasonBadValue, fmt.Errorf(format, args...))
}

func checkTick(key string, value json.RawMessage) error {
	var tick struct {
		Checked *bool  `json:"checked"`
		Note    string `json:"note"`
	}
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&tick); err != nil || tick.Checked == nil {
		return badValue("%s takes {checked: bool, note?: string}", key)
	}
	if utf8.RuneCountInString(tick.Note) > maxPageLine {
		return badValue("%s: a note is at most %d characters", key, maxPageLine)
	}
	return nil
}

func (f formField) check(value json.RawMessage) error {
	var got any
	if err := json.Unmarshal(value, &got); err != nil {
		return badValue("%s: the value is not JSON", f.ID)
	}
	switch f.Type {
	case fieldNumber:
		if _, ok := got.(float64); ok {
			return nil
		}
		return badValue("%s takes a number", f.ID)
	case fieldBool:
		if _, ok := got.(bool); ok {
			return nil
		}
		return badValue("%s takes true or false", f.ID)
	}
	text, ok := got.(string)
	switch {
	case !ok:
		return badValue("%s takes a string", f.ID)
	case f.Type == fieldChoice && !slices.Contains(f.Options, text):
		return badValue("%s takes one of its options", f.ID)
	case f.Type == fieldDate:
		if _, err := time.Parse(time.DateOnly, text); err != nil {
			return badValue("%s takes a date as YYYY-MM-DD", f.ID)
		}
	case f.Type == fieldText && utf8.RuneCountInString(text) > maxPageLine:
		return badValue("%s is at most %d characters", f.ID, maxPageLine)
	case f.Type == fieldLongText && utf8.RuneCountInString(text) > maxPageText:
		return badValue("%s is at most %d characters", f.ID, maxPageText)
	}
	return nil
}

// filled says a stored value answers a field: not absent, blank, unticked or empty.
func filled(entry storeEntry) bool {
	if entry.Value == nil || entry.deleted() {
		return false
	}
	var got any
	if json.Unmarshal(entry.Value, &got) != nil {
		return false
	}
	switch value := got.(type) {
	case string:
		return strings.TrimSpace(value) != ""
	case bool:
		return value
	}
	return true
}

func (p typedPage) checkRequired(entries map[string]storeEntry) error {
	var missing []string
	for _, field := range p.Spec.Fields {
		if field.Required && !filled(entries[formKeyPrefix+field.ID]) {
			missing = append(missing, field.ID)
		}
	}
	if len(missing) > 0 {
		return badValue("required fields are empty: %s", strings.Join(missing, ", "))
	}
	return nil
}

// ids are the page's item or field ids, in page order.
func (p typedPage) ids() []string {
	var ids []string
	for _, group := range p.Spec.Groups {
		for _, item := range group.Items {
			ids = append(ids, item.ID)
		}
	}
	for _, field := range p.Spec.Fields {
		ids = append(ids, field.ID)
	}
	for _, item := range p.Spec.Items {
		ids = append(ids, item.ID)
	}
	return ids
}

// answeredKeys are the store keys holding an answer, in page order.
func (p typedPage) answeredKeys(entries map[string]storeEntry) []string {
	var keys []string
	for _, id := range p.ids() {
		if entry, ok := entries[p.keyPrefix()+id]; ok && !entry.deleted() {
			keys = append(keys, p.keyPrefix()+id)
		}
	}
	return keys
}

// answerText is one answer on one line: values are JSON, so none can start a line.
func (p typedPage) answerText(value json.RawMessage) string {
	if p.Kind == pageKindDecisions {
		return decisionText(decisionOf(storeEntry{Value: value}))
	}
	var tick struct {
		Checked bool   `json:"checked"`
		Note    string `json:"note"`
	}
	if p.Kind == pageKindChecklist && json.Unmarshal(value, &tick) == nil {
		text := "unchecked"
		if tick.Checked {
			text = "checked"
		}
		if note := strings.TrimSpace(tick.Note); note != "" {
			quoted, _ := json.Marshal(note)
			text += ", note " + string(quoted)
		}
		return text
	}
	var compact bytes.Buffer
	if json.Compact(&compact, value) != nil {
		return "unreadable"
	}
	return compact.String()
}

// answerLines are `id: value` lines in page order, up to the message cap, for the keys
// wanted. It marks what a seat filled, since the owner did not type it.
func (p typedPage) answerLines(entries map[string]storeEntry, wanted func(string) bool) string {
	var b strings.Builder
	keys := slices.DeleteFunc(p.answeredKeys(entries), func(key string) bool { return !wanted(key) })
	for index, key := range keys {
		entry := entries[key]
		line := "\n" + strings.TrimPrefix(key, p.keyPrefix()) + ": " + p.answerText(entry.Value)
		if entry.By == bySeat && !(p.Kind == pageKindDecisions && decisionOf(entry).By == byDefault) {
			line += " (filled by a seat)"
		}
		if b.Len()+len(line) > messageTextHead-256 {
			fmt.Fprintf(&b, "\n%d more answers are on the page", len(keys)-index)
			break
		}
		b.WriteString(line)
	}
	return b.String()
}

// submitBody is what the seat is typed on a submit.
func (p typedPage) submitBody(page string, entries map[string]storeEntry) string {
	return "submitted. Read it all with read_typed_page " + page + p.answerLines(entries, func(string) bool { return true })
}

// pageReceipt is the value of receiptKey.
type pageReceipt struct {
	At        time.Time `json:"at"`
	Delivered bool      `json:"delivered"`
	To        string    `json:"to,omitempty"`
}

// pageTyped hosts a typed page: validated, rendered and marked waiting.
func (d *daemon) pageTyped(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, errors.New("treectl page speaks for a session treehouse launched, and this token names no live one"))
	}
	if err := d.requireDurable(); err != nil {
		return err
	}
	if err := checkArtifactTitle(message.Title); err != nil {
		return err
	}
	page := typedPage{Kind: message.PageKind}
	if err := json.Unmarshal(message.Form, &page.Spec); err != nil {
		return withExit(exitUsage, fmt.Errorf("the spec does not parse: %w", err))
	}
	if err := page.validate(); err != nil {
		return withExit(exitUsage, err)
	}
	return d.hostSource(cl, s, message, page.render(message.Title), pageForm{typed: &page})
}

// deliverSubmit types the submit into the seat that hears the page, then keeps the
// receipt. It runs before the person's write is answered, so the page reads it next.
func (d *daemon) deliverSubmit(id string) {
	d.apps.mu.Lock()
	entry, err := d.hostedLocked(id)
	if err != nil || entry.Typed == nil {
		d.apps.mu.Unlock()
		return
	}
	body := entry.Typed.submitBody(id, d.storeLocked(id).Entries)
	d.apps.mu.Unlock()

	receipt := pageReceipt{At: time.Now().UTC()}
	receipt.To, receipt.Delivered = d.typeAsOwner(id, body)
	value, err := json.Marshal(receipt)
	if err != nil {
		return
	}
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	if entry, err := d.hostedLocked(id); err == nil {
		d.setStoreLocked(entry, receiptKey, value)
	}
}

// typeAsOwner types what the owner did on a page into the seat that hears it.
func (d *daemon) typeAsOwner(id, body string) (string, bool) {
	seat, title := d.replySeat(id)
	if seat == nil {
		return "", false
	}
	return d.typeInto(seat, "the owner", replyLine(title, body), body)
}

// typeAsDaemon types what the daemon did itself, never under the owner's stamp: a
// default is the seat's own words, and the owner said nothing.
func (d *daemon) typeAsDaemon(id, body string) {
	if seat, title := d.replySeat(id); seat != nil {
		d.typeInto(seat, "aterm daemon", envelope("aterm", "daemon", fmt.Sprintf("page %s %q: %s", id, title, body)), body)
	}
}

// pageSend is the one place a page's words become a pendingSend for target. typeInto
// queues it at once, and a reply to a published page holds it to watch and hand on.
func (d *daemon) pageSend(from, target, text, body string) *pendingSend {
	pending := &pendingSend{
		msg:  peerMessage{ID: randomID(6), From: from, Target: target, Accepted: time.Now().UTC()},
		text: text,
		done: make(chan struct{}), d: d,
		// Only the daemon names the owner here, and a page script cannot.
		direct: from == "the owner",
	}
	pending.shown, pending.cut = bodyHead(body)
	return pending
}

func (d *daemon) typeInto(seat *ptySession, from, text, body string) (string, bool) {
	pending := d.pageSend(from, seat.name, text, body)
	seat.enqueue(pending)
	if pending.snapshot().State == "failed" {
		return "", false
	}
	return seat.name, true
}

// setStoreLocked is the daemon's own write, which the page's rate limit does not count.
// Caller holds apps.mu.
func (d *daemon) setStoreLocked(entry *artifactEntry, key string, value json.RawMessage) {
	store := d.storeLocked(entry.ID)
	store.Rev++
	written := storeEntry{Key: key, Value: value, Rev: store.Rev, UpdatedAt: time.Now().UTC(), By: bySeat}
	store.Entries[key] = written
	d.persistStore(entry.ID, store)
	entry.StoreRev = store.Rev
	d.apps.emit(frame{Type: "page_store_changed", ArtifactID: entry.ID, Rev: store.Rev, Entries: []storeEntry{written}})
}

// typedRead is what read_typed_page returns.
type typedRead struct {
	Page    string                     `json:"page"`
	Kind    string                     `json:"kind"`
	State   string                     `json:"state"`
	Answers map[string]json.RawMessage `json:"answers"`
	Rev     int64                      `json:"rev"`
	Receipt json.RawMessage            `json:"receipt,omitempty"`
}

// typedReadFrom shapes a full page_store reply, answers keyed by item or field id.
func typedReadFrom(page string, reply frame) (typedRead, error) {
	if reply.PageKind == "" {
		return typedRead{}, withExit(exitUsage, fmt.Errorf("%s is not a typed page, so read it with read_page_store", page))
	}
	out := typedRead{Page: page, Kind: reply.PageKind, State: typedOpen, Answers: map[string]json.RawMessage{}, Rev: reply.Rev}
	prefix := typedPage{Kind: reply.PageKind}.keyPrefix()
	for _, entry := range reply.Entries {
		if entry.deleted() {
			continue
		}
		switch id, answer := strings.CutPrefix(entry.Key, prefix); {
		case answer:
			out.Answers[id] = entry.Value
		case entry.Key == questionSubmittedKey:
			out.State = typedSubmitted
		case entry.Key == receiptKey:
			out.Receipt = entry.Value
		}
	}
	return out, nil
}
