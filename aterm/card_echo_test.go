package main

import (
	"slices"
	"strings"
	"testing"
)

const quoting = `[from treehouse daemon, sent 15:35Z, <1m ago] eng is held: "Do you want to proceed? Would you like to run it? Permission required"`

// wrapped is text as a harness draws it: cut at width, each row with the same margin.
func wrapped(text string, width int, first, rest string) []string {
	var rows []string
	for margin := first; text != ""; margin = rest {
		cut := min(width, len(text))
		rows = append(rows, margin+strings.TrimSpace(text[:cut]))
		text = text[cut:]
	}
	return rows
}

func TestAQuotedCardPhraseIsNotACard(t *testing.T) {
	for seat, margins := range map[string][2]string{
		"claude": {"> ", "  "}, "codex": {"› ", "  "}, "opencode": {"┃  ", "┃  "},
	} {
		for _, width := range []int{19, 33, 60, 400} {
			s := &ptySession{seat: seat}
			s.noteEcho(quoting)
			screen := append(wrapped(quoting, width, margins[0], margins[1]), "", "working on it")
			if !showsCard(seat, strings.Join(wrapped(quoting, 400, margins[0], margins[1]), "\n")) {
				t.Fatalf("%s: the quote alone must read as a card, or this proves nothing", seat)
			}
			if left := s.cardLines(screen); showsCard(seat, strings.Join(left, "\n")) {
				t.Errorf("%s at %d: the echo still reads as a card:\n%s", seat, width, strings.Join(left, "\n"))
			}
		}
	}
}

// The unsafe direction: a card that is really up must still hold the seat.
func TestARealCardStillHoldsBesideItsQuote(t *testing.T) {
	s := &ptySession{seat: "claude"}
	s.noteEcho(quoting)
	for name, screen := range map[string][]string{
		"under the echo":       append(wrapped(quoting, 60, "> ", "  "), "  rm -rf build", "  Do you want to proceed?", "  ❯ 1. Yes"),
		"alone":                {"  Do you want to proceed?", "  ❯ 1. Yes"},
		"an echo cut off":      wrapped(quoting, 60, "> ", "  ")[1:],
		"the same words alone": {"Do you want to proceed? Would you like to run it? Permission required"},
	} {
		if !showsCard("claude", strings.Join(s.cardLines(screen), "\n")) {
			t.Errorf("%s: no card read on %q", name, screen)
		}
	}
}

func TestOnlyAStampedQuoteIsRemembered(t *testing.T) {
	s := &ptySession{seat: "codex"}
	s.noteEcho("Yes, proceed")
	s.noteEcho("[from game-dev Whale, sent 15:35Z, <1m ago] the build is green")
	if len(s.echoes) != 0 {
		t.Fatalf("kept %q, want only a stamped message quoting card words", s.echoes)
	}
	for range echoesKept + 3 {
		s.noteEcho(quoting)
	}
	if !slices.Equal(s.echoes, []string{glyphs(quoting)}) {
		t.Fatalf("kept %d, want one of each", len(s.echoes))
	}
}
