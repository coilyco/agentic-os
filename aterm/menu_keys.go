package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Ports keysFor, keysForPicks and keysToPreview from choices.ts (COI-5892). They read
// the daemon's own fresh reading, never a client's copy of it.

const (
	keyDown   = "\x1b[B"
	keyUp     = "\x1b[A"
	keyEscape = "\x1b"
)

var (
	menuAdvance = regexp.MustCompile(`(?i)^(next|submit( answers)?|done)$`)
	menuCancel  = regexp.MustCompile(`(?i)^cancel$`)
	menuChat    = regexp.MustCompile(`(?i)^chat about this$`)
)

// advanceIndex is the row that moves a multi-step menu on, or -1.
func (m *menu) advanceIndex() int {
	if m.Multi {
		return -1
	}
	return slices.IndexFunc(m.Options, func(option menuOption) bool { return !option.FreeText && menuAdvance.MatchString(option.Label) })
}

// echoIndex is the review screen's own Cancel row when Esc already does it, or -1.
func (m *menu) echoIndex() int {
	review := m.Cancellable && slices.ContainsFunc(m.Options, func(option menuOption) bool { return menuSubmitRow.MatchString(option.Label) })
	if !review {
		return -1
	}
	return slices.IndexFunc(m.Options, func(option menuOption) bool { return menuCancel.MatchString(option.Label) })
}

// nextRowIndex is a multi-select's unnumbered Next or Submit row, or -1.
func (m *menu) nextRowIndex() int {
	if !m.Multi {
		return -1
	}
	return slices.IndexFunc(m.Options, func(option menuOption) bool {
		return option.Checked == nil && !option.FreeText && menuAdvance.MatchString(option.Label)
	})
}

func (m *menu) isChatRow(index int) bool {
	return index >= 0 && index < len(m.Options) && menuChat.MatchString(m.Options[index].Label)
}

// takesNote is whether a note may go with this option. Never the chat row.
func (m *menu) takesNote(index int) bool {
	if index < 0 || index >= len(m.Options) {
		return m.Notes && m.Cursor != -1
	}
	return m.Notes && m.Cursor != -1 && !m.Options[index].FreeText && !m.isChatRow(index)
}

func arrows(steps int) string {
	if steps > 0 {
		return strings.Repeat(keyDown, steps)
	}
	return strings.Repeat(keyUp, -steps)
}

// keysFor is the chunks that reach target, type text, and confirm.
func (m *menu) keysFor(target int, text, note string) []string {
	// 2.1.318 answers a single-select on a typed number wherever the highlight is.
	if m.Cursor == -1 {
		if target < 0 || target >= len(m.Options) || m.Options[target].Number == nil || m.Options[target].FreeText {
			return []string{}
		}
		return []string{strconv.Itoa(*m.Options[target].Number)}
	}
	steps := target - m.Cursor
	// A highlight that never moved answers "notes only", so nudge it off and back first.
	if note != "" && m.takesNote(target) {
		touch := arrows(steps)
		if steps == 0 {
			touch = keyUp + keyDown
			if target < len(m.Options)-1 {
				touch = keyDown + keyUp
			}
		}
		return []string{touch, "n", note, "\r"}
	}
	chunks := []string{}
	for _, chunk := range []string{arrows(steps), text, "\r"} {
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
	}
	return chunks
}

// keysToPreview is the arrows that move the highlight onto target and answer nothing.
func (m *menu) keysToPreview(target int) []string {
	steps := target - m.Cursor
	if m.Cursor == -1 || steps == 0 {
		return []string{}
	}
	return []string{arrows(steps)}
}

// keysForPicks is the chunks for a multi-select: tick or clear each box, then advance.
func (m *menu) keysForPicks(picks []int, text string) []string {
	// Nothing here knows where the highlight is, so no arrow count is right.
	if m.Cursor == -1 {
		return []string{}
	}
	chunks := []string{}
	at := m.Cursor
	move := func(to int) {
		if to == at {
			return
		}
		chunks = append(chunks, arrows(to-at))
		at = to
	}
	for index, option := range m.Options {
		if option.Checked == nil {
			continue
		}
		wanted := slices.Contains(picks, index)
		switch {
		case option.FreeText && wanted && text != "":
			move(index)
			chunks = append(chunks, text)
		case option.FreeText && !wanted && *option.Checked:
			move(index)
			chunks = append(chunks, "\r")
		case !option.FreeText && wanted != *option.Checked:
			move(index)
			chunks = append(chunks, "\r")
		}
	}
	if next := m.nextRowIndex(); next != -1 {
		move(next)
		chunks = append(chunks, "\r")
	}
	return chunks
}
