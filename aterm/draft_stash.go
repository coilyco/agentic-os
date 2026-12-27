package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Stashing an unsent draft out of a seat's box, so its messages deliver (COI-5489).
// See .agents/skills/tooling-aterm-client/references/draft-stash.md.
const (
	draftStashFeature = "draft-stash"
	// draftStashAfterEnv sets how long an untouched draft waits, 0 for never.
	draftStashAfterEnv = "ATERM_DRAFT_STASH_AFTER"
	// defaultDraftStashAfter is also the age past which any seat may stash, when
	// automatic stashing is off.
	defaultDraftStashAfter = 24 * time.Hour
	draftByAuto            = "auto"
	draftByOperator        = "operator"
	// killPair is Ctrl+K then Ctrl+U, which empties every harness's box a line at a
	// time, quits none when the box is empty, and interrupts no turn.
	killPair     = "\x0b\x15"
	shellExit    = "\x7f"
	maxKillPairs = 600
	// maxSameBox is how many pairs may change nothing before the clear gives up.
	maxSameBox = 8
	// maxKeptPastes and maxKeptPasteBytes bound the pastes remembered for one draft.
	maxKeptPastes     = 16
	maxKeptPasteBytes = 1 << 20
)

// Vars, for tests.
var (
	// draftGone is how long a box reads empty before its draft is over, since a
	// repaint can draw an empty box first.
	draftGone = 5 * time.Second
	// draftRetry holds off an automatic stash that was refused.
	draftRetry = 10 * time.Minute
	// redrawQuiet and redrawWait pace reading the box after a key, redrawMax after a
	// forced repaint.
	redrawQuiet = 80 * time.Millisecond
	redrawWait  = 600 * time.Millisecond
	redrawMax   = 3 * time.Second
)

// draftLife is what the daemon knows of the draft now in a box. Caller holds mu.
type draftLife struct {
	since, touched, gone, retry time.Time
	pastes                      []string
	// blind is a box this daemon took over and has not yet seen empty, so its keys
	// may be only the end of what is there.
	blind    bool
	stashing bool
	// saved is what the mail file last took of this.
	saved draftMark
}

type draftMark struct {
	since time.Time
	edits uint64
}

// savedDraft is draftLife as the mail file carries it over a daemon restart, since a
// draft that lost its age on each update would never be a day old.
type savedDraft struct {
	Since   time.Time `json:"since"`
	Touched time.Time `json:"touched"`
	Typed   string    `json:"typed,omitempty"`
	Pastes  []string  `json:"pastes,omitempty"`
	// Lost and Recalled are the key record's own doubts, as keyState holds them.
	Lost     bool `json:"lost,omitempty"`
	Recalled bool `json:"recalled,omitempty"`
	Blind    bool `json:"blind,omitempty"`
}

func (s *ptySession) savedDraftLocked() *savedDraft {
	if s.life.since.IsZero() {
		return nil
	}
	return &savedDraft{Since: s.life.since, Touched: s.life.touched, Typed: string(s.keys.tail), Pastes: s.life.pastes,
		Lost: s.keys.lost, Recalled: s.keys.recalled || s.keys.kept, Blind: s.life.blind}
}

func (s *ptySession) restoreDraftLocked(saved *savedDraft) {
	if saved == nil {
		return
	}
	s.life.since, s.life.touched = saved.Since, saved.Touched
	s.life.pastes, s.life.blind = saved.Pastes, saved.Blind
	// Only a daemon types into a box, so the keys it saw are still what is there.
	s.keys.tail = []rune(saved.Typed)
	s.draft = len(s.keys.tail)
	s.keys.lost, s.keys.recalled = saved.Lost, saved.Recalled
	if s.keys.recalled && s.draft == 0 {
		s.draft = 1
	}
	s.draftShown = s.draft > 0
}

// notePaste remembers what a person pasted, which a box may fold out of sight.
// Caller holds mu.
func (s *ptySession) notePaste(paste string) {
	paste = strings.ReplaceAll(strings.ReplaceAll(paste, "\r\n", "\n"), "\r", "\n")
	if paste == "" || len(paste) > maxKeptPasteBytes {
		return
	}
	s.life.pastes = append(s.life.pastes, paste)
	total := 0
	for index := len(s.life.pastes) - 1; index >= 0; index-- {
		total += len(s.life.pastes[index])
		if total > maxKeptPasteBytes || len(s.life.pastes)-index > maxKeptPastes {
			s.life.pastes = slices.Clone(s.life.pastes[index+1:])
			return
		}
	}
}

