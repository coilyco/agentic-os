package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// typedBound is far under any delivery wait these fakes cause, and far over one write.
const typedBound = 2 * time.Second

// COI-4422: a person's keys waited for the delivery in progress to be confirmed.
func TestAPersonsKeyReachesThePTYDuringADelivery(t *testing.T) {
	// The seat takes the paste and then no Enter, so the delivery stays unconfirmed.
	token, target := fakeBusyBoxSeat(t, 200, 0, 0, 600000)
	done := make(chan peerMessage, 1)
	go func() { done <- sendWaiting(t, token, "eng-junior", "do the thing", 60) }()
	target.until("❯ [from eng-platform Beetle-Ox] do the thing")

	typed := time.Now()
	if err := target.c.write(frame{Type: "input", Session: "eng-junior-beetle-ox", Data: []byte("zq9")}); err != nil {
		t.Fatalf("type: %v", err)
	}
	target.until("do the thingzq9")
	if waited := time.Since(typed); waited > typedBound {
		t.Fatalf("the key took %s to reach the PTY", waited)
	}

	// The key is in the box with the message, so no further Enter may submit both.
	select {
	case state := <-done:
		if state.State != "failed" || !strings.Contains(state.Reason, "someone typed") {
			t.Fatalf("state = %+v, want failed because a person typed into the box", state)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the delivery never gave up on the box a person typed into")
	}
	target.drain(500 * time.Millisecond)
	if strings.Contains(target.output.String(), "SUBMITTED") {
		t.Fatalf("an Enter submitted the person's text:\n%q", target.output.String())
	}
}

// A card opened by the paste is answered with keys that go to it, not the box, so they
// reach the PTY at once and the delivery still presses its own Enter afterwards.
func TestAPersonAnswersACardDuringADeliveryAndItStillLands(t *testing.T) {
	token, target := fakeCardBoxSeat(t, 200, 0, 0, 0, 5000)
	done := make(chan peerMessage, 1)
	go func() { done <- sendWaiting(t, token, "eng-junior", "do the thing", 60) }()
	target.until("Do you want to proceed?")

	typed := time.Now()
	if err := target.c.write(frame{Type: "input", Session: "eng-junior-beetle-ox", Data: []byte("\r")}); err != nil {
		t.Fatalf("type: %v", err)
	}
	target.until("ENTER_IN_CARD")
	if waited := time.Since(typed); waited > typedBound {
		t.Fatalf("the Enter took %s to reach the card", waited)
	}

	select {
	case state := <-done:
		if state.State != "delivered" {
			t.Fatalf("state = %+v, want delivered once the card closed", state)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the delivery never settled")
	}
}

func TestOnlyEscapeAndCtrlCAtACardAreLogged(t *testing.T) {
	card := "Do you want to proceed?\r\n1. Yes\r\nEsc to cancel\r\n"
	for _, testCase := range []struct {
		name, screen, input, want string
	}{
		{"Escape", card, "\x1b", "Escape"},
		{"kitty Escape", card, "\x1b[27u", "Escape"},
		{"Esc Esc in one frame", card, "\x1b\x1b", "Escape"},
		{"Ctrl-C", card, "\x03", "Ctrl-C"},
		{"kitty Ctrl-C", card, "\x1b[99;5u", "Ctrl-C"},
		{"a letter", card, "y", ""},
		{"Enter", card, "\r", ""},
		{"an arrow", card, "\x1b[B", ""},
		{"a focus report", card, "\x1b[I", ""},
		{"a kitty Escape release", card, "\x1b[27;1:3u", ""},
		{"a paste holding byte 3", card, "\x1b[200~a\x03b\x1b[201~", ""},
		{"Escape with no card", "❯ \r\n", "\x1b", ""},
		{"Ctrl-C with no card", "❯ \r\n", "\x03", ""},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			logs := &lineCapture{}
			d := newDaemon(logs.logf)
			s := &ptySession{d: d, name: "scientist-evie", seat: "claude", scr: newScreen(24, 80)}
			s.scr.write([]byte(testCase.screen))
			c := &conn{}
			cl := &client{c: c, peerStanding: peerStanding{web: true, device: "pixel"},
				owned: map[string]bool{s.name: true}, attached: map[string]*ptySession{s.name: s}}
			// The session has no holder, so the write fails after the line is logged.
			_ = d.handle(cl, frame{Type: "input", Session: s.name, Data: []byte(testCase.input)})

			logs.mu.Lock()
			defer logs.mu.Unlock()
			if testCase.want == "" {
				if len(logs.lines) != 0 {
					t.Fatalf("logged %q, want nothing", logs.lines)
				}
				return
			}
			want := testCase.want + " received at a card in scientist-evie from pixel"
			if len(logs.lines) != 1 || logs.lines[0] != want {
				t.Fatalf("logged %q, want %q", logs.lines, want)
			}
		})
	}
}

