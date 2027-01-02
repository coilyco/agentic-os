package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// A claude seat can read a paste long after it was written, and draw its box later still
// (COI-2300), so an empty box proves nothing. See docs/aterm-daemon.md.
var (
	// enterGap is the first Enter's time. Each retry doubles it, to enterCeiling.
	enterGap = time.Second
	// claudeEnters is how many more Enters follow the first before giving up.
	claudeEnters = 8
	// arrivalWindow is how long a message may go unseen or unsent, on a loaded host.
	arrivalWindow = 90 * time.Second
	// boxGrace is how long a screen with no box waits before it is an unknown layout.
	boxGrace = 20 * time.Second
)

const enterCeiling = 8 * time.Second

var errNotSeen = errors.New("its screen never showed the message, in the prompt box or the transcript, so it may not have arrived")

// confirmClaude returns once claude's transcript shows the typed message, pressing Enter
// again while the text sits in the box.
func (s *ptySession) confirmClaude(t *delivery, text string, before int, began time.Time) error {
	start := time.Now()
	lastEnter, holdsSince, lookedAt := start, time.Time{}, start
	retries, clean, seen := 0, 0, false
	for ; ; time.Sleep(submitPoll) {
		select {
		case <-s.done:
			return nil
		default:
		}
		readable, holds, echoes := s.readClaude(text)
		now := time.Now()
		seen = seen || readable
		switch {
		case !readable:
			clean = 0
			if !seen && now.Sub(start) > boxGrace {
				if !t.entered {
					return errTypedOver
				}
				// A layout this cannot read is unknown, and costs a send no more than the grace.
				t.note = fmt.Sprintf("its input box could not be read for %s, so nothing confirms the message was submitted", boxGrace)
				s.d.logf("delivery to %s: box unreadable for %s, counted as delivered", s.name, boxGrace)
				return nil
			}
		case holds && t.edited():
			// Their keys are in the box, so Enter is theirs. Waited on while they type.
			clean, holdsSince = 0, time.Time{}
			if now.Sub(t.editedAt()) >= submitWindow {
				return errTypedOver
			}
		case holds:
			clean = 0
			if holdsSince.IsZero() {
				// The Enter written with the paste may be queued behind it, so it gets its window.
				holdsSince, lastEnter = now, now
			}
			if now.Sub(lastEnter) >= min(enterGap<<retries, enterCeiling) && !s.holdsCard() {
				if retries == claudeEnters {
					return s.unsent(before)
				}
				retries++
				s.d.logf("delivery to %s: text still in the box, Enter %d", s.name, retries)
				if err := t.enter(); err != nil && !errors.Is(err, errTypedOver) {
					return err
				}
				lastEnter = now
			}
		case echoes > before:
			holdsSince = time.Time{}
			if clean++; clean == 2 {
				return nil
			}
		default:
			holdsSince, clean = time.Time{}, 0
		}
		// A screen is a viewport, so a message can scroll out of it, or an older echo leave as
		// the new one arrives and the count stay level. The seat's own transcript cannot.
		last := now.Sub(start) > arrivalWindow
		if !holds && (last || (now.Sub(start) >= witnessAfter && now.Sub(lookedAt) >= witnessEvery)) {
			lookedAt = now
			if s.transcriptHolds(text, began) {
				t.note = "its screen never showed the message, but its transcript records it"
				s.d.logf("delivery to %s: %s", s.name, t.note)
				return nil
			}
		}
		if last {
			if holds && t.edited() {
				return errTypedOver
			}
			if holds {
				return s.unsent(before)
			}
			return errNotSeen
		}
	}
}

// holdsCard is whether a permission or choice card is up, which an Enter would answer.
func (s *ptySession) holdsCard() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cardReason() != ""
}

// awaitNoCard returns once no card is up, since an Enter now would answer it, or with
// errNotSubmitted after arrivalWindow. A session that ends meanwhile returns nil.
func (s *ptySession) awaitNoCard() error {
	start := time.Now()
	for s.holdsCard() {
		select {
		case <-s.done:
			return nil
		default:
		}
		if time.Since(start) > arrivalWindow {
			return errNotSubmitted
		}
		time.Sleep(submitPoll)
	}
	return nil
}

// readClaude reads the screen under the lock: whether claude's box can be found, whether
// it still holds the text, and how many times the text shows above it.
func (s *ptySession) readClaude(text string) (readable, holds bool, echoes int) {
	s.mu.Lock()
	var lines []string
	if s.scr != nil {
		lines = s.scr.text()
	}
	s.mu.Unlock()
	readable, holds = claudeBoxHolds(lines, text)
	return readable, holds, echoCount(lines, text)
}

// echoCount is how often the end of text, or a folded paste, shows above claude's box,
// which is where a submitted message lands, a queued one included.
func echoCount(lines []string, text string) int {
	var rules []int
	for index, line := range lines {
		if isRule(line) {
			rules = append(rules, index)
		}
	}
	if len(rules) < 2 {
		return 0
	}
	above := strings.Join(lines[:rules[len(rules)-2]], "\n")
	count := len(pastedPlaceholder.FindAllString(above, -1))
	if tail := []rune(squeeze(text)); len(tail) > 0 {
		count += strings.Count(squeeze(above), string(tail[max(len(tail)-40, 0):]))
	}
	return count
}
