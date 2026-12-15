package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"
)

// A note is a short message a seat leaves, kept until a person dismisses it (COI-5213).
// See .agents/skills/tooling-aterm-client/references/notes.md.
const (
	notesFeature = "notes"
	notesFile    = "notes.json"
	notesFormat  = "aterm.notes.v1"
	// maxNoteUnits is Android's own ceiling: Notification.MAX_CHARSEQUENCE_LENGTH is 1024,
	// applied to BigTextStyle.bigText, and it counts UTF-16 code units, so this does too.
	maxNoteUnits = 1024
	// maxNotes bounds the set, the oldest note going first.
	maxNotes = 64
	// maxNotePushBytes keeps one push under Web Push's 3993-byte record (pushMaxPlain),
	// with room to spare. FCM's 4000-byte data ceiling is the broker's to hold.
	maxNotePushBytes = 3600
)

// noteID is what a note_dismiss names.
var noteID = regexp.MustCompile(`^[a-z0-9]{8,32}$`)

// noteRecord is one note as clients and the store hold it.
type noteRecord struct {
	ID       string `json:"id"`
	Session  string `json:"session"`
	Role     string `json:"role"`
	Identity string `json:"identity"`
	Text     string `json:"text"`
	At       string `json:"at"`
}

type notesDocument struct {
	Format string       `json:"format"`
	Notes  []noteRecord `json:"notes"`
}

// noteStore holds the live notes, oldest first, and the file they persist in. An empty
// path keeps them in memory.
type noteStore struct {
	mu    sync.Mutex
	path  string
	notes []noteRecord
}

func (s *noteStore) load(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.path, s.notes = path, nil
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var document notesDocument
	if err := json.Unmarshal(raw, &document); err != nil || document.Format != notesFormat {
		return fmt.Errorf("%s is not an %s record", path, notesFormat)
	}
	for _, each := range document.Notes {
		if noteID.MatchString(each.ID) && each.Text != "" {
			s.notes = append(s.notes, each)
		}
	}
	if over := len(s.notes) - maxNotes; over > 0 {
		s.notes = s.notes[over:]
	}
	return nil
}

// newestFirst is the order clients draw the stack in. Caller holds mu.
func (s *noteStore) newestFirst() []noteRecord {
	out := make([]noteRecord, len(s.notes))
	for index, each := range s.notes {
		out[len(s.notes)-1-index] = each
	}
	return out
}

func (s *noteStore) snapshot() []noteRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.newestFirst()
}

// save writes the set. Caller holds mu.
func (s *noteStore) save(notes []noteRecord) error {
	if s.path == "" {
		return nil
	}
	encoded, err := json.Marshal(notesDocument{Format: notesFormat, Notes: notes})
	if err == nil {
		err = os.MkdirAll(filepath.Dir(s.path), 0o700)
	}
	if err == nil {
		err = writeFileAtomic(s.path, encoded, 0o600)
	}
	if err != nil {
		return fmt.Errorf("could not keep the notes: %w", err)
	}
	return nil
}

// add keeps a note, dropping the oldest past maxNotes. The set is untouched on a write
// failure, so a note the seat was told failed is not shown either.
func (s *noteStore) add(note noteRecord) ([]noteRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := append(append([]noteRecord(nil), s.notes...), note)
	if over := len(next) - maxNotes; over > 0 {
		next = next[over:]
	}
	if err := s.save(next); err != nil {
		return nil, err
	}
	s.notes = next
	return s.newestFirst(), nil
}

// remove drops one note and reports whether it was held.
func (s *noteStore) remove(id string) ([]noteRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make([]noteRecord, 0, len(s.notes))
	for _, each := range s.notes {
		if each.ID != id {
			next = append(next, each)
		}
	}
	if len(next) == len(s.notes) {
		return s.newestFirst(), false, nil
	}
	if err := s.save(next); err != nil {
		return nil, false, err
	}
	s.notes = next
	return s.newestFirst(), true, nil
}

// noteUnits is the length Android counts: UTF-16 code units.
func noteUnits(text string) int { return len(utf16.Encode([]rune(text))) }

