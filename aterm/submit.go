package main

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

// A seat still settling can drop the Enter after a paste (COI-2474), so submit
// reads the box back before a message is delivered. See docs/aterm-daemon.md.
var (
	// submitWindow is how long one Enter gets to empty the box.
	submitWindow = time.Second
	// enterRetries is how many more Enters follow the first before giving up.
	enterRetries = 3
)

const (
	submitPoll = 100 * time.Millisecond
	// unreadableGrace is how long a box that never shows up is waited on.
	unreadableGrace = 300 * time.Millisecond
)

// queuedHint is what claude writes in an empty box while it holds queued messages,
// and it is not drawn faint.
const queuedHint = "Press up to edit queued messages"

var errNotSubmitted = errors.New("its prompt took the text but not Enter, so the message sits there unsent")

// pastedPlaceholder is how claude shows a paste it folded out of the box, and
// opencodePasted how opencode does ("[Pasted ~3 lines]", even for one long line).
var (
	pastedPlaceholder = regexp.MustCompile(`\[Pasted text #\d+`)
	opencodePasted    = regexp.MustCompile(`\[Pasted ~\d+ lines?\]`)
)

// submit types a message, then presses Enter again for as long as the text is
// still in the seat's prompt box.
func (s *ptySession) submit(t *delivery, text string, paste bool) error {
	before := 0
	if s.seat == "claude" {
		_, _, before = s.readClaude(text)
		t.noteStray(s.strayText())
	}
	// A withheld Enter is claude's screen's to judge, since a person may press their own.
	if err := s.inject(t, text, paste); err != nil && !(s.seat == "claude" && errors.Is(err, errTypedOver)) {
		return err
	}
	if s.submitHeld != nil {
		s.submitHeld()
	}
	if s.seat == "claude" {
		return s.confirmClaude(t, text, before)
	}
	for retry := 0; ; retry++ {
		if s.boxCleared(text) {
			return nil
		}
		if retry == enterRetries {
			return errNotSubmitted
		}
		if err := s.awaitNoCard(); err != nil {
			return err
		}
		if err := t.enter(); err != nil {
			return err
		}
	}
}

// boxCleared polls until the text has left the box on two reads running, so a screen
// caught mid-repaint is not taken for it, or until submitWindow ends.
func (s *ptySession) boxCleared(text string) bool {
	if !readsBox(s.seat) {
		return true
	}
	clean, seen := 0, false
	start := time.Now()
	deadline := start.Add(submitWindow)
	for ; ; time.Sleep(submitPoll) {
		select {
		case <-s.done:
			return true
		default:
		}
		s.mu.Lock()
		var lines []string
		if s.scr != nil {
			lines = s.scr.text()
		}
		s.mu.Unlock()
		readable, holds := boxHolds(s.seat, lines, text)
		seen = seen || readable
		if readable && !holds {
			if clean++; clean == 2 {
				return true
			}
		} else {
			clean = 0
		}
		now := time.Now()
		if !seen && now.Sub(start) > unreadableGrace {
			// A layout this cannot read is unknown, and costs a send no more than the grace.
			return true
		}
		if now.After(deadline) {
			return !holds
		}
	}
}

// readsBox is whether boxHolds knows the seat's input box.
func readsBox(seat string) bool { return seat == "claude" || seat == "opencode" }

// boxHolds is whether the seat's input box can be found and still holds the end of
// text or a folded paste. The same words above it are already sent.
func boxHolds(seat string, lines []string, text string) (readable, holds bool) {
	switch seat {
	case "claude":
		return claudeBoxHolds(lines, text)
	case "opencode":
		return opencodeBoxHolds(lines, text)
	}
	return false, false
}

// claudeBoxHolds reads claude's box, the rows between the last two rules.
func claudeBoxHolds(lines []string, text string) (readable, holds bool) {
	top, bottom, ok := claudeBox(lines)
	if !ok {
		return false, false
	}
	return true, boxTextHolds(strings.Join(lines[top:bottom], "\n"), text, pastedPlaceholder)
}

// claudeBox is the span of rows inside claude's box.
func claudeBox(lines []string) (top, bottom int, ok bool) {
	var rules []int
	for index, line := range lines {
		if isRule(line) {
			rules = append(rules, index)
		}
	}
	if len(rules) < 2 {
		return 0, 0, false
	}
	return rules[len(rules)-2] + 1, rules[len(rules)-1], true
}

// strayText is what claude's box holds before a message is typed into it, which the
// Enter sends along. Faint text is claude's own placeholder or suggestion.
func (s *ptySession) strayText() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scr == nil {
		return ""
	}
	top, bottom, ok := claudeBox(s.scr.text())
	if !ok {
		return ""
	}
	typed := s.scr.typedText()
	box := strings.TrimSpace(strings.Join(typed[min(top, len(typed)):min(bottom, len(typed))], " "))
	// A box opens on its prompt mark, so rows without one are a screen half drawn.
	box, marked := strings.CutPrefix(box, "❯")
	box = strings.Join(strings.Fields(box), " ")
	// One character may be a cursor drawn over a placeholder.
	if !marked || len([]rune(box)) < 2 || strings.HasPrefix(box, queuedHint) {
		return ""
	}
	return box
}

// opencodeBoxHolds reads opencode's box, the run of "┃" rows above the last "┃ Build ·"
// row. A sent message is also drawn in "┃" rows, but never with that row beneath it.
func opencodeBoxHolds(lines []string, text string) (readable, holds bool) {
	build := -1
	for index, line := range lines {
		if row, ok := strings.CutPrefix(strings.TrimSpace(line), "┃"); ok && strings.HasPrefix(strings.TrimSpace(row), "Build ·") {
			build = index
		}
	}
	if build < 0 {
		return false, false
	}
	top := build
	for top > 0 && strings.HasPrefix(strings.TrimSpace(lines[top-1]), "┃") {
		top--
	}
	return true, boxTextHolds(strings.Join(lines[top:build], "\n"), text, opencodePasted)
}

// boxTextHolds is whether a box's rows hold a folded paste or the end of text.
func boxTextHolds(box, text string, folded *regexp.Regexp) bool {
	if folded.MatchString(box) {
		return true
	}
	// The box wraps a long line and indents its continuation, so compare without whitespace.
	tail := []rune(squeeze(text))
	tail = tail[max(len(tail)-40, 0):]
	return len(tail) > 0 && strings.Contains(squeeze(box), string(tail))
}

// labeledRule is claude's top rule with the session's name in it, which is mostly
// name on a narrow screen (COI-4430).
var labeledRule = regexp.MustCompile(`^─{2,} [^─]+ ─+$`)

// isRule is a row drawn as a horizontal rule.
func isRule(line string) bool {
	trimmed := strings.TrimSpace(line)
	if labeledRule.MatchString(trimmed) {
		return true
	}
	runes := []rune(trimmed)
	if len(runes) < 10 {
		return false
	}
	drawn := 0
	for _, r := range runes {
		if r == '─' || r == '━' {
			drawn++
		}
	}
	return drawn*10 >= len(runes)*8
}

// squeeze drops whitespace and the vertical borders an older box draws.
func squeeze(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '│' || r == '┃' || strings.ContainsRune(" \t\r\n", r) {
			return -1
		}
		return r
	}, text)
}
