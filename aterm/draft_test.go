package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// Each box here is one claude 2.1.346 drew, or one a treehouse send reported on
// COI-4464 and COI-4597.

// boxScreen is claude's box holding rows, with the cursor at a column of its first row.
func boxScreen(cursor int, styled bool, rows ...string) *screen {
	rule := strings.Repeat("─", 100)
	if styled {
		rule = "\x1b[38;2;218;101;111m" + rule + "\x1b[39m"
	}
	s := newScreen(12, 100)
	s.write([]byte(rule + "\r\n" + strings.Join(rows, "\r\n") + "\r\n" + rule))
	s.write(fmt.Appendf(nil, "\x1b[2;%dH", cursor+1))
	return s
}

// onRow moves the cursor, to where typing on a later row leaves it.
func onRow(s *screen, row, cursor int) *screen {
	s.write(fmt.Appendf(nil, "\x1b[%d;%dH", row, cursor+1))
	return s
}

// colouredBelow is a seat that drew in colour, which claude does with no TERM too.
func colouredBelow(s *screen) *screen {
	s.write([]byte("\x1b7\x1b[10;1H\x1b[38;5;34m+ added\x1b[39m \x1b[2m12\x1b[22m\x1b8"))
	return s
}

// typedCursor is where the cursor sits after text typed into an empty box.
func typedCursor(text string) int { return 2 + len([]rune(text)) }

const mark, shellPrompt = "❯ ", "! "

func TestClaudesOwnTextIsNeverReadAsTyped(t *testing.T) {
	const empty = 2
	for _, tc := range []struct {
		name   string
		box    *screen
		counts bool
		text   string
		shell  bool
	}{
		{"COI-4464 placeholder, no TERM", boxScreen(empty, false, mark+`Try "write a test for <filepath>"`), false, "", false},
		{"COI-4464 placeholder, faint", boxScreen(empty, true, mark+"\x1b[2mTry \"fix typecheck errors\"\x1b[22m"), false, "", false},
		{"COI-4597 suggestion, no TERM", boxScreen(empty, false, mark+"merge the green PRs and report to prod-director"), false, "", false},
		{"COI-4597 suggestion, faint", boxScreen(empty, true, mark+"\x1b[2mMerge #337 once #336 lands\x1b[22m"), false, "", false},
		{"COI-4649 suggestion, no TERM, colour elsewhere", colouredBelow(boxScreen(empty, false, mark+"merge deploy#367 when green and roll the pod")), false, "", false},
		{"typed, no TERM, colour elsewhere", colouredBelow(boxScreen(typedCursor("half a thought"), false, mark+"half a thought")), false, "half a thought", false},
		{"a cursor drawn over a placeholder", boxScreen(empty, true, mark+"\x1b[7mT\x1b[27m\x1b[2mry it\x1b[22m"), false, "", false},
		{"queued messages", boxScreen(empty, true, mark+queuedHint), false, "", false},
		{"empty", boxScreen(empty, false, mark), false, "", false},
		{"typed", boxScreen(typedCursor("half a thought"), false, mark+"half a thought"), true, "half a thought", false},
		{"typed, keys not counted", boxScreen(typedCursor("half a thought"), false, mark+"half a thought"), false, "half a thought", false},
		{"typed, cursor sent home", boxScreen(empty, false, mark+"half a thought"), true, "half a thought", false},
		{"styled, cursor home, keys not counted", boxScreen(empty, true, mark+"half a thought"), false, "half a thought", false},
		{"one character", boxScreen(typedCursor("y"), false, mark+"y"), false, "y", false},
		{"a slash", boxScreen(typedCursor("/"), true, mark+"/"), false, "/", false},
		{"recalled from history", boxScreen(typedCursor("say ok"), false, mark+"say ok"), false, "say ok", false},
		{"second line only", onRow(boxScreen(empty, false, mark, "  second line"), 3, typedCursor("second line")), false, "second line", false},
		{"shell mode", boxScreen(typedCursor(" gcloud auth login"), false, shellPrompt+" gcloud auth login"), true, "gcloud auth login", true},
		{"shell mode, empty", boxScreen(empty, true, shellPrompt+"\x1b[2mTry \"create a util logging.py\"\x1b[22m"), true, "", true},
		{"shell mode, empty, no TERM", boxScreen(empty, false, shellPrompt+`Try "how does <filepath> work?"`), false, "", true},
	} {
		text, shell, ok := tc.box.claudeInput(tc.counts)
		if !ok || text != tc.text || shell != tc.shell {
			t.Errorf("%s: text %q shell %v ok %v, want %q %v", tc.name, text, shell, ok, tc.text, tc.shell)
		}
	}
}

