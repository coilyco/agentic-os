package main

import (
	"fmt"
	"time"
)

// selfCloseDelay is how long a self close waits after replying before it ends the
// session, so the caller, which runs inside it, can read the reply first.
var selfCloseDelay = 500 * time.Millisecond

// closeTypingHold is how long any keystroke holds a close, reload or clear, since the
// draft reads zero after Ctrl+U or Esc Esc mid-thought. See references/kai-draft.md.
var closeTypingHold = 30 * time.Second

// operatorHold names the operator's hold on s, or "" when there is none.
func (s *ptySession) operatorHold(now time.Time) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.mayHoldDraft():
		return "the operator's unsent draft"
	case !s.lastInput.IsZero() && now.Sub(s.lastInput) < closeTypingHold:
		return fmt.Sprintf("the operator's draft in progress (a keystroke in the last %s)", closeTypingHold)
	}
	return ""
}

// closeHeld refuses a close or reload while the operator's draft, typing or undelivered
// messages hold the session. No --force lifts it, as a seat passes that flag (COI-3856).
func closeHeld(s *ptySession) error {
	held, way := s.operatorHold(time.Now()), ""
	if held == "" {
		if pending := s.view().Pending; pending > 0 {
			held = fmt.Sprintf("%d undelivered message(s)", pending)
			way = fmt.Sprintf(". The operator or the director can read them with `treectl queue %[1]s`, move them with `treectl redirect %[1]s <seat>`, or discard them with `treectl drop %[1]s`", s.name)
		}
	}
	if held == "" {
		return nil
	}
	return withExit(exitUsage, fmt.Errorf("%s holds %s, so it stays open, and --force does not override that%s", s.name, held, way))
}

// endUnlessHeld ends s for by unless a hold arrived after the request was judged.
// It reads the hold under writeMu, so a keystroke mid-write is counted first.
func endUnlessHeld(s *ptySession, by string) error {
	s.writeMu.Lock()
	err := closeHeld(s)
	if err == nil {
		s.noteEnd(by)
	}
	s.writeMu.Unlock()
	if err != nil {
		return err
	}
	s.end()
	return nil
}

// closeUnpushed refuses a close by target while the seat holds work no remote has, unless
// forced. Not the self close. See references/seat-state.md.
func closeUnpushed(s *ptySession, force bool) error {
	if force {
		return nil
	}
	work := seatUnpushedWork(s.pid, s.workingDir())
	if work == "" {
		return nil
	}
	return withReason(reasonUnpushedWork, withExit(exitUsage, fmt.Errorf(
		"%s may hold unpushed work in %s, so it stays open unless forced", s.name, work)))
}

// closeSelf ends the session the caller's token names, never a Target (COI-3403). The
// caller runs inside it, so the reply goes first and the end follows selfCloseDelay on.
func (d *daemon) closeSelf(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, fmt.Errorf("treectl close self needs a seat: no live session answers to this caller's token"))
	}
	if err := closeHeld(s); err != nil {
		return err
	}
	d.logf("closing session %s (pid %d) for itself", s.name, s.pid)
	// Read before the reply, since a test restores it once it has the answer.
	delay := selfCloseDelay
	if err := cl.c.write(frame{Type: "closed", ID: message.ID, Session: s.name, Text: d.timersLeft(s)}); err != nil {
		return err
	}
	go func() {
		defer d.guard("close self")
		time.Sleep(delay)
		if err := endUnlessHeld(s, endedByClose); err != nil {
			d.logf("kept session %s open after its self close: %v", s.name, err)
		}
	}()
	return nil
}
