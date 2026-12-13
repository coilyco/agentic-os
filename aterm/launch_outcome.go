package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// launchOutcomeWait is how long a launching send listens for the new seat to take
// the message or die. A var, for tests.
var launchOutcomeWait = 90 * time.Second

// A failure reason holds a launcher's refusal whole, and a peer's may be a little longer.
const (
	maxReason     = 400
	maxPeerReason = 500
	lastWordRows  = 4
)

// lastWords is the foot of a seat's screen, where a launcher says why it gave up,
// redacted since it can reach another host. Caller holds mu.
func (s *ptySession) lastWords() string {
	if s.scr == nil {
		return ""
	}
	rows := redactScreen(s.scr.text())
	var kept []string
	for i := len(rows) - 1; i >= 0 && len(kept) < lastWordRows; i-- {
		if row := strings.TrimSpace(rows[i]); row != "" {
			kept = append(kept, row)
		}
	}
	slices.Reverse(kept)
	return caretControls(strings.Join(kept, " "))
}

// neverTaken is why a message failed when its seat ended first. A seat opened for it
// says how it died (COI-4702). words is its lastWords.
func (s *ptySession) neverTaken(p *pendingSend, code int, by, words string) string {
	if !p.launched || endedOnPurpose(by) {
		return s.name + " ended before it was delivered"
	}
	why := fmt.Sprintf("%s exited %d before taking it", s.name, code)
	if words == "" {
		return why
	}
	// The end of a long screen is the part that says why, so the front is what goes.
	if room := maxReason - len(why) - len(": ..."); len(words) > room {
		cut := len(words) - room
		for cut < len(words) && !utf8.RuneStart(words[cut]) {
			cut++
		}
		words = "..." + words[cut:]
	}
	return why + ": " + words
}
