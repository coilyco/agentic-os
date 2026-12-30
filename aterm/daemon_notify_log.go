package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// notifyReplayFeature is how a client knows the daemon keeps each notify and replays
// the unseen ones on subscribe (COI-6389). See references/seat-state.md.
const (
	notifyReplayFeature = "notify_replay"
	notifyLogFeature    = "notify_log"
	notifyLogFile       = "notifications.json"
	notifyLogFormat     = "aterm.notifications.v1"
	// notifyLogKeep and notifyLogLife bound the log: newest 200, nothing past 7 days.
	notifyLogKeep = 200
	notifyLogLife = 7 * 24 * time.Hour
)

// loggedNotify is one kept notify and whether a person has opened or cleared it.
type loggedNotify struct {
	notifyEvent
	Seen bool `json:"seen,omitempty"`
}

type notifyLogRecord struct {
	Format  string         `json:"format"`
	Notices []loggedNotify `json:"notices"`
}

// notifyLog holds every notify for a person who was not attached when it was sent. An
// empty path keeps it in memory, and now is a var for tests.
type notifyLog struct {
	mu      sync.Mutex
	path    string
	entries []loggedNotify
	now     func() time.Time
}

func (l *notifyLog) clock() time.Time {
	if l.now != nil {
		return l.now()
	}
	return time.Now()
}

func (l *notifyLog) load(path string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.path, l.entries = path, nil
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var record notifyLogRecord
	if err := json.Unmarshal(raw, &record); err != nil || record.Format != notifyLogFormat {
		return fmt.Errorf("%s is not an %s record", path, notifyLogFormat)
	}
	l.entries = l.trimLocked(record.Notices)
	return nil
}

// trimLocked drops what is past its life, then keeps the newest notifyLogKeep.
func (l *notifyLog) trimLocked(entries []loggedNotify) []loggedNotify {
	cutoff := l.clock().Add(-notifyLogLife)
	kept := slices.DeleteFunc(slices.Clone(entries), func(each loggedNotify) bool {
		at, err := time.Parse(time.RFC3339, each.At)
		return err != nil || at.Before(cutoff)
	})
	if len(kept) > notifyLogKeep {
		kept = kept[len(kept)-notifyLogKeep:]
	}
	return kept
}

// saveLocked writes next to the pins: a temp file and a rename, at 0600.
func (l *notifyLog) saveLocked(next []loggedNotify) error {
	if l.path != "" {
		encoded, err := json.Marshal(notifyLogRecord{Format: notifyLogFormat, Notices: next})
		if err == nil {
			err = os.MkdirAll(filepath.Dir(l.path), 0o700)
		}
		if err == nil {
			err = writeFileAtomic(l.path, encoded, 0o600)
		}
		if err != nil {
			return fmt.Errorf("could not keep the notifications: %w", err)
		}
	}
	l.entries = next
	return nil
}

func (l *notifyLog) add(event notifyEvent) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.saveLocked(l.trimLocked(append(slices.Clone(l.entries), loggedNotify{notifyEvent: event})))
}

// markSeen marks one notice seen for every client and returns what is still unseen. An
// id the log does not hold changes nothing.
func (l *notifyLog) markSeen(id string) ([]notifyEvent, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := l.trimLocked(l.entries)
	changed := false
	for i := range next {
		if next[i].ID == id && !next[i].Seen {
			next[i].Seen, changed = true, true
		}
	}
	if changed {
		if err := l.saveLocked(next); err != nil {
			return unseenOf(l.entries), err
		}
	}
	return unseenOf(next), nil
}

func (l *notifyLog) unseen() []notifyEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	return unseenOf(l.trimLocked(l.entries))
}

// history is every kept notify newest first, and the ids among them a person has seen.
func (l *notifyLog) history() ([]notifyEvent, []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.trimLocked(l.entries)
	pings, seen := make([]notifyEvent, 0, len(kept)), []string{}
	for _, each := range slices.Backward(kept) {
		pings = append(pings, each.notifyEvent)
		if each.Seen {
			seen = append(seen, each.ID)
		}
	}
	return pings, seen
}

// notifyLogFrame is `notify_log`, the whole kept history for a notifications page. It
// only reads, so any attached client may ask.
func (d *daemon) notifyLogFrame(cl *client, message frame) error {
	pings, seen := d.notifyLog.history()
	return cl.c.write(frame{Type: "notify_log", ID: message.ID, Pings: &pings, SeenIDs: &seen})
}

func unseenOf(entries []loggedNotify) []notifyEvent {
	out := []notifyEvent{}
	for _, each := range entries {
		if !each.Seen {
			out = append(out, each.notifyEvent)
		}
	}
	return out
}

// noticeSeenFrame is `notice_seen`, a person opening or clearing one note. It answers
// the unseen list and tells every other client the same, so a clear shows everywhere.
func (d *daemon) noticeSeenFrame(cl *client, message frame) error {
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot clear a notice for the person"); err != nil {
		return err
	}
	if message.NotifyID == "" {
		return withExit(exitUsage, errors.New("notice_seen needs the notice id in notify_id"))
	}
	unseen, err := d.notifyLog.markSeen(message.NotifyID)
	if err != nil {
		return err
	}
	d.broadcast(frame{Type: "notice_seen", Unseen: unseen})
	return cl.c.write(frame{Type: "notice_seen", ID: message.ID, Unseen: unseen})
}

// keepAndShowNotice keeps a notice and offers it to attached clients under noticeMu, so
// a client subscribing meanwhile gets it from its replay or from here, never both.
func (d *daemon) keepAndShowNotice(event notifyEvent) error {
	d.noticeMu.Lock()
	defer d.noticeMu.Unlock()
	err := d.notifyLog.add(event)
	d.broadcast(frame{Type: "notify", Notify: &event})
	return err
}

// replayNotices sends a new subscriber every unseen notice, oldest first. The replay
// flag tells it to skip the chime and the system notice it showed when the ping was live.
func (d *daemon) replayNotices(cl *client, unseen []notifyEvent) error {
	for _, event := range unseen {
		if err := cl.c.write(frame{Type: "notify", Notify: &event, Replay: true}); err != nil {
			return err
		}
	}
	return nil
}
