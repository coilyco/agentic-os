package main

import (
	"strings"
	"syscall"
	"testing"
	"time"
)

// namedBox is claude's box as it idles: a named top rule, an empty box, the cursor in it.
func namedBox(cols int, name string) *screen {
	s := newScreen(6, cols)
	top := strings.Repeat("─", cols-len(name)-3) + " " + name + " ─"
	s.write([]byte("\x1b[1;1H" + top + "\x1b[2;1H❯ \x1b[3;1H" + strings.Repeat("─", cols) + "\x1b[2;3H"))
	return s
}

// COI-4430: "✳" is E2 9C B3, and the parser took its 0x9C for the end of the title.
func TestAControlStringPrintsNothingIntoTheBox(t *testing.T) {
	const name = "prod-director-daring-griffin"
	for _, sequence := range []string{
		"\x1b]0;✳ " + name + "\x07",
		"\x1b]0;✳ " + name + "\x1b\\",
		"\x1b]2;“quoted” Ünicode " + name + "\x07",
		"\x1bP✳ " + name + "\x1b\\",
		"\x1b_✳ " + name + "\x1b\\",
	} {
		// Whole, then a byte at a time, as a read may split it anywhere.
		for _, size := range []int{len(sequence), 1} {
			s := namedBox(145, name)
			before := strings.Join(s.text(), "\n")
			data := []byte(sequence)
			for start := 0; start < len(data); start += size {
				s.write(data[start:min(start+size, len(data))])
			}
			if got := strings.Join(s.text(), "\n"); got != before {
				t.Fatalf("%q in %d byte writes drew:\n%s", sequence, size, got)
			}
			if string(data) != sequence {
				t.Fatalf("the caller's bytes were changed: %q", data)
			}
		}
	}
	// The same bytes outside a control string still print.
	s := newScreen(2, 40)
	s.write([]byte("\x1b]0;✳ t\x07✳ done"))
	if got := s.text(); len(got) != 1 || got[0] != "✳ done" {
		t.Fatalf("text after a title = %q", got)
	}
}

// COI-4430: a named top rule is mostly name on a narrow screen, so the box read as
// unknown and each delivery waited out boxGrace.
func TestANamedTopRuleIsARuleAtAnyWidth(t *testing.T) {
	const name = "prod-director-daring-griffin"
	for _, cols := range []int{40, 80, 145, 200} {
		if readable, holds := boxHolds("claude", namedBox(cols, name).text(), "a message"); !readable || holds {
			t.Fatalf("at %d columns readable=%v holds=%v", cols, readable, holds)
		}
	}
}

