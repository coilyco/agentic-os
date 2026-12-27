package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Each box here is one codex 0.167.1 or opencode 1.19.0 drew, on COI-4637.

// drawn is a screen holding rows from the top, with the cursor at row and col.
func drawn(row, col int, rows ...string) *screen {
	s := newScreen(12, 100)
	s.write([]byte("\x1b[2J\x1b[H" + strings.Join(rows, "\r\n")))
	s.write(fmt.Appendf(nil, "\x1b[%d;%dH", row+1, col+1))
	return s
}

const (
	codexFoot  = "  gpt-6.1 high · /work"
	codexEmpty = "› \x1b[2mAsk Codex to do anything\x1b[22m"
	// opencode's box starts indent cells in on its first screen, two in a session.
	indent = 13
)

func codexRows(cursor int, rows ...string) *screen {
	return drawn(1, cursor, append(append([]string{""}, rows...), "", codexFoot)...)
}

// opencodeDrawn is its box over rows, with the cursor on row at of them.
func opencodeDrawn(at, cursor int, beside string, rows ...string) *screen {
	pad := strings.Repeat(" ", indent)
	out := []string{"", pad + "┃"}
	for _, row := range rows {
		out = append(out, fmt.Sprintf("%s┃  %-60s%s", pad, row, beside))
	}
	out = append(out, pad+"┃", pad+"┃  Build · mock mock", pad+"╹"+strings.Repeat("▀", 64))
	return drawn(2+at, indent+3+cursor, out...)
}

func opencodeBlank() *screen { return opencodeDrawn(0, 0, "", "") }

func TestOnlyABoxDrawnEmptyReadsEmpty(t *testing.T) {
	for _, tc := range []struct {
		name, seat string
		box        *screen
		empty      bool
	}{
		{"codex placeholder", "codex", codexRows(2, codexEmpty), true},
		{"codex draft", "codex", codexRows(14, "› zq7 read @REA"), false},
		{"codex draft, cursor sent home", "codex", codexRows(2, "› zq7 read @REA"), false},
		{"codex refused command", "codex", codexRows(2, "› /zq7"), false},
		{"codex spaces only", "codex", codexRows(5, "›"), false},
		{"codex blank first line", "codex", drawn(2, 9, "", "›", "  second", "", codexFoot), false},
		{"codex model menu", "codex", drawn(3, 99, "  Select Model", "› 1. GPT-6.1-Sol"), false},
		{"opencode first screen", "opencode", opencodeDrawn(0, 0, "", `Ask anything… "Fix broken tests"`), true},
		{"opencode session", "opencode", opencodeBlank(), true},
		{"opencode placeholder wrapped", "opencode", opencodeDrawn(0, 0, "", `Ask anything… "Fix a TODO in the`, `codebase"`), true},
		{"opencode session, sidebar beside", "opencode", opencodeDrawn(0, 0, "  Context 4%", ""), true},
		{"opencode draft", "opencode", opencodeDrawn(0, 11, "", "zq7 keep me"), false},
		{"opencode draft, cursor sent home", "opencode", opencodeDrawn(0, 0, "", "zq7 keep me"), false},
		{"opencode spaces only", "opencode", opencodeDrawn(0, 2, "", ""), false},
		{"opencode blank first line", "opencode", opencodeDrawn(1, 3, "", "", "zq7"), false},
		{"opencode two blank lines", "opencode", opencodeDrawn(1, 0, "", "", ""), false},
		{"opencode text below a blank line", "opencode", opencodeDrawn(0, 0, "", "", "zq7"), false},
		{"opencode dialog", "opencode", drawn(2, 24, "", "                        Select model        esc", "                        Search"), false},
		{"no box at all", "opencode", newScreen(12, 100), false},
	} {
		if got := emptyBox[tc.seat](tc.box); got != tc.empty {
			t.Errorf("%s: empty %t, want %t", tc.name, got, tc.empty)
		}
	}
}

// readSeat is a followed seat whose box has been seen empty.
func readSeat(seat string) *ptySession {
	s := keyed(seat)
	s.scr = codexRows(2, codexEmpty)
	if seat == "opencode" {
		s.scr = opencodeBlank()
	}
	_ = s.draftHold()
	return s
}

// press types keys as a client does, then lets the box redraw as after, long enough ago.
func press(s *ptySession, after *screen, chunks ...string) {
	for _, chunk := range chunks {
		s.trackDraft([]byte(chunk))
	}
	s.scr = after
	s.editedLast = time.Now().Add(-2 * typingHold)
	s.lastOutput = time.Now()
}