// noteDraftLocked dates the draft in the box, or ends it once the box has read empty
// for draftGone. Caller holds mu.
func (s *ptySession) noteDraftLocked(now time.Time) {
	// A shell's line may be a secret, and nothing here stashes one.
	if s.kind == kindTerminal || !stashHarness(s.seat) {
		return
	}
	if s.unsentDraft() == draftNone {
		// A box not yet redrawn, or behind a card, still holds the draft it held.
		if empty, _ := s.boxDrawnEmpty(); !empty {
			s.life.gone = time.Time{}
			return
		}
		s.life.blind = false
		switch {
		case s.life.since.IsZero():
		case s.life.gone.IsZero():
			s.life.gone = now
		case now.Sub(s.life.gone) >= draftGone:
			s.endDraftLocked()
		}
		return
	}
	s.life.gone = time.Time{}
	if s.life.since.IsZero() {
		s.life.since, s.life.touched = now, now
	}
	if s.editedLast.After(s.life.touched) {
		s.life.touched = s.editedLast
	}
}

func (s *ptySession) endDraftLocked() {
	s.life = draftLife{stashing: s.life.stashing, saved: s.life.saved}
}

// draftUnsavedLocked is whether the mail file is behind on the draft, once the person
// has stopped typing. Caller holds mu.
func (s *ptySession) draftUnsavedLocked(now time.Time) bool {
	mark := draftMark{since: s.life.since, edits: s.edits}
	if s.life.since.IsZero() {
		mark.edits = 0
	}
	if mark == s.life.saved || now.Sub(s.lastInput) < typingHold {
		return false
	}
	s.life.saved = mark
	return true
}

// stashHarness is whether this harness's box can be read empty, which a clear needs.
func stashHarness(seat string) bool {
	return seat == "claude" || seat == "goose" || emptyBox[seat] != nil
}

// redraw has the program draw its whole screen again, since a box holding only what a
// damaged screen left there is nobody's draft, and waits for it to settle.
func (s *ptySession) redraw() {
	if s.holder == nil {
		return
	}
	asked := time.Now()
	s.repaint()
	s.awaitRedraw(asked, redrawMax, 4*redrawQuiet)
}

// awaitRedraw waits for output after asked that then went quiet, or for limit.
func (s *ptySession) awaitRedraw(asked time.Time, limit, quiet time.Duration) {
	for deadline := asked.Add(limit); time.Now().Before(deadline); {
		time.Sleep(quiet / 4)
		s.mu.Lock()
		drawn := s.lastOutput.After(asked) && time.Since(s.lastOutput) >= quiet
		s.mu.Unlock()
		if drawn {
			return
		}
	}
}

// stashBlockedLocked is why the box may not be touched at all now. Caller holds mu.
func (s *ptySession) stashBlockedLocked(now time.Time) error {
	switch {
	case s.finished || s.released:
		return fmt.Errorf("%s has ended", s.name)
	case s.cardShown() || s.stateNow == statePrompt:
		return fmt.Errorf("%s sits on a prompt, which the keys would answer", s.name)
	case !s.lastInput.IsZero() && now.Sub(s.lastInput) < closeTypingHold:
		return fmt.Errorf("someone typed in %s in the last %s, so its draft stays", s.name, closeTypingHold)
	}
	return nil
}

