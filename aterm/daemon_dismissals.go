package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// pageDismissalsFeature says the daemon holds the pages a person dismissed, shared by its
// clients (COI-4804). See references/page-dismissals.md.
const (
	pageDismissalsFeature = "page-dismissals"
	pageDismissalsFile    = "page-dismissals.json"
	pageDismissalsFormat  = "aterm.page-dismissals.v1"
	// maxPageDismissals bounds the set, the oldest decision going first.
	maxPageDismissals = 1024
)

// dismissibleID is an artifact id or a pages host's pg_ id.
var dismissibleID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// pageDismissal is the newest decision about one page. A restore is kept too, so a
// device still holding the older dismissal cannot bring it back.
type pageDismissal struct {
	PageID    string    `json:"page_id"`
	At        time.Time `json:"at"`
	Dismissed bool      `json:"dismissed"`
}

// dismissalStore holds one decision per page and the file they persist in. An empty
// path keeps them in memory.
type dismissalStore struct {
	mu   sync.Mutex
	path string
	set  map[string]pageDismissal
}

type dismissalsRecord struct {
	Format     string          `json:"format"`
	Dismissals []pageDismissal `json:"dismissals"`
}

func (p *dismissalStore) load(path string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.path, p.set = path, map[string]pageDismissal{}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var record dismissalsRecord
	if err := json.Unmarshal(raw, &record); err != nil || record.Format != pageDismissalsFormat {
		return fmt.Errorf("%s is not an %s record", path, pageDismissalsFormat)
	}
	for _, each := range record.Dismissals {
		if dismissibleID.MatchString(each.PageID) && !each.At.IsZero() {
			p.set[each.PageID] = each
		}
	}
	return nil
}

// sorted lists a set oldest first.
func sorted(set map[string]pageDismissal) []pageDismissal {
	out := make([]pageDismissal, 0, len(set))
	for _, each := range set {
		out = append(out, each)
	}
	slices.SortFunc(out, func(a, b pageDismissal) int {
		if order := a.At.Compare(b.At); order != 0 {
			return order
		}
		return strings.Compare(a.PageID, b.PageID)
	})
	return out
}

func (p *dismissalStore) snapshot() []pageDismissal {
	p.mu.Lock()
	defer p.mu.Unlock()
	return sorted(p.set)
}

// apply runs change on a copy of the set, keeps it when change says it moved, and
// returns the set as it now stands.
func (p *dismissalStore) apply(change func(map[string]pageDismissal) bool) ([]pageDismissal, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	next := map[string]pageDismissal{}
	for id, each := range p.set {
		next[id] = each
	}
	if !change(next) {
		return sorted(p.set), false, nil
	}
	kept := sorted(next)
	if len(kept) > maxPageDismissals {
		for _, old := range kept[:len(kept)-maxPageDismissals] {
			delete(next, old.PageID)
		}
		kept = kept[len(kept)-maxPageDismissals:]
	}
	if p.path != "" {
		encoded, err := json.Marshal(dismissalsRecord{Format: pageDismissalsFormat, Dismissals: kept})
		if err == nil {
			err = os.MkdirAll(filepath.Dir(p.path), 0o700)
		}
		if err == nil {
			err = writeFileAtomic(p.path, encoded, 0o600)
		}
		if err != nil {
			return sorted(p.set), false, fmt.Errorf("could not keep the dismissed pages: %w", err)
		}
	}
	p.set = next
	return kept, true, nil
}

// decide records what a person, or a new ask, just said about one page.
func decide(id string, dismissed bool, now time.Time) func(map[string]pageDismissal) bool {
	return func(set map[string]pageDismissal) bool {
		set[id] = pageDismissal{PageID: id, At: now, Dismissed: dismissed}
		return true
	}
}

// merge takes a device's decisions, the later winning and a tie keeping the daemon's. A
// time ahead of this clock reads as now, so it cannot outlast every later decision.
func merge(incoming []pageDismissal, now time.Time) func(map[string]pageDismissal) bool {
	return func(set map[string]pageDismissal) bool {
		moved := false
		for _, each := range incoming {
			if !dismissibleID.MatchString(each.PageID) || each.At.IsZero() {
				continue
			}
			each.At = each.At.UTC()
			if each.At.After(now) {
				each.At = now
			}
			if held, ok := set[each.PageID]; !ok || each.At.After(held.At) {
				set[each.PageID], moved = each, true
			}
		}
		return moved
	}
}

// restoreDismissed brings back a dismissed page that asks for the person again.
func (d *daemon) restoreDismissed(id string) {
	now := time.Now().UTC()
	set, moved, err := d.dismissals.apply(func(set map[string]pageDismissal) bool {
		if held, ok := set[id]; !ok || !held.Dismissed {
			return false
		}
		return decide(id, false, now)(set)
	})
	if err != nil {
		d.logf("page %s waits and stays dismissed: %v", id, err)
	}
	if moved {
		d.broadcast(frame{Type: "page_dismissals", Dismissals: &set})
		d.kickDismissals()
	}
}

// dismissalFrame is `page_dismiss`, a person dismissing or restoring one page, and
// `page_dismissals_merge`, a device's own decisions moving over.
func (d *daemon) dismissalFrame(cl *client, message frame) error {
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot dismiss a page for the person"); err != nil {
		return err
	}
	now := time.Now().UTC()
	var change func(map[string]pageDismissal) bool
	switch message.Type {
	case "page_dismiss":
		if !dismissibleID.MatchString(message.PageID) {
			return withExit(exitUsage, errors.New("page_dismiss needs a page id in page_id"))
		}
		change = decide(message.PageID, message.Dismissed == nil || *message.Dismissed, now)
	case "page_dismissals_merge":
		if message.Dismissals == nil {
			return withExit(exitUsage, errors.New("page_dismissals_merge needs dismissals"))
		}
		change = merge(*message.Dismissals, now)
	}
	set, moved, err := d.dismissals.apply(change)
	if err != nil {
		return err
	}
	// A client merges on every attach, so only a change is news to the others.
	if moved {
		d.broadcast(frame{Type: "page_dismissals", Dismissals: &set})
		d.kickDismissals()
	}
	return cl.c.write(frame{Type: "page_dismissals", ID: message.ID, Dismissals: &set})
}
