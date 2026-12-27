package main

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Only a whole stamped message showing on screen is discounted, since a missed card
// lets Enter answer it (COI-4927, references/seat-state.md).

// echoesKept is how many quoting messages a session remembers.
const echoesKept = 8

// glyphs is text without what a harness adds or moves as it wraps: spaces and borders.
func glyphs(text string) string { return strings.Map(glyph, text) }

func glyph(r rune) rune {
	if unicode.IsSpace(r) || (r >= 0x2500 && r <= 0x259f) {
		return -1
	}
	return r
}

// quotesCard says whether text holds any of the seat's card words.
func quotesCard(seat, text string) bool {
	for _, sig := range heldScreensOf(seat) {
		for _, mark := range sig.marks {
			if mark.MatchString(text) {
				return true
			}
		}
	}
	return false
}

// noteEcho keeps a typed message that quotes card words. An unstamped one is never
// kept: its words alone could be a real card's.
func (s *ptySession) noteEcho(text string) {
	if !strings.HasPrefix(text, envelopeOpen) || !quotesCard(s.seat, text) {
		return
	}
	echo := glyphs(text)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.echoes = append(slices.DeleteFunc(s.echoes, func(old string) bool { return old == echo }), echo)
	if over := len(s.echoes) - echoesKept; over > 0 {
		s.echoes = s.echoes[over:]
	}
}

// cardLines is the screen as the card detector reads it. Caller holds mu.
func (s *ptySession) cardLines(lines []string) []string {
	if len(s.echoes) == 0 || !showsCard(s.seat, strings.Join(lines, "\n")) {
		return lines
	}
	return unechoed(lines, s.echoes)
}

// unechoed is the screen with each echo, wherever all of it shows, blanked.
func unechoed(lines, echoes []string) []string {
	type cell struct{ row, col int }
	var seen strings.Builder
	var cells []cell
	rows := make([][]rune, len(lines))
	for row, line := range lines {
		rows[row] = []rune(line)
		for col, r := range rows[row] {
			if glyph(r) >= 0 {
				seen.WriteRune(r)
				cells = append(cells, cell{row, col})
			}
		}
	}
	text := seen.String()
	for _, echo := range echoes {
		for from := 0; echo != ""; {
			at := strings.Index(text[from:], echo)
			if at < 0 {
				break
			}
			at += from
			first := utf8.RuneCountInString(text[:at])
			for _, c := range cells[first : first+utf8.RuneCountInString(echo)] {
				rows[c.row][c.col] = ' '
			}
			from = at + len(echo)
		}
	}
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = string(row)
	}
	return out
}
