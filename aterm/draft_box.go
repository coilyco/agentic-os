package main

import (
	"strings"
	"time"
)

// emptyBox reads a followed harness's box off the screen, true only when it is drawn
// empty. goose has none, since every Enter there sends. See references/kai-draft.md.
var emptyBox = map[string]func(*screen) bool{"codex": codexBoxEmpty, "opencode": opencodeBoxEmpty}

const (
	codexMark    = "›"
	opencodeSide = '┃'
	opencodeFoot = '╹'
	opencodeRule = '▀'
	// opencodeHint is its placeholder, which only the first screen draws.
	opencodeHint = "Ask anything"
)

// codexBoxEmpty is the cursor at the box's start, on a row whose only text is faint.
// codex draws that placeholder over an empty buffer and no other.
func codexBoxEmpty(s *screen) bool {
	all, typed := s.text(), s.typedText()
	if s.col != 2 || s.row >= len(typed) || !strings.HasPrefix(all[s.row], codexMark) {
		return false
	}
	return all[s.row] != codexMark && typed[s.row] == codexMark
}

// opencodeBoxEmpty is the cursor at the start of a box holding one blank row, or its
// placeholder, which a narrow window wraps. A dialog takes the cursor with it.
func opencodeBoxEmpty(s *screen) bool {
	side := s.col - 3
	bordered := func(row int) bool { return s.cell(row, side) == opencodeSide }
	if !bordered(s.row) || !bordered(s.row-1) || bordered(s.row-2) {
		return false
	}
	foot := s.row + 1
	for bordered(foot) {
		foot++
	}
	// The box is as wide as its foot, so a sidebar beside it is not read.
	width := 0
	for s.cell(foot, side+1+width) == opencodeRule {
		width++
	}
	if width == 0 || s.cell(foot, side) != opencodeFoot {
		return false
	}
	blankRow := func(row int) bool { return s.span(row, side+1, side+width) == "" }
	input, pad := s.span(s.row, side+1, side+width), s.row+1
	if strings.HasPrefix(input, opencodeHint) {
		for pad < foot && !blankRow(pad) {
			pad++
		}
	} else if input != "" {
		return false
	}
	// Under the input is one blank row and then the status line, with no gap.
	if !blankRow(s.row-1) || pad >= foot-1 || !blankRow(pad) {
		return false
	}
	for row := pad + 1; row < foot; row++ {
		if blankRow(row) {
			return false
		}
	}
	return true
}

// readBack reads a followed box. A count an Enter kept is released once the box is
// empty on a screen drawn after the last key, with time to draw it. Caller holds mu.
func (s *ptySession) readBack() {
	empty := emptyBox[s.seat]
	if empty == nil || s.scr == nil || !empty(s.scr) {
		return
	}
	s.keys.boxRead = true
	if s.keys.kept && s.lastOutput.After(s.editedLast) && time.Since(s.editedLast) >= typingHold {
		s.clearDraft()
	}
}
