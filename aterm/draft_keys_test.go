package main

import (
	"strings"
	"testing"
	"time"
)

func keyed(seat string, chunks ...string) *ptySession {
	s := &ptySession{name: "eng-junior-beetle-ox", seat: seat}
	for _, chunk := range chunks {
		s.trackDraft([]byte(chunk))
	}
	return s
}

const (
	ctrlW   = "\x17"
	altBack = "\x1b\x7f"
	left    = "\x1b[D"
	mixed   = "alpha foo.bar-baz qux_one (end)."
	spaced  = "alpha fooBarBaz vqabc naïve   "
)

// Each list is what the real box held after each press, trailing spaces unseen.
func TestAWordDeleteLeavesWhatTheRealBoxLeft(t *testing.T) {
	for _, tc := range []struct {
		seat, key, text string
		left            []string
	}{
		{"codex", ctrlW, mixed, []string{
			"alpha foo.bar-baz qux_one (end", "alpha foo.bar-baz qux_one (", "alpha foo.bar-baz qux_one",
			"alpha foo.bar-baz", "alpha foo.bar-", "alpha foo.bar", "alpha foo.", "alpha foo", "alpha", "",
		}},
		{"opencode", ctrlW, mixed, []string{
			"alpha foo.bar-baz qux_one (end)", "alpha foo.bar-baz qux_one (", "alpha foo.bar-baz qux_one",
			"alpha foo.bar-baz", "alpha foo.bar-", "alpha foo.", "alpha", "",
		}},
		{"goose", ctrlW, mixed, []string{"alpha foo.bar-baz qux_one", "alpha foo.bar-baz", "alpha", ""}},
		{"goose", altBack, mixed, []string{
			"alpha foo.bar-baz qux_one (", "alpha foo.bar-baz qux_", "alpha foo.bar-baz", "alpha foo.bar-",
			"alpha foo.", "alpha", "",
		}},
		{"codex", ctrlW, spaced, []string{"alpha fooBarBaz vqabc", "alpha fooBarBaz", "alpha", ""}},
		{"opencode", ctrlW, spaced, []string{
			"alpha fooBarBaz vqabc naïve", "alpha fooBarBaz vqabc naïve", "alpha fooBarBaz vqabc",
			"alpha fooBarBaz", "alpha", "",
		}},
		{"goose", ctrlW, spaced, []string{"alpha fooBarBaz vqabc", "alpha fooBarBaz", "alpha", ""}},
	} {
		s := keyed(tc.seat, tc.text)
		for press, want := range tc.left {
			s.trackDraft([]byte(tc.key))
			if got := strings.TrimRight(string(s.keys.tail), " "); got != want || s.draft != len(s.keys.tail) {
				t.Fatalf("%s %q press %d left %q (count %d), want %q", tc.seat, tc.key, press+1, got, s.draft, want)
			}
		}
		if s.draft != 0 {
			t.Errorf("%s %q left a count of %d over an empty box", tc.seat, tc.key, s.draft)
		}
	}
}

// The done-when on COI-4618, in both encodings a client sends the key in.
func TestASendIsNotHeldOverABoxAWordDeleteEmptied(t *testing.T) {
	for _, seat := range []string{"codex", "opencode", "goose"} {
		for _, key := range []string{ctrlW, "\x1b[119;5u", altBack, "\x1b[127;3u"} {
			s := keyed(seat, "half", key)
			if got := s.draftHold(); got != "" {
				t.Errorf("%s after %q held: %q", seat, key, got)
			}
		}
	}
}

// Every case here leaves text in the real box, so none may read as empty.
func TestADraftStillInTheBoxStaysCounted(t *testing.T) {
	for _, seat := range []string{"codex", "opencode", "goose"} {
		for name, keys := range map[string][]string{
			"Esc Esc":                         {"half", "\x1b", "\x1b"},
			"kitty Esc Esc":                   {"half", "\x1b[27u", "\x1b[27u"},
			"Ctrl+J after it":                 {"half", "\n"},
			"Ctrl+U on a second line":         {"half", "\n", "more", "\x15"},
			"Ctrl+U with the cursor moved":    {"half", left, "\x15"},
			"a word delete after an arrow":    {"half", left, ctrlW},
			"Backspaces after an arrow":       {"hi", left, "\x7f\x7f"},
			"a word delete after Ctrl+A":      {"half", "\x01", ctrlW},
			"a word delete after a click":     {"half", "\x1b[<0;3;4M", ctrlW},
			"a word delete over two words":    {"two words", ctrlW},
			"Ctrl+W split from its character": {"na\xc3", "\xafve ok", ctrlW},
		} {
			if s := keyed(seat, keys...); s.draft == 0 {
				t.Errorf("%s, %s: the count reached zero over a draft", seat, name)
			}
		}
		for name, keys := range map[string][]string{
			"Enter":                {"half", left, "\r"},
			"Ctrl+C":               {"half", left, "\x03"},
			"Ctrl+U at the end":    {"half", "\x15"},
			"a wheel, then delete": {"half", "\x1b[<64;3;4M", ctrlW},
			"an arrow before text": {left, "half", ctrlW},
			"a focus report":       {"half", "\x1b[I", ctrlW},
		} {
			if s := keyed(seat, keys...); s.draft != 0 {
				t.Errorf("%s, %s: count %d over an empty box", seat, name, s.draft)
			}
		}
	}
}