// What a terminal reports by itself, and a lone Escape, leave the box as it was.
func TestTrackDraftSaysWhichInputCanChangeTheBox(t *testing.T) {
	for input, want := range map[string]bool{
		"a": true, "\r": true, "\x7f": true, "\x03": true, "\t": true,
		"\x1b[A": true, "\x1bOA": true, "\x1b\r": true, "\x1b[200~x\x1b[201~": true,
		"\x1b[97u": true, "\x1b[99;5u": true, "\x1b[13;2u": true,
		"\x1b": false, "\x1b\x1b": false, "\x1b[27u": false, "\x1b[97;1:3u": false,
		"\x1b[57441;2u": false, "\x1b[?1u": false, "\x1b[I": false, "\x1b[O": false,
		"\x1b[?62;22c": false, "\x1b[12;40R": false, "\x1b[?2004;1$y": false,
		"\x1b[<0;10;5M": false, "\x1b[<0;10;5m": false, "\x1b[M !!": false,
		"\x1b]11;rgb:0000/0000/0000\x07": false,
	} {
		if got := (&ptySession{}).trackDraft([]byte(input)); got != want {
			t.Errorf("trackDraft(%q) = %t, want %t", input, got, want)
		}
	}
}

func TestADeliveryStandsAsideBeforeItsFirstByteOnly(t *testing.T) {
	s := &ptySession{}
	fresh := &delivery{s: s, base: s.edits}
	s.edits++
	s.editedLast = time.Now()
	if err := fresh.put([]byte("x")); !errors.Is(err, errNotTyped) {
		t.Fatalf("put after a person typed = %v, want errNotTyped", err)
	}
	// Half a message is worse than a whole one left unsent, so a begun one finishes.
	begun := &delivery{s: s, base: s.edits - 1, started: true}
	if err := begun.put([]byte("x")); errors.Is(err, errNotTyped) {
		t.Fatal("a begun message was cut off")
	}
	if err := begun.enter(); !errors.Is(err, errTypedOver) {
		t.Fatalf("enter after a person typed = %v, want errTypedOver", err)
	}
}

func TestATypedCommandIsRefusedDuringADeliveryAndDoesNotWait(t *testing.T) {
	s := &ptySession{name: "scientist-evie"}
	s.deliverMu.Lock()
	defer s.deliverMu.Unlock()
	err := s.typeCommand("/clear")
	if err == nil || !strings.Contains(err.Error(), "was not typed") {
		t.Fatalf("typeCommand = %v, want a refusal", err)
	}
}

func TestEscapeAndAFocusReportDuringADeliveryDoNotWithholdItsEnter(t *testing.T) {
	token, target := fakeBusyBoxSeat(t, 200, 0, 0, 2500)
	done := make(chan peerMessage, 1)
	go func() { done <- sendWaiting(t, token, "eng-junior", "do the thing", 60) }()
	target.until("❯ [from eng-platform Beetle-Ox] do the thing")
	// The fake swallows five bytes after an ESC, so each report carries exactly five.
	for _, report := range []string{"\x1b[27;u", "\x1b[?62c"} {
		if err := target.c.write(frame{Type: "input", Session: "eng-junior-beetle-ox", Data: []byte(report)}); err != nil {
			t.Fatalf("type: %v", err)
		}
	}
	select {
	case state := <-done:
		if state.State != "delivered" {
			t.Fatalf("state = %+v, want delivered", state)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the delivery never settled")
	}
}