// stashDraft keeps what s's box holds and then empties it. A nil draft with no error
// means a redraw showed nothing of a person's there.
func (d *daemon) stashDraft(s *ptySession, by string) (*stashedDraft, error) {
	switch {
	case s.kind == kindTerminal:
		return nil, fmt.Errorf("%s is a shell, not a seat", s.name)
	case !stashHarness(s.seat):
		return nil, fmt.Errorf("%s runs the %s harness, whose box treehouse cannot read empty", s.name, s.seat)
	case !s.deliverMu.TryLock():
		return nil, fmt.Errorf("a message is being typed into %s, so try again", s.name)
	}
	defer s.deliverMu.Unlock()
	s.mu.Lock()
	blocked, edits := s.stashBlockedLocked(time.Now()), s.edits
	s.mu.Unlock()
	if blocked != nil {
		return nil, blocked
	}
	s.redraw()

	s.mu.Lock()
	if err := s.stashBlockedLocked(time.Now()); err != nil || s.edits != edits {
		s.mu.Unlock()
		return nil, cmpErr(err, fmt.Errorf("someone typed in %s, so its draft stays", s.name))
	}
	if s.unsentDraft() == draftNone {
		s.releaseDraftLocked()
		s.mu.Unlock()
		d.draftSettled(s)
		return nil, nil
	}
	text, spare, err := s.captureDraft()
	typedAt := s.life.since
	s.mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("%s keeps its draft: %w", s.name, err)
	}
	now := time.Now().UTC()
	if typedAt.IsZero() {
		typedAt = now
	}
	var draft *stashedDraft
	// A shell mode box with nothing in it holds messages and has no words to keep.
	if strings.TrimPrefix(text, shellMark) != "" {
		draft = &stashedDraft{ID: randomID(8), Session: s.name, Role: s.role, Identity: s.identity, Seat: s.seat,
			Host: d.hostLabel(), Started: s.started, Ref: sessionRef(s.name, s.started), TypedAt: typedAt.UTC(), StashedAt: now, By: by, Text: text, Typed: spare}
		// Kept first, so no failure past here can lose it.
		if err := d.drafts.add(*draft); err != nil {
			return nil, fmt.Errorf("%s keeps its draft: %w", s.name, err)
		}
		d.draftsChanged()
	}
	if err := s.clearBox(edits); err != nil {
		if draft == nil {
			return nil, err
		}
		return draft, fmt.Errorf("%w. Stash %s holds a copy of the whole draft", err, draft.ID)
	}
	s.mu.Lock()
	s.releaseDraftLocked()
	s.mu.Unlock()
	d.draftSettled(s)
	if draft != nil {
		d.logf("stashed the draft in %s for %s as %s", s.name, by, draft.ID)
	}
	return draft, nil
}

func cmpErr(first, second error) error {
	if first != nil {
		return first
	}
	return second
}

// releaseDraftLocked forgets the draft of a box now read empty. Caller holds mu.
func (s *ptySession) releaseDraftLocked() {
	s.clearDraft()
	s.leftover = ""
	s.endDraftLocked()
	s.draftShown = s.unsentDraft() != draftNone
}

// draftSettled lets the queued messages at an emptied box.
func (d *daemon) draftSettled(s *ptySession) {
	s.saveMail()
	s.nudge()
	d.pushSessions()
}

// clearBox sends kill pairs until the box is read empty. It stops if a person types.
func (s *ptySession) clearBox(edits uint64) error {
	last, same := "", 0
	for sent := 0; sent < maxKillPairs; sent++ {
		s.mu.Lock()
		empty, readable := s.boxDrawnEmpty()
		shell := s.unsentDraft() == draftShell
		var drawn string
		if s.scr != nil {
			drawn = strings.Join(s.scr.text(), "\n")
		}
		var err error
		switch {
		case s.edits != edits:
			err = fmt.Errorf("someone typed in %s, so the clear stopped", s.name)
		case s.cardShown():
			err = fmt.Errorf("%s came to a prompt, so the clear stopped", s.name)
		case !readable && sent > 0:
			err = fmt.Errorf("%s's box stopped being readable, so the clear stopped", s.name)
		}
		s.mu.Unlock()
		if err != nil {
			return err
		}
		// One pair always goes first, so an empty reading has a key behind it.
		if sent > 0 && empty && !shell {
			return nil
		}
		keys := killPair
		if sent > 0 && empty && shell {
			keys = shellExit
		}
		if drawn == last {
			same++
		} else {
			last, same = drawn, 0
		}
		if same >= maxSameBox {
			break
		}
		asked := time.Now()
		s.writeMu.Lock()
		err = s.writePTY([]byte(keys))
		s.writeMu.Unlock()
		if err != nil {
			return fmt.Errorf("%s's box could not be typed into: %w", s.name, err)
		}
		s.awaitRedraw(asked, redrawWait, redrawQuiet)
	}
	return fmt.Errorf("%s's box did not empty", s.name)
}