func TestOnlyUnsentWordsAreStrayText(t *testing.T) {
	rule := strings.Repeat("─", 60)
	for _, tc := range []struct{ name, box, want string }{
		{"empty", "❯ ", ""},
		{"faint placeholder", "❯ \x1b[2mTry \"how does it work?\"\x1b[22m", ""},
		{"faint after a color", "❯ \x1b[38;5;246;2ma suggestion\x1b[0m", ""},
		{"claude's queue hint", "❯ Press up to edit queued messages", ""},
		{"a cursor on a placeholder", "❯ \x1b[7mT\x1b[27m\x1b[2mry it\x1b[22m", ""},
		{"typed", "❯ half a thought", "half a thought"},
		{"typed in a color whose arguments hold a 2", "❯ \x1b[38;2;2;2;2mred words\x1b[0m", "red words"},
		{"no prompt mark, a half drawn screen", "some transcript", ""},
	} {
		s := &ptySession{scr: newScreen(6, 60)}
		s.scr.write([]byte(rule + "\r\n" + tc.box + "\r\n" + rule))
		if got := s.strayText(); got != tc.want {
			t.Errorf("%s: stray = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A box already holding words still takes the message, and the sender is told at once.
func TestADeliveryIntoABoxWithStrayTextSaysSo(t *testing.T) {
	t.Setenv(fakeBoxStrayEnv, "half a thought ")
	token, _ := fakeBoxSeat(t, 200, 0, 0)
	started := time.Now()
	state := sendWaiting(t, token, "eng-junior", "do the thing", 30)
	if state.State != "delivered" || !strings.Contains(state.Reason, "unsent text") || !strings.Contains(state.Reason, `"half a thought"`) {
		t.Fatalf("state = %+v, want delivered naming the stray text", state)
	}
	if waited := time.Since(started); waited >= 5*time.Second {
		t.Fatalf("the report took %s", waited)
	}
}

func TestADeliveryIntoAnEmptyBoxHasNothingToSay(t *testing.T) {
	token, _ := fakeBoxSeat(t, 200, 0, 0)
	if state := sendWaiting(t, token, "eng-junior", "do the thing", 30); state.State != "delivered" || state.Reason != "" {
		t.Fatalf("state = %+v, want delivered with no note", state)
	}
}

// A box that cannot be read is no longer counted as delivered in silence.
func TestADeliveryIntoAnUnreadableBoxSaysItIsUnconfirmed(t *testing.T) {
	defer func(w time.Duration) { boxGrace = w }(boxGrace)
	boxGrace = 500 * time.Millisecond
	testDaemon(t)
	sender := dialTest(t)
	sender.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	token := sender.token()
	// Ready by its words and its paste mode, with no box to read.
	dialTest(t).spawn("eng-junior-beetle-ox", "eng-junior", "Beetle-Ox", `printf 'Try "x"\033[?2004h\n'; cat >/dev/null`)
	state := sendWaiting(t, token, "eng-junior", "do the thing", 30)
	if state.State != "delivered" || !strings.Contains(state.Reason, "could not be read") {
		t.Fatalf("state = %+v, want delivered but unconfirmed", state)
	}
}

// COI-4430: going to a seat or switching between seats types nothing into any of them.
func TestSwitchingSeatsWritesNothingIntoAnInputBox(t *testing.T) {
	testDaemon(t)
	names := []string{"eng-platform-beetle-ox", "eng-junior-beetle-ox"}
	for _, name := range names {
		dialTest(t).spawn(name, "eng-platform", "Beetle-Ox", `stty raw -echo; printf 'READY\r\n'; exec cat -v`)
	}
	window := dialTest(t)
	for _, name := range []string{names[0], names[1], names[0], names[1]} {
		for _, message := range []frame{
			{Type: "attach", Session: name, Replay: true, Rows: 30, Cols: 100},
			{Type: "size", Session: name, Rows: 40, Cols: 120},
			{Type: "detach", Session: name},
		} {
			if err := window.c.write(message); err != nil {
				t.Fatalf("%s: %v", message.Type, err)
			}
		}
	}
	for _, name := range names {
		again := dialTest(t)
		if err := again.c.write(frame{Type: "attach", Session: name, Replay: true}); err != nil {
			t.Fatalf("attach: %v", err)
		}
		again.until("READY\r\n")
		again.drain(500 * time.Millisecond)
		if _, after, _ := strings.Cut(again.output.String(), "READY\r\n"); after != "" {
			t.Fatalf("%s was typed into: %q", name, after)
		}
	}
}

// COI-4430: a restarted daemon rebuilds the screen from recent output only, so it asks
// the program to draw it all again.
func TestAnAdoptedSeatIsAskedToRepaint(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	mailSeat(t, "goose-evie", "goose", "Evie", `trap 'echo SIZE=$(stty size)' WINCH; printf 'READY\n'; while :; do sleep 0.1; done`)
	rig.killDaemon(syscall.SIGTERM)
	rig.startDaemon()
	again := dialTest(t)
	if _, err := again.c.request(frame{Type: "attach", Session: "goose-evie", Replay: true}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	again.untilMatch("a smaller size, then the seat's own", func(output string) bool {
		_, rest, found := strings.Cut(output, "SIZE=23 200")
		return found && strings.Contains(rest, "SIZE=24 200")
	})
}