// draftedSession is a claude session over box, with keys counted an hour ago.
func draftedSession(box *screen, counted int) *ptySession {
	long := time.Now().Add(-time.Hour)
	return &ptySession{name: "eng-junior-beetle-ox", seat: "claude", scr: box, draft: counted, lastInput: long, lastOutput: long.Add(time.Second)}
}

func TestADraftHoldsHoweverOldItIs(t *testing.T) {
	typed := boxScreen(typedCursor("half a thought"), false, mark+"half a thought")
	shell := boxScreen(2, false, shellPrompt)
	empty := boxScreen(2, false, mark)
	codex := draftedSession(nil, 1)
	codex.seat = "codex"
	for _, tc := range []struct {
		name    string
		session *ptySession
		want    string
	}{
		{"an hour old draft", draftedSession(typed, 14), "unsent draft"},
		{"a draft no key was counted for", draftedSession(typed, 0), "unsent draft"},
		{"shell mode", draftedSession(shell, 0), "shell mode"},
		{"a stale count over an empty box", draftedSession(empty, 3), ""},
		{"a harness whose box is not read", codex, "unsent draft"},
	} {
		got := tc.session.holdReason(time.Now())
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: hold = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A composer send is the operator's own, yet its Enter would submit the draft with it.
func TestAComposerSendHoldsForADraftAndForShellMode(t *testing.T) {
	composed := &pendingSend{human: true}
	draft := boxScreen(typedCursor("half"), false, mark+"half")
	if got := draftedSession(draft, 4).sendHold(composed, time.Now()); !strings.Contains(got, "unsent draft") {
		t.Errorf("a composer send over a draft = %q, want a hold", got)
	}
	if got := draftedSession(boxScreen(2, false, shellPrompt), 0).sendHold(composed, time.Now()); !strings.Contains(got, "shell mode") {
		t.Errorf("a composer send into shell mode = %q, want a hold", got)
	}
	if got := draftedSession(boxScreen(2, false, mark), 0).sendHold(composed, time.Now()); got != "" {
		t.Errorf("a composer send into an empty box held: %q", got)
	}
}

func TestAClearOrCloseRefusesADraftNoKeyWasCountedFor(t *testing.T) {
	s := draftedSession(boxScreen(typedCursor("half a thought"), false, mark+"half a thought"), 0)
	if got := s.operatorHold(time.Now()); got != "the operator's unsent draft" {
		t.Fatalf("operatorHold = %q", got)
	}
}

func TestKeysThatAnswerACardAreNotADraft(t *testing.T) {
	rows := strings.Split(recordedScreens(t)["q1.txt"], "\n")
	s := &ptySession{seat: "claude", scr: newScreen(len(rows)+2, 250)}
	s.scr.write([]byte(strings.Join(rows, "\r\n")))
	_ = s.typeInput([]byte("1"))
	if s.draft != 0 {
		t.Fatalf("draft = %d after answering a card", s.draft)
	}
}

func TestOnlyTheDaemonsOwnLeftoverDoesNotHold(t *testing.T) {
	const message = "[from eng-platform Beetle-Ox] do the thing"
	box := boxScreen(typedCursor(message), false, mark+message)
	s := draftedSession(box, 0)
	s.leftover = message
	if got := s.holdReason(time.Now()); got != "" {
		t.Errorf("held on its own earlier message: %q", got)
	}
	if got := draftedSession(box, 0).holdReason(time.Now()); got == "" {
		t.Error("text the daemon has no record of typing did not hold")
	}
	s.draft = 1
	if got := s.holdReason(time.Now()); got == "" {
		t.Error("a person's key after the leftover did not hold")
	}
}

// COI-4816: a launch must know that no person is at its terminal, and a windowed
// one opened from a headless seat must not inherit the mark.
func TestOnlyAHeadlessSpawnIsMarkedUnattended(t *testing.T) {
	mark := sessionOriginEnv + "=" + originHeadless
	inherited := []string{"HOME=/h", mark}
	for origin, want := range map[string]int{originHeadless: 1, originWindow: 0, "": 0} {
		got := withSessionOrigin(inherited, origin)
		count := 0
		for _, entry := range got {
			if entry == mark {
				count++
			}
		}
		if count != want || !slices.Contains(got, "HOME=/h") {
			t.Errorf("origin %q: %q, want %d mark(s)", origin, got, want)
		}
	}
}

func TestASeatIsNamedATerminalOnlyWhenItsLauncherNamedNone(t *testing.T) {
	got := sessionEnv([]string{"HOME=/h"}, "s", "tok")
	for _, want := range []string{"TERM=xterm-256color", "COLORTERM=truecolor"} {
		if !slices.Contains(got, want) {
			t.Errorf("no %s in %q", want, got)
		}
	}
	for _, named := range []string{"xterm-kitty", "dumb"} {
		got = sessionEnv([]string{"TERM=" + named}, "s", "tok")
		if !slices.Contains(got, "TERM="+named) || slices.Contains(got, "TERM=xterm-256color") {
			t.Errorf("TERM=%s was not kept: %q", named, got)
		}
	}
}

// COI-4464 and COI-4597: claude's own text in an empty box is neither held for nor
// reported as sent.
func TestASendPastClaudesOwnTextReportsNothing(t *testing.T) {
	for _, hint := range []string{`Try "write a test for <filepath>"`, "merge the green PRs and report to prod-director"} {
		t.Run(hint, func(t *testing.T) {
			t.Setenv(fakeBoxPlainEnv, "1")
			t.Setenv(fakeBoxHintEnv, hint)
			token, target := fakeBoxSeat(t, 200, 0, 0)
			state := sendWaiting(t, token, "eng-junior", "do the thing", 30)
			if state.State != "delivered" || state.Reason != "" {
				t.Fatalf("state = %+v, want delivered with no note", state)
			}
			target.until("SUBMITTED [from eng-platform Beetle-Ox] do the thing\r\n")
		})
	}
}

// COI-4597: a person's unsent text is never submitted. The message waits, and goes alone
// once the box no longer holds theirs.
func TestASendNeverSubmitsATypedDraft(t *testing.T) {
	const message = "SUBMITTED [from eng-platform Beetle-Ox] do the thing\r\n"
	for _, tc := range []struct{ name, keys, held, release, theirs string }{
		{"a draft they then send", "half a thought", "unsent draft", "\r", "SUBMITTED half a thought\r\n"},
		{"a shell command", "! gcloud auth login", "shell mode", "\x15", ""},
		{"an empty shell prompt", "!", "shell mode", "\x15", ""},
		{"the cursor sent home", "half a thought\x01", "unsent draft", "\x15", ""},
		{"one character", "y", "unsent draft", "\x15", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token, target := fakeBoxSeat(t, 200, 0, 0)
			target.until("auto mode on")
			typeInto(t, target, "eng-junior-beetle-ox", tc.keys)
			draftedEventually(t, target, "eng-junior-beetle-ox", true)
			time.Sleep(typingHold + 200*time.Millisecond)
			state := sendWaiting(t, token, "eng-junior", "do the thing", 2)
			if state.State != "held" || !strings.Contains(state.Reason, tc.held) {
				t.Fatalf("state = %+v, want held for %q", state, tc.held)
			}
			if strings.Contains(target.output.String(), "SUBMITTED") {
				t.Fatalf("something was submitted over the draft: %q", target.output.String())
			}
			typeInto(t, target, "eng-junior-beetle-ox", tc.release)
			target.until(message)
			if tc.theirs != "" && !strings.Contains(target.output.String(), tc.theirs) {
				t.Fatalf("their draft did not go alone: %q", target.output.String())
			}
		})
	}
}

// The same hold for a draft typed before this daemon counted any key, as after a restart.
func TestASendHoldsForADraftAlreadyInTheBox(t *testing.T) {
	t.Setenv(fakeBoxStrayEnv, "half a thought")
	token, target := fakeBoxSeat(t, 200, 0, 0)
	target.until("half a thought")
	state := sendWaiting(t, token, "eng-junior", "do the thing", 3)
	if state.State != "held" || !strings.Contains(state.Reason, "unsent draft") {
		t.Fatalf("state = %+v, want held for the draft", state)
	}
	if strings.Contains(target.output.String(), "SUBMITTED") {
		t.Fatal("the draft was submitted")
	}
}

// A message claude never took must not leave the seat holding every later one.
func TestTheNextSendTakesTheDaemonsOwnLeftoverWithIt(t *testing.T) {
	defer func(w time.Duration, r int) { enterGap, claudeEnters = w, r }(enterGap, claudeEnters)
	enterGap, claudeEnters = 300*time.Millisecond, 2
	token, target := fakeBoxSeat(t, 200, 3, 0)
	if state := sendWaiting(t, token, "eng-junior", "first thing", 30); state.State != "failed" {
		t.Fatalf("state = %+v, want the first Enter and its retries dropped", state)
	}
	if state := sendWaiting(t, token, "eng-junior", "second thing", 30); state.State != "delivered" {
		t.Fatalf("state = %+v, want the second delivered", state)
	}
	target.until("second thing\r\n")
}
