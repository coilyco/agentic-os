package main

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// What a person has typed into a seat and not sent. No send goes in on top of it,
// since the Enter would submit both (COI-4597). See docs/aterm-daemon.md.

const (
	promptMark = "❯"
	// shellMark is claude's prompt mark in shell mode, where Enter runs the line.
	shellMark = "!"
)

type draftKind int

const (
	draftNone draftKind = iota
	draftText
	// draftShell holds even when empty: whatever is typed there runs as a command.
	draftShell
)

// claudeInput is the text a person typed into claude's box and whether it is in shell
// mode. ok is false with no box to read, keys true with keys counted as unsent.
func (s *screen) claudeInput(keys bool) (text string, shell, ok bool) {
	// Three reads a tick would rebuild the box each time, so it is kept per change.
	if memo := &s.input; memo.set && memo.gen == s.gen && memo.keys == keys {
		return memo.text, memo.shell, memo.ok
	}
	text, shell, ok = s.readClaudeInput(keys)
	s.input = inputMemo{gen: s.gen, keys: keys, text: text, shell: shell, ok: ok, set: true}
	return text, shell, ok
}

func (s *screen) readClaudeInput(keys bool) (text string, shell, ok bool) {
	all := s.text()
	top, bottom, found := claudeBox(all)
	if !found {
		return "", false, false
	}
	typed := s.typedText()
	rows := func(lines []string) string {
		return strings.TrimSpace(strings.Join(lines[min(top, len(lines)):min(bottom, len(lines))], " "))
	}
	// A box opens on its mark, so rows without one are a screen half drawn.
	box := rows(typed)
	mark, _ := utf8.DecodeRuneInString(box)
	if string(mark) != promptMark && string(mark) != shellMark {
		return "", false, false
	}
	shell = string(mark) == shellMark
	content := func(text string) string {
		return strings.Join(strings.Fields(strings.TrimPrefix(text, string(mark))), " ")
	}
	text = content(box)
	if text == "" || strings.HasPrefix(text, queuedHint) {
		return "", shell, true
	}
	// Claude draws a placeholder or a suggestion from the cursor on, and typed text
	// ends at it. With no style on the box, the cursor is all that tells them apart.
	if !keys {
		if !s.drawnInStyle(top-1) && s.cursorAtInput(top) {
			return "", shell, true
		}
		// One character ahead of faint text is a cursor drawn over a placeholder.
		if utf8.RuneCountInString(text) == 1 && content(rows(all)) != text {
			return "", shell, true
		}
	}
	return text, shell, true
}

// drawnInStyle is whether a row has colour or faint text on it. Asked of the box's own
// border, since a claude with no TERM still colours some of its transcript.
func (s *screen) drawnInStyle(row int) bool {
	return row >= 0 && row < len(s.cells) && slices.ContainsFunc(s.cells[row], func(r rune) bool {
		return r != tail && r&(faintCell|colorCell) != 0
	})
}

// cursorAtInput is whether the cursor sits where the box's first character goes, past
// the mark and its space.
func (s *screen) cursorAtInput(row int) bool {
	if s.row != row || row >= len(s.cells) {
		return false
	}
	for col, r := range s.cells[row] {
		if r &^= faintCell | colorCell; r != blank && r != ' ' {
			return s.col == col+2
		}
	}
	return false
}

// unsentDraft is what the seat's prompt holds of a person's. A claude box that can be
// read is believed over the key count, which drifts. Caller holds mu.
func (s *ptySession) unsentDraft() draftKind {
	s.readBack()
	keys := s.countsWords()
	if s.seat == "claude" && s.scr != nil {
		if text, shell, ok := s.scr.claudeInput(keys); ok {
			switch {
			case shell:
				return draftShell
			case text != "" && !s.isLeftover(text):
				return draftText
			// Keys the seat has not drawn yet still count.
			case keys && !s.lastOutput.After(s.lastInput):
				return draftText
			}
			return draftNone
		}
	}
	if keys {
		return draftText
	}
	return draftNone
}

// mayHoldDraft is for what would discard a draft outright, a close or reload: either
// reading holds. Spaces and newlines alone are not a draft. Caller holds mu.
func (s *ptySession) mayHoldDraft() bool { return s.unsentDraft() != draftNone || s.countsWords() }

// boxTouched is for what types a command into the box, where even a leading space or
// newline would send it as a prompt. Caller holds mu.
func (s *ptySession) boxTouched() bool { return s.draft > 0 || s.mayHoldDraft() }

// noteLeftover remembers text that was typed and may not have been taken. A delivery
// that succeeded leaves nothing behind.
func (s *ptySession) noteLeftover(text string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.leftover = ""
		return
	}
	s.leftover = text
}

// isLeftover is whether the box holds only the daemon's own earlier message, which the
// next send takes with it, as holding on it would leave the seat deaf. Caller holds mu.
func (s *ptySession) isLeftover(box string) bool {
	if s.countsWords() || s.leftover == "" {
		return false
	}
	return pastedPlaceholder.MatchString(box) || strings.Contains(squeeze(s.leftover), squeeze(box))
}

// shellHold is why nothing may be typed into a box in shell mode. Caller holds mu.
func (s *ptySession) shellHold() string {
	if s.unsentDraft() != draftShell {
		return ""
	}
	return s.name + " is in shell mode, where Enter would run the message as a command"
}