// A character of no measured class ends the run for these two. goose takes the whole
// whitespace word, so its box really is empty.
func TestAWordDeleteStopsAtACharacterItHasNoRuleFor(t *testing.T) {
	for seat, want := range map[string]int{"codex": 5, "opencode": 5, "goose": 0} {
		if s := keyed(seat, "half\u2026", ctrlW); s.draft != want {
			t.Errorf("%s counts %d after an ellipsis, want %d", seat, s.draft, want)
		}
	}
}

// Claude's box is read from the screen, so its count is left as it was.
func TestClaudesKeyCountIsUnchanged(t *testing.T) {
	if s := keyed("claude", "half", "\x1b", "\x1b"); s.draft != 0 {
		t.Errorf("Esc Esc left %d", s.draft)
	}
	if s := keyed("claude", "half", left, "\x15"); s.draft != 0 {
		t.Errorf("Ctrl+U left %d", s.draft)
	}
}

func TestKeysAtACardLeaveAFollowedDraftAlone(t *testing.T) {
	s := keyed("codex", "half a thought")
	draft, tail, lost := s.draft, string(s.keys.tail), s.keys.lost
	s.cardUp = true
	s.scr = newScreen(10, 80)
	_ = s.typeInput([]byte("\r"))
	if s.draft != draft || string(s.keys.tail) != tail || s.keys.lost != lost {
		t.Fatalf("draft = %d %q after answering a card, want %d %q", s.draft, s.keys.tail, draft, tail)
	}
	if got := s.holdReason(time.Now().Add(time.Hour)); !strings.Contains(got, "unsent draft") {
		t.Errorf("hold = %q", got)
	}
}

// Arrows move through a card's options, and must not read as a recall.
func TestAnArrowAtACardRecallsNothing(t *testing.T) {
	s := keyed("codex")
	s.cardUp = true
	s.scr = newScreen(10, 80)
	_ = s.typeInput([]byte("\x1b[A\x12"))
	if s.draft != 0 || s.keys.recalled || s.keys.searching {
		t.Fatalf("draft %d, recalled %t, searching %t after a card", s.draft, s.keys.recalled, s.keys.searching)
	}
}

const (
	up, down       = "\x1b[A", "\x1b[B"
	ctrlP, ctrlR   = "\x10", "\x12"
	ctrlY, ctrlC   = "\x19", "\x03"
	kittyEsc       = "\x1b[27u"
	kittyCtrlR     = "\x1b[114;5u"
	kittyCtrlC     = "\x1b[99;5u"
	recalledReason = "may hold a recalled line"
)

func TestARecalledLineHoldsASend(t *testing.T) {
	everyKey := []string{up, "\x1bOA", "\x1b[1;1:1A", "\x1b[1;3A"}
	chords := []string{ctrlP, ctrlR, ctrlY, "\x1b[112;5u", kittyCtrlR, "\x1b[121;5u"}
	for seat, keys := range map[string][]string{
		"codex": append(chords, everyKey...), "goose": append(chords, everyKey...), "opencode": everyKey,
	} {
		for _, key := range keys {
			if reason := keyed(seat, key).draftHold(); !strings.Contains(reason, recalledReason) {
				t.Errorf("%s %q: hold = %q", seat, key, reason)
			}
		}
	}
}

func TestOnlyAKeyThatRecallsIsCounted(t *testing.T) {
	quiet := map[string][]string{
		"codex":    {down, "\x1b[1;1:3A", "\x1b[C", left},
		"goose":    {down, "\x0e"},
		"opencode": {down, ctrlP, ctrlR, ctrlY, kittyCtrlR},
		"claude":   {up, "\x1bOA", ctrlP, ctrlR, ctrlY},
	}
	for seat, keys := range quiet {
		for _, key := range keys {
			if s := keyed(seat, key); s.draft != 0 {
				t.Errorf("%s %q counted %d on an empty box", seat, key, s.draft)
			}
		}
	}
}

// Down can leave the line there, so only a send or a cancel releases it.
func TestARecalledLineIsReleasedOnlyByEnterOrCtrlC(t *testing.T) {
	for seat := range wordRubs {
		for _, stays := range [][]string{{up, down, down}, {up, "\x7f"}, {up, "\x15"}, {up, ctrlW}} {
			if s := keyed(seat, stays...); s.draft == 0 {
				t.Errorf("%s %q released the box", seat, stays)
			}
		}
		for _, release := range []string{"\r", ctrlC, kittyCtrlC, "\x1b[13u"} {
			if s := keyed(seat, up, release); s.draft != 0 || s.draftHold() != "" {
				t.Errorf("%s after %q: draft %d, hold %q", seat, release, s.draft, s.draftHold())
			}
		}
	}
}

// Measured on codex and goose: a search closed by Enter, Ctrl+C or Esc leaves a line.
func TestLeavingAHistorySearchSendsNothing(t *testing.T) {
	for _, seat := range []string{"codex", "goose"} {
		for _, exit := range [][]string{{"\r"}, {ctrlC}, {kittyCtrlC}} {
			s := keyed(seat, append([]string{"keep", ctrlR, "zz"}, exit...)...)
			if s.draft == 0 {
				t.Errorf("%s %q cleared a box the search left full", seat, exit)
			}
			if s.trackDraft([]byte("\r")); s.draft != 0 {
				t.Errorf("%s: the send after %q left %d", seat, exit, s.draft)
			}
		}
		if s := keyed(seat, ctrlR, kittyEsc, "send", "\r"); s.draft != 0 {
			t.Errorf("%s: after Esc the next Enter left %d", seat, s.draft)
		}
	}
}