// cleanNote keeps a note's line breaks and drops the control and format characters a
// lock screen would draw as boxes.
func cleanNote(text string) string {
	text = strings.ToValidUTF8(text, "")
	var b strings.Builder
	for _, r := range strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n") {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// clipUnits cuts text to at most limit UTF-16 units without splitting a character, and
// marks the cut.
func clipUnits(text string, limit int) string {
	if noteUnits(text) <= limit {
		return text
	}
	runes := []rune(text)
	for len(runes) > 0 && noteUnits(string(runes))+1 > limit {
		runes = runes[:len(runes)-1]
	}
	return strings.TrimRightFunc(string(runes), unicode.IsSpace) + "…"
}

// noteResult is what send_note answers.
type noteResult struct {
	ID      string `json:"id"`
	Session string `json:"session"`
	// Delivered is how many clients show it now, and 0 is not a loss.
	Delivered int `json:"delivered"`
	// Cap is the most text a note holds, in UTF-16 units.
	Cap int `json:"cap"`
}

// sendNote answers `send_note`. Any seat may, since a danger turns up in a worker as
// readily as a coordinator, and the ten-second gap bounds the volume.
func (d *daemon) sendNote(cl *client, message frame) error {
	sender := d.byToken(message.Token)
	if sender == nil {
		return withExit(exitUsage, errors.New("send_note speaks for a session treehouse launched, and this token names no live one"))
	}
	text := cleanNote(message.Text)
	if text == "" {
		return withReason(reasonBadText, withExit(exitUsage, errors.New("a note needs text in it")))
	}
	if units := noteUnits(text); units > maxNoteUnits {
		return withReason(reasonBadText, withExit(exitUsage, fmt.Errorf(
			"a note is at most %d characters, the most Android shows of a push, and this one is %d. "+
				"Put anything longer on a page with publish_page", maxNoteUnits, units)))
	}
	if !d.reserveNotify("note:"+sender.name, time.Now()) {
		return withReason(reasonTooSoon, withExit(exitUsage, errors.New("this seat sent a note a moment ago, so try again after ten seconds")))
	}
	note := noteRecord{ID: randomID(8), Session: sender.name, Role: sender.role, Identity: sender.identity,
		Text: text, At: time.Now().UTC().Format(time.RFC3339)}
	notes, err := d.notes.add(note)
	if err != nil {
		return err
	}
	delivered := d.subscriberCount()
	d.broadcast(frame{Type: "notes", Notes: &notes})
	d.pushNote(note)
	return cl.c.write(frame{Type: "noted", ID: message.ID, NoteID: note.ID, Session: note.Session, Delivered: delivered})
}

// pushNote sends the note out as a push: Web Push to subscribed browsers, and the broker
// event the Android app's FCM message is made from.
func (d *daemon) pushNote(note noteRecord) {
	who := cmpOr(note.Identity, note.Session)
	payload := pushPayload{
		Kind: "note", Session: note.Session, Role: note.Role, Identity: note.Identity,
		Title: cleanLine(who+" sent a note", maxNotifyTitle), Body: note.Text, Tag: "treehouse-note-" + note.ID,
	}
	d.users.NotifyPush(fitPush(payload))
}

// fitPush shortens a payload's body until its JSON fits one push record.
func fitPush(payload pushPayload) pushPayload {
	for {
		raw, err := json.Marshal(payload)
		if err != nil || len(raw) <= maxNotePushBytes {
			return payload
		}
		runes := []rune(payload.Body)
		if len(runes) < 2 {
			return payload
		}
		payload.Body = string(runes[:len(runes)*3/4]) + "…"
	}
}

func cmpOr(first, second string) string {
	if first != "" {
		return first
	}
	return second
}

// noteDismissFrame is `note_dismiss`, a person putting one note away. Never a seat: a
// process inside a session cannot clear what another seat left for the person.
func (d *daemon) noteDismissFrame(cl *client, message frame) error {
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot dismiss a note for the person"); err != nil {
		return err
	}
	if !noteID.MatchString(message.NoteID) {
		return withExit(exitUsage, errors.New("note_dismiss needs a note id in note_id"))
	}
	notes, removed, err := d.notes.remove(message.NoteID)
	if err != nil {
		return err
	}
	if removed {
		d.broadcast(frame{Type: "notes", Notes: &notes})
	}
	return cl.c.write(frame{Type: "notes", ID: message.ID, Notes: &notes})
}

// loadNotes reads the kept notes beside the ledger.
func (d *daemon) loadNotes(logf func(string, ...any)) {
	if d.ledgerDir == "" {
		return
	}
	if err := d.notes.load(filepath.Join(filepath.Dir(d.ledgerDir), notesFile)); err != nil {
		logf("no note is kept: %v", err)
	}
}