var mayNotSend = map[string]map[string][]string{
	"codex": {
		"a file popup":      {"read @REA", "\r"},
		"the kitty Enter":   {"read @REA", "\x1b[13u"},
		"a skill popup":     {"use $dem", "\r"},
		"a refused command": {"/zq7", "\r"},
		"Enter twice":       {"read @xvkwj", "\r", "\r"},
	},
	"opencode": {
		"a file popup":           {"read @REA", "\r"},
		"an empty popup, twice":  {"read @xvkwj", "\r", "\r"},
		"an inserted command":    {"/rev", "\r"},
		"the Ctrl+P palette":     {"keep me", "\x10", "\r"},
		"the kitty palette":      {"keep me", "\x1b[112;5u", "\x1b[13u"},
		"a dialog inside one":    {"keep me", "\x10", "switch model", "\r", "\r"},
		"a leader dialog":        {"keep me", "\x18", "m", "\r"},
		"Ctrl+C out of a dialog": {"keep me", "\x10", "\x03"},
	},
}

func TestAnEnterThatLeftTextHoldsASend(t *testing.T) {
	for seat, cases := range mayNotSend {
		full := codexRows(14, "› zq7 read @REA")
		if seat == "opencode" {
			full = opencodeDrawn(0, 11, "", "zq7 keep me")
		}
		for name, keys := range cases {
			s := readSeat(seat)
			press(s, full, keys...)
			if got := s.draftHold(); !strings.Contains(got, "an Enter did not send") || !s.mayHoldDraft() {
				t.Errorf("%s, %s: hold = %q over a full box", seat, name, got)
			}
		}
	}
}

// The same keys where the Enter did send, or where the box was emptied since.
func TestAnEnterThatSentIsReleasedOnceTheBoxReadsEmpty(t *testing.T) {
	for seat, cases := range mayNotSend {
		empty := codexRows(2, codexEmpty)
		if seat == "opencode" {
			empty = opencodeBlank()
		}
		for name, keys := range cases {
			s := readSeat(seat)
			press(s, empty, keys...)
			if got := s.draftHold(); got != "" || s.mayHoldDraft() {
				t.Errorf("%s, %s: hold = %q over an empty box", seat, name, got)
			}
		}
	}
}

// A screen the seat has not redrawn since the key still shows the box before it.
func TestAKeptCountWaitsForTheSeatToDraw(t *testing.T) {
	s := readSeat("codex")
	press(s, codexRows(2, codexEmpty), "read @REA", "\r")
	s.lastOutput = s.editedLast.Add(-time.Second)
	if s.draftHold() == "" {
		t.Error("released on output older than the Enter")
	}
	s.editedLast, s.lastOutput = time.Now(), time.Now().Add(time.Millisecond)
	if s.draftHold() == "" {
		t.Error("released before the seat had time to draw the key")
	}
}

// A completion puts in text no key typed, so deleting what was typed is not enough.
func TestAPickedCompletionIsNotCountedAwayByDeletes(t *testing.T) {
	for _, seat := range []string{"codex", "opencode"} {
		s := readSeat(seat)
		press(s, newScreen(12, 100), "@R", "\r", "\x7f\x7f\x7f\x17\x15")
		if s.draft == 0 {
			t.Errorf("%s: the count reached zero over a completion", seat)
		}
	}
}

func TestAnEnterWithNothingToPickStillClearsAtOnce(t *testing.T) {
	for _, seat := range []string{"codex", "opencode"} {
		s := readSeat(seat)
		if s.trackDraft([]byte("plain words\r")); s.draft != 0 {
			t.Errorf("%s: a plain line left %d", seat, s.draft)
		}
	}
}

// Nothing could release the count on a drawing this daemon does not know.
func TestABoxNeverReadEmptyIsNotHeldOverAnEnter(t *testing.T) {
	for _, seat := range []string{"codex", "opencode"} {
		s := keyed(seat)
		s.scr = newScreen(12, 100)
		if s.trackDraft([]byte("read @REA\r")); s.draft != 0 {
			t.Errorf("%s: left %d", seat, s.draft)
		}
	}
}

// Measured on goose 1.63.0: every Enter sends, and only Esc before it keeps the line.
func TestGooseKeepsNothingButALineAfterEsc(t *testing.T) {
	for _, keys := range [][]string{{"read @REA", "\r"}, {"/mo", "\r"}, {"read @REA", "\t", "\r"}} {
		if s := keyed("goose", keys...); s.draft != 0 {
			t.Errorf("%q left %d", keys, s.draft)
		}
	}
	if s := keyed("goose", "zq7 keep", "\x1b", "\r"); s.draft == 0 {
		t.Error("Esc then Enter cleared a line goose kept")
	}
}
