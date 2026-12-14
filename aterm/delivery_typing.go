package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// How the daemon's own typing shares a PTY with a person's keys without ever making
// them wait (COI-4422). See docs/aterm-daemon.md.

var (
	errTypedOver = errors.New("someone typed into its prompt before the message was sent, so no Enter was pressed and it may sit there unsent")
	// errNotTyped is a delivery that stood aside before its first byte, so it can retry.
	errNotTyped = errors.New("someone started typing before anything was typed")
)

// delivery is one message's use of a seat's PTY. base is the seat's edits when it was
// cleared to type, so a later count means a person has changed the box.
type delivery struct {
	s    *ptySession
	base uint64
	// started and entered are whether any of the message, and any Enter, was written.
	started, entered bool
	// note is what the sender should know about a message that did go in.
	note string
}

// strayShown is how much of a box's stray text a sender is told.
const strayShown = 80

func (t *delivery) noteStray(text string) {
	if text == "" {
		return
	}
	if runes := []rune(text); len(runes) > strayShown {
		text = string(runes[:strayShown]) + "…"
	}
	t.note = fmt.Sprintf("its input box already held unsent text, which went in with this message: %q", text)
	t.s.d.logf("delivery to %s: %s", t.s.name, t.note)
}

// editedAt is when a person last changed the box during this delivery, zero if never.
func (t *delivery) editedAt() time.Time {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	if t.s.edits == t.base {
		return time.Time{}
	}
	return t.s.editedLast
}

func (t *delivery) edited() bool { return !t.editedAt().IsZero() }

// put writes one piece of the message. The first is refused once a person has typed.
func (t *delivery) put(data []byte) error {
	t.s.writeMu.Lock()
	defer t.s.writeMu.Unlock()
	if !t.started && t.edited() {
		return errNotTyped
	}
	t.started = true
	return t.s.writePTY(data)
}

// enter presses Enter, unless a person has edited the box, since it would send that too.
func (t *delivery) enter() error {
	t.s.writeMu.Lock()
	defer t.s.writeMu.Unlock()
	if t.edited() {
		return errTypedOver
	}
	t.entered = true
	return t.s.writePTY([]byte("\r"))
}

// cardShown is whether a card is on screen now. Unlike cardReason it has no grace,
// which would hide text typed as a card closes. Caller holds mu.
func (s *ptySession) cardShown() bool {
	return s.scr != nil && (s.cardUp || showsCard(s.seat, strings.Join(s.cardLines(s.scr.text()), "\n")))
}

// cancelKey names an Escape or Ctrl-C in one input frame, nothing else a person typed.
func cancelKey(data []byte) string {
	for i := 0; i < len(data); i++ {
		switch {
		case data[i] == 0x03:
			return "Ctrl-C"
		case data[i] != 0x1b:
		case i == len(data)-1 || data[i+1] == 0x1b:
			return "Escape"
		case data[i+1] != '[':
			i++ // an Alt chord, or the start of an SS3 key or a terminal's reply
		default:
			end := i + 2
			for end < len(data) && (data[end] < 0x40 || data[end] > 0x7e) {
				end++
			}
			if end == len(data) {
				return ""
			}
			params, final := string(data[i+2:end]), data[end]
			i = end
			if final == '~' && params == "200" {
				closing := strings.Index(string(data[i+1:]), "\x1b[201~")
				if closing < 0 {
					return ""
				}
				i += closing
				continue
			}
			code, mods, event, ok := kittyKey(params)
			switch {
			case final != 'u' || !ok || event == kittyRelease:
			case code == 27 && mods == 0:
				return "Escape"
			case code == 'c' && mods == kittyCtrl:
				return "Ctrl-C"
			}
		}
	}
	return ""
}

// noteCancelKey logs an Escape or Ctrl-C arriving at a card, to tell a lost key from one
// never sent. No other key is logged, since its timing would time a password.
func (d *daemon) noteCancelKey(cl *client, session string, data []byte) {
	key := cancelKey(data)
	s := cl.attached[session]
	// Capped like a connection log, since a locked device's frames arrive here too.
	if key == "" || s == nil || cl.cancelsLogged >= connLogPerConn {
		return
	}
	s.mu.Lock()
	up := s.cardReason() != ""
	s.mu.Unlock()
	if !up {
		return
	}
	cl.cancelsLogged++
	d.logf("%s received at a card in %s from %s", key, s.name, cl.deviceName())
}