// autoStash stashes a draft left untouched for the daemon's threshold.
func (s *ptySession) autoStash(now time.Time) {
	after := s.d.draftAfter
	if after <= 0 || s.kind == kindTerminal || !stashHarness(s.seat) {
		return
	}
	s.mu.Lock()
	due := !s.life.stashing && !s.life.since.IsZero() && s.life.gone.IsZero() &&
		now.Sub(s.life.touched) >= after && !now.Before(s.life.retry) && s.ready(now) &&
		s.unsentDraft() != draftNone && now.Sub(s.lastInput) >= closeTypingHold
	s.life.stashing = s.life.stashing || due
	s.mu.Unlock()
	if !due {
		return
	}
	go func() {
		defer s.d.guard("draft stash")
		_, err := s.d.stashDraft(s, draftByAuto)
		s.mu.Lock()
		s.life.stashing = false
		if err != nil {
			s.life.retry = time.Now().Add(draftRetry)
		}
		s.mu.Unlock()
		if err != nil {
			s.d.logf("automatic stash of %s: %v", s.name, err)
		}
	}()
}

// mayStashFresh is whether a role may stash a draft of any age.
func (d *daemon) mayStashFresh(role string) bool { return clearRoles[role] || d.mayPing(role) }

// refuseFresh holds a seat that is neither coordinator nor director to old drafts.
func (d *daemon) refuseFresh(s *ptySession, role string) error {
	need := d.draftAfter
	if need <= 0 {
		need = defaultDraftStashAfter
	}
	s.mu.Lock()
	var age time.Duration
	if !s.life.touched.IsZero() {
		age = time.Since(s.life.touched)
	}
	drafted := s.unsentDraft() != draftNone
	s.mu.Unlock()
	if !drafted || age >= need || d.mayStashFresh(role) {
		return nil
	}
	return withExit(exitUsage, fmt.Errorf("the draft in %s was last touched %s ago. The %s role may stash one untouched for %s, "+
		"and a coordinator or director at any age", s.name, roundAge(age), role, need))
}

func roundAge(age time.Duration) string { return age.Round(time.Minute).String() }

// stashFor is the stash a caller asked for, answered in words that hold none of the
// draft. A nil caller is the operator.
func (d *daemon) stashFor(s *ptySession, caller *ptySession, role, by string) (string, string, error) {
	if caller != nil || role != "" {
		if err := d.refuseFresh(s, role); err != nil {
			return "", "", err
		}
	}
	draft, err := d.stashDraft(s, by)
	switch {
	case err != nil:
		return "", "", withExit(exitUsage, err)
	case draft == nil:
		return "", "nothing of a person's was in the box once it was drawn again, so nothing was stashed", nil
	}
	return draft.ID, fmt.Sprintf("stashed a draft of %d characters on %d line(s), first seen %s ago, as %s. "+
		"It stays on this host for the operator to restore or discard",
		len([]rune(draft.Text)), strings.Count(draft.Text, "\n")+1, roundAge(time.Since(draft.TypedAt)), draft.ID), nil
}

// draftStashFrame is `draft_stash`, from a seat's tool or the operator's client.
func (d *daemon) draftStashFrame(cl *client, message frame) error {
	_, onHost := splitHost(message.Target)
	if relayed, err := d.relayEnd(cl, &message, meshStash); relayed || err != nil {
		return err
	}
	target, ref, qualified := d.localTarget(message.Target)
	s, err := d.oneNamed(target, onHost != "" || qualified)
	if err != nil {
		return err
	}
	caller := d.byToken(message.Token)
	role, by := "", draftByOperator
	if caller != nil {
		role, by = caller.role, caller.name
		if err := d.staleTarget(caller, ref, s); err != nil {
			return err
		}
	} else if err := d.typingRefusal(cl, "a process inside a session must present its session token to stash a draft"); err != nil {
		return err
	}
	go func() {
		defer d.guard("draft stash")
		id, text, err := d.stashFor(s, caller, role, by)
		if err != nil {
			_ = cl.c.write(frame{Type: "error", ID: message.ID, Error: caretControls(err.Error()), Code: exitCodeFor(err)})
			return
		}
		_ = cl.c.write(frame{Type: "draft_stashed", ID: message.ID, Session: s.name, DraftID: id, Text: text})
	}()
	return nil
}

