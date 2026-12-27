package main

import (
	"fmt"
	"time"
)

// A menu left past its reset is answered with its harness's dismissal (COI-5364), see
// usage_limit_harness.go.

var (
	// limitAnswerGrace is how long past the reset the menu is left, so a window that has
	// only just ended is not cut short.
	limitAnswerGrace = time.Minute
	// limitAnswerSettle is how long a dismissal has to close the menu before it counts
	// as not working.
	limitAnswerSettle = 30 * time.Second
	// limitUnknownWait is how long a menu with no readable reset stands before a director
	// hears. The daemon cannot tell it is over, so it does not answer.
	limitUnknownWait = time.Hour
)

// maxLimitEscapes is how many times the menu is answered before the daemon stops and
// tells a director.
const maxLimitEscapes = 2

// limitAnswered is what the daemon has done about the menu the seat sits on now.
type limitAnswered struct {
	tries int
	last  time.Time
	told  bool
}

type limitStep int

const (
	limitWait limitStep = iota
	limitEscape
	limitTell
)

// nextLimitStep is what to do about a seat on the menu, given when it reached the menu
// and when a person last typed. Pure, so the timing is tested without a seat.
func nextLimitStep(view *limitView, since, typed time.Time, done limitAnswered, now time.Time) limitStep {
	if view == nil || !view.Card || done.told {
		return limitWait
	}
	switch {
	case view.Until == nil:
		if now.Sub(since) >= limitUnknownWait {
			return limitTell
		}
	case !view.Over:
	case done.tries >= maxLimitEscapes:
		if now.Sub(done.last) >= limitAnswerSettle {
			return limitTell
		}
	case now.Sub(*view.Until) < limitAnswerGrace || now.Sub(typed) < heldGrace:
	case done.tries == 0 || now.Sub(done.last) >= limitAnswerSettle:
		return limitEscape
	}
	return limitWait
}

// answerLimit answers or reports a seat on its usage-limit menu, as due.
func (d *daemon) answerLimit(s *ptySession, now time.Time) {
	keys, keyName := usageLimitsFor(s.seat).dismissal()
	s.mu.Lock()
	if keys == nil || s.scr == nil || s.stateNow != statePrompt {
		s.limitDone = limitAnswered{}
		s.mu.Unlock()
		return
	}
	view := s.limitNow(now, s.stateNow, s.scr.text())
	if view == nil || !view.Card {
		s.limitDone = limitAnswered{}
		s.mu.Unlock()
		return
	}
	step := nextLimitStep(view, s.stateSince, s.lastInput, s.limitDone, now)
	switch step {
	case limitEscape:
		s.limitDone.tries++
		s.limitDone.last = now
	case limitTell:
		s.limitDone.told = true
	}
	tries, waited := s.limitDone.tries, now.Sub(s.stateSince)
	s.mu.Unlock()

	switch step {
	case limitEscape:
		if err := s.pressLimitKeys(keys); err != nil {
			d.logf("could not answer %s's usage-limit menu: %v", s.name, err)
			return
		}
		d.logf("answered %s's usage-limit menu with %s, past its reset (try %d)", s.name, keyName, tries)
	case limitTell:
		reason := "its reset time is unreadable"
		if view.Until != nil {
			reason = fmt.Sprintf("%s did not close it after %d tries", keyName, tries)
		}
		text := fmt.Sprintf("%s (%s %s) has sat at the usage-limit menu for %s and %s, so the daemon left it. Its queued mail waits behind it.",
			s.name, s.role, s.seat, waited.Round(time.Minute), reason)
		if !d.tellADirector(s, text) {
			d.logf("no director is up to hear that %s sits at the usage-limit menu", s.name)
			s.mu.Lock()
			s.limitDone.told = false
			s.mu.Unlock()
		}
	}
}

// pressLimitKeys sends a dismissal, unless a message is being typed into the seat.
func (s *ptySession) pressLimitKeys(keys []byte) error {
	if !s.deliverMu.TryLock() {
		return fmt.Errorf("a message is being typed into %s", s.name)
	}
	defer s.deliverMu.Unlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.writePTY(keys)
}
