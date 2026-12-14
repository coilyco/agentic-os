package main

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// wordRubs is how many trailing characters one word delete removes, for each harness
// whose box is not read, so its keys are followed. Measured, see references/kai-draft.md.
var wordRubs = map[string]func(tail []rune, alt bool) int{
	"codex":    codexRub,
	"opencode": opencodeRub,
	"goose":    gooseRub,
}

// recallChords are the Ctrl keys, beside Up, that put a line no key typed into a box.
var recallChords = map[string]string{"codex": "pry", "goose": "pry"}

// draftRune is a letter or digit every harness keeps in one word. A character of no
// known class ends a run, so a delete counts less than the harness took, never more.
func draftRune(r rune) bool {
	if r < utf8.RuneSelf {
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	return unicode.Is(unicode.Latin, r) || unicode.Is(unicode.Mn, r)
}

func wordRune(r rune) bool  { return r == '_' || draftRune(r) }
func punctRune(r rune) bool { return r < utf8.RuneSelf && r > ' ' && r != 0x7f && !wordRune(r) }
func blankRune(r rune) bool { return r == ' ' }

// trailing is how many runes at the end of tail pass.
func trailing(tail []rune, pass func(rune) bool) int {
	n := 0
	for n < len(tail) && pass(tail[len(tail)-1-n]) {
		n++
	}
	return n
}

// codexRub takes the spaces, then one run of word characters or of punctuation.
func codexRub(tail []rune, _ bool) int {
	spaces := trailing(tail, blankRune)
	rest := tail[:len(tail)-spaces]
	if n := trailing(rest, wordRune); n > 0 {
		return spaces + n
	}
	return spaces + trailing(rest, punctRune)
}

// opencodeRub takes one space or punctuation mark, then the word before it.
func opencodeRub(tail []rune, _ bool) int {
	if len(tail) == 0 {
		return 0
	}
	n := 0
	if last := tail[len(tail)-1]; blankRune(last) || punctRune(last) {
		n = 1
	}
	return n + trailing(tail[:len(tail)-n], wordRune)
}

// gooseRub takes a whitespace-delimited word on Ctrl+W, and on Alt+Backspace the
// letters and digits with whatever separates them from the cursor.
func gooseRub(tail []rune, alt bool) int {
	if !alt {
		spaces := trailing(tail, func(r rune) bool { return r != '\n' && unicode.IsSpace(r) })
		return spaces + trailing(tail[:len(tail)-spaces], func(r rune) bool { return !unicode.IsSpace(r) })
	}
	skip := trailing(tail, func(r rune) bool { return blankRune(r) || r == '_' || punctRune(r) })
	return skip + trailing(tail[:len(tail)-skip], draftRune)
}

// followed is whether this seat's keys are the only reading of its box, and known well
// enough to be followed.
func (s *ptySession) followed() bool { return wordRubs[s.seat] != nil }

// countsWords is whether the key count says the box holds more than whitespace. A
// moved cursor or a recalled line leaves the tail unable to say, so those count.
func (s *ptySession) countsWords() bool {
	if s.draft == 0 {
		return false
	}
	known := !s.keys.lost && len(s.keys.tail) == s.draft
	return !known || slices.ContainsFunc(s.keys.tail, func(r rune) bool { return !unicode.IsSpace(r) })
}

// typed counts one character a person typed.
func (s *ptySession) typed(r rune) {
	s.draft++
	s.keys.tail = append(s.keys.tail, r)
	s.keys.partial = nil
}

// typedByte counts the character b starts.
func (s *ptySession) typedByte(b byte) {
	s.typed(rune(b))
	if b >= 0xc0 {
		s.keys.partial = []byte{b}
	}
}

// continued finishes a character typedByte counted.
func (s *ptySession) continued(b byte) {
	if len(s.keys.partial) == 0 || len(s.keys.tail) == 0 {
		return
	}
	s.keys.partial = append(s.keys.partial, b)
	if utf8.FullRune(s.keys.partial) {
		s.keys.tail[len(s.keys.tail)-1], _ = utf8.DecodeRune(s.keys.partial)
		s.keys.partial = nil
	}
}

func (s *ptySession) clearDraft() {
	s.draft, s.keys.tail, s.keys.partial, s.keys.lost = 0, nil, nil, false
	s.keys.recalled, s.keys.searching, s.keys.kept = false, false, false
}

// enterOrCancel is Enter or Ctrl+C. In a history search either may only close it
// and leave a line in the box, and so may either at a popup or dialog (COI-4637).
func (s *ptySession) enterOrCancel() {
	switch {
	case s.keys.searching:
		s.keys.searching = false
	case s.mayNotSend():
		// What a completion puts in the box was never typed, so no delete counts it.
		s.keys.kept, s.keys.lost = true, true
	default:
		s.clearDraft()
	}
}

// popupMarks are the characters that open a popup, or lead a line codex refuses.
const popupMarks = "@$/"

// mayNotSend is whether a popup or dialog may take this Enter. Only a box that has
// been read empty can release the count again, so no other is held this way.
func (s *ptySession) mayNotSend() bool {
	return s.draft > 0 && s.keys.boxRead &&
		(s.keys.lost || strings.ContainsAny(string(s.keys.tail), popupMarks))
}

// recall counts a line the box may have brought back as a draft of unknown length.
func (s *ptySession) recall() {
	if !s.followed() {
		return
	}
	if s.draft == 0 {
		s.draft, s.keys.recalled = 1, true
	}
	s.keys.lost = true
}

// chord is Ctrl+P, Ctrl+R or Ctrl+Y, which recalls in some boxes and not in others.
func (s *ptySession) chord(key rune) {
	if !strings.ContainsRune(recallChords[s.seat], key) {
		s.loseCursor()
		return
	}
	s.keys.searching = s.keys.searching || key == 'r'
	s.recall()
}

// loseCursor marks a key that may have moved the cursor or changed the box unseen.
// Until the box is next cleared, a delete can no longer be counted.
func (s *ptySession) loseCursor() {
	if s.draft > 0 {
		s.keys.lost = true
	}
}

func (s *ptySession) unType() {
	// Behind a moved cursor a Backspace may delete nothing.
	if s.draft == 0 || (s.followed() && s.keys.lost) {
		return
	}
	s.draft--
	if n := len(s.keys.tail); n > 0 {
		s.keys.tail = s.keys.tail[:n-1]
	}
}

// killLine is Ctrl+U, which takes from the cursor back to the start of its line.
func (s *ptySession) killLine() {
	if !s.followed() {
		s.clearDraft()
		return
	}
	if s.keys.lost {
		return
	}
	s.keys.tail = s.keys.tail[:len(s.keys.tail)-trailing(s.keys.tail, func(r rune) bool { return r != '\n' })]
	s.draft = len(s.keys.tail)
}

// wordDelete is Ctrl+W, or with alt Alt+Backspace.
func (s *ptySession) wordDelete(alt bool) {
	rub := wordRubs[s.seat]
	if rub == nil || s.keys.lost {
		return
	}
	s.keys.tail = s.keys.tail[:len(s.keys.tail)-rub(s.keys.tail, alt)]
	s.draft = len(s.keys.tail)
}