func (d *daemon) hostLabel() string {
	if d.mesh.self != nil {
		if self, err := d.mesh.self(); err == nil && self != "" {
			return shortName(self)
		}
	}
	name, err := os.Hostname()
	if err != nil {
		return ""
	}
	return shortName(name)
}

// draftsChanged tells every client to read the stash again. It carries none of it,
// since a seat's connection may be subscribed too.
func (d *daemon) draftsChanged() { d.broadcast(frame{Type: "drafts_changed"}) }

// draftsFrame answers the operator's `drafts`, `draft_restore`, `draft_discard` and
// `draft_seen`, each with the stash as it then is.
func (d *daemon) draftsFrame(cl *client, message frame) error {
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot read or move the operator's stashed drafts"); err != nil {
		return err
	}
	reply := func() error {
		drafts := d.drafts.newestFirst()
		return cl.c.write(frame{Type: "drafts", ID: message.ID, Drafts: &drafts})
	}
	if message.Type == "drafts" {
		return reply()
	}
	draft, found := d.drafts.get(message.DraftID)
	if !found {
		return withExit(exitUsage, errors.New("no stashed draft has that id"))
	}
	finish := func(err error) error {
		if err != nil {
			return err
		}
		d.draftsChanged()
		return reply()
	}
	switch message.Type {
	case "draft_seen":
		return finish(d.drafts.markSeen(draft.ID))
	case "draft_discard":
		return finish(d.drafts.remove(draft.ID))
	}
	go func() {
		defer d.guard("draft restore")
		if err := finish(d.restoreDraft(draft)); err != nil {
			_ = cl.c.write(frame{Type: "error", ID: message.ID, Error: caretControls(err.Error()), Code: exitUsage})
		}
	}()
	return nil
}

// pasteable drops every control character a paste could be ended or submitted with.
func pasteable(text string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
}

// restoreDraft types a stashed draft back into its seat's box as the person would,
// with no Enter, and forgets it once the box holds it.
func (d *daemon) restoreDraft(draft stashedDraft) error {
	s := d.session(draft.Session)
	if s == nil || !s.started.Equal(draft.Started) {
		return fmt.Errorf("the seat %s was in has ended, so copy the text instead", draft.Session)
	}
	if !s.deliverMu.TryLock() {
		return fmt.Errorf("a message is being typed into %s, so try again", s.name)
	}
	defer s.deliverMu.Unlock()
	text := pasteable(draft.Text)
	shell := s.seat == "claude" && strings.HasPrefix(text, shellMark)
	if shell {
		text = strings.TrimPrefix(text, shellMark)
	}
	s.mu.Lock()
	var err error
	switch {
	case s.cardShown() || s.stateNow == statePrompt:
		err = fmt.Errorf("%s sits on a prompt, which the keys would answer", s.name)
	case !s.ready(time.Now()):
		err = fmt.Errorf("%s is still starting", s.name)
	case s.unsentDraft() != draftNone:
		err = fmt.Errorf("%s's box already holds a draft", s.name)
	case !s.paste && strings.Contains(text, "\n"):
		err = fmt.Errorf("%s takes no paste, so its lines would each be sent. Copy the text instead", s.name)
	}
	paste := s.paste
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if paste {
		text = "\x1b[200~" + text + "\x1b[201~"
	}
	if shell {
		if err := s.typeInput([]byte(shellMark)); err != nil {
			return err
		}
		time.Sleep(submitDelay)
	}
	asked := time.Now()
	if err := s.typeInput([]byte(text)); err != nil {
		return err
	}
	s.awaitRedraw(asked, redrawMax, 2*redrawQuiet)
	s.mu.Lock()
	held := s.unsentDraft() != draftNone
	s.mu.Unlock()
	if !held {
		return fmt.Errorf("%s did not take the text, so the stash still holds it", s.name)
	}
	d.pushSessions()
	return d.drafts.remove(draft.ID)
}
