package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeBoxCommand plays claude: boot, dropped Enters (COI-2474), lag (COI-2300), deaf
// mid-turn (COI-2619), a card at the paste (COI-2653). Args: boot/drops/lag/deaf/card
const fakeBoxCommand = "fake-claude-box"

// fakeBoxStrayEnv is text the fake's box already holds when it comes up.
const fakeBoxStrayEnv = "ATERM_FAKE_BOX_STRAY"

// fakeBoxHintEnv is what the fake draws in an empty box with no style, as claude does
// on a terminal nothing named.
const fakeBoxHintEnv = "ATERM_FAKE_BOX_HINT"

func runFakeBox() {
	boot, _ := strconv.Atoi(os.Args[2])
	drops, _ := strconv.Atoi(os.Args[3])
	lag, _ := strconv.Atoi(os.Args[4])
	deaf := 0
	if len(os.Args) > 5 {
		deaf, _ = strconv.Atoi(os.Args[5])
	}
	card := 0
	if len(os.Args) > 6 {
		card, _ = strconv.Atoi(os.Args[6])
	}
	fmt.Print("\x1b[?2004h")
	time.Sleep(time.Duration(boot) * time.Millisecond)
	var sent []string
	var input strings.Builder
	var mu sync.Mutex
	cardUntil := time.Time{}
	input.WriteString(os.Getenv(fakeBoxStrayEnv))
	// home is whether the cursor was sent to the start of the input.
	home := false
	draw := func(placeholder string) {
		if time.Now().Before(cardUntil) {
			return
		}
		fmt.Print("\x1b[2J\x1b[H")
		for _, line := range sent {
			fmt.Printf("> %s\r\n", line)
		}
		if deaf > 0 {
			fmt.Print("✻ Working… (12s · ↓ 1.2k tokens)\r\n")
		}
		rule := strings.Repeat("─", 60)
		if os.Getenv(fakeBoxPlainEnv) == "" {
			rule = "\x1b[38;5;174m" + rule + "\x1b[39m"
		} else {
			// A claude with no TERM still colours some of its transcript (COI-4649).
			fmt.Print("\x1b[38;5;34m+ added\x1b[39m\r\n")
		}
		mark, body := "❯", input.String()
		if rest, shell := strings.CutPrefix(body, "!"); shell {
			mark, body = "!", rest
		}
		if hint := os.Getenv(fakeBoxHintEnv); hint != "" && input.Len() == 0 {
			placeholder = hint
		}
		// The cursor is saved where claude leaves it, past the typed text.
		start, end := "\x1b7", ""
		if !home {
			start, end = "", "\x1b7"
		}
		fmt.Printf("%s\r\n%s %s%s%s%s\r\n%s\r\n  auto mode on\r\n\x1b8", rule, mark, start, body, end, placeholder, rule)
	}
	// Faint, as claude draws it, so it does not read as typed.
	placeholder := "\x1b[2m Try \"how do I log an error?\"\x1b[22m"
	if os.Getenv(fakeBoxPlainEnv) != "" {
		placeholder = ""
	}
	if input.Len() > 0 {
		placeholder = ""
	}
	draw(placeholder)
	deafUntil := time.Now().Add(time.Duration(deaf) * time.Millisecond)
	time.Sleep(time.Duration(lag) * time.Millisecond)
	reader := bufio.NewReader(os.Stdin)
	inPaste := false
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return
		}
		switch {
		case b == 0x1b:
			seq := make([]byte, 5)
			n := 0
			for ; n < len(seq); n++ {
				if seq[n], err = reader.ReadByte(); err != nil {
					return
				}
				if seq[n] == '~' {
					n++
					break
				}
			}
			inPaste = string(seq[:n]) == "[200~"
			if string(seq[:n]) == "[201~" && card > 0 {
				mu.Lock()
				cardUntil = time.Now().Add(time.Duration(card) * time.Millisecond)
				fmt.Print("\x1b[2J\x1b[HDo you want to proceed?\r\n1. Yes\r\nEsc to cancel\r\n")
				mu.Unlock()
				card = 0
				time.AfterFunc(time.Until(cardUntil), func() {
					mu.Lock()
					defer mu.Unlock()
					draw("")
				})
			}
			if !inPaste {
				draw("")
			}
		case b == '\r' && !inPaste && time.Now().Before(cardUntil):
			fmt.Print("ENTER_IN_CARD\r\n")
		case b == '\r' && !inPaste:
			if time.Now().Before(deafUntil) {
				continue
			}
			if drops > 0 {
				drops--
				continue
			}
			home = false
			sent = append(sent, input.String())
			fmt.Printf("SUBMITTED %s\r\n", input.String())
			input.Reset()
			draw("")
		case b == 0x01 && !inPaste:
			home = true
			draw("")
		case b == 0x15 && !inPaste:
			home = false
			input.Reset()
			draw("")
		default:
			input.WriteByte(b)
			if !inPaste {
				draw("")
			}
		}
	}
}

func fakeBoxSeat(t *testing.T, bootMillis, drops, lagMillis int) (token string, target *testClient) {
	t.Helper()
	return fakeBusyBoxSeat(t, bootMillis, drops, lagMillis, 0)
}

func fakeBusyBoxSeat(t *testing.T, bootMillis, drops, lagMillis, deafMillis int) (token string, target *testClient) {
	t.Helper()
	return fakeCardBoxSeat(t, bootMillis, drops, lagMillis, deafMillis, 0)
}

func fakeCardBoxSeat(t *testing.T, bootMillis, drops, lagMillis, deafMillis, cardMillis int) (token string, target *testClient) {
	t.Helper()
	testDaemon(t)
	sender := dialTest(t)
	sender.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	token = sender.token()
	target = dialTest(t)
	_, err := target.c.request(frame{
		Type: "spawn", Session: "eng-junior-beetle-ox", Role: "eng-junior", Identity: "Beetle-Ox", Seat: "claude",
		Argv: []string{"/bin/sh", "-c", fmt.Sprintf("stty raw -echo; exec %s %s %d %d %d %d %d", os.Args[0], fakeBoxCommand, bootMillis, drops, lagMillis, deafMillis, cardMillis)},
		Env:  os.Environ(), Cwd: "/", Rows: 24, Cols: 200,
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	return token, target
}

// The seat is not up when the message is sent and drops the first Enter after it
// comes up. The daemon must still get the text submitted, and report delivered only then.
func TestMessageQueuedForAStartingSeatIsSubmittedOnceItsPromptIsUp(t *testing.T) {
	token, target := fakeBoxSeat(t, 2500, 1, 0)
	state := sendWaiting(t, token, "eng-junior", "do the thing", 1)
	if state.State != "queued" {
		t.Fatalf("state = %+v, want queued while the seat is starting", state)
	}
	// Sends to one seat deliver in order, so the second one's receipt follows the first's.
	sendWaiting(t, token, "eng-junior", "second thing", 30)
	// Alone: a dropped Enter left unretried would submit it glued to the second message.
	target.until("SUBMITTED [from eng-platform Beetle-Ox] do the thing\r\n")
}

// A seat that never takes Enter must not be reported as delivered.
func TestMessageTypedButNeverSubmittedIsNotDelivered(t *testing.T) {
	defer func(w time.Duration, r int) { enterGap, claudeEnters = w, r }(enterGap, claudeEnters)
	enterGap, claudeEnters = 300*time.Millisecond, 2
	token, target := fakeBoxSeat(t, 200, 100, 0)
	state := sendWaiting(t, token, "eng-junior", "do the thing", 30)
	if state.State != "failed" || !strings.Contains(state.Reason, "not Enter") {
		t.Fatalf("state = %+v, want failed naming the unsent text", state)
	}
	if strings.Contains(target.output.String(), "SUBMITTED") {
		t.Fatal("the fake took an Enter it should have dropped")
	}
}

// COI-2300: a seat that has not read the paste yet shows an empty box, which is not a
// message sent. The daemon says delivered only once the seat has taken the Enter.
func TestMessageIsNotDeliveredWhileTheSeatHasNotReadItsInput(t *testing.T) {
	token, target := fakeBoxSeat(t, 200, 0, 2500)
	state := sendWaiting(t, token, "eng-junior", "do the thing", 30)
	if state.State != "delivered" {
		t.Fatalf("state = %+v, want delivered once the seat catches up", state)
	}
	target.drain(300 * time.Millisecond)
	if !strings.Contains(undated(target.output.String()), "SUBMITTED [from eng-platform Beetle-Ox] do the thing") {
		t.Fatal("delivered was reported before the seat took the Enter")
	}
}

// A message the seat never reads is failed, not delivered, once the arrival window ends.
func TestMessageThatNeverShowsOnTheScreenIsNotDelivered(t *testing.T) {
	defer func(w time.Duration) { arrivalWindow = w }(arrivalWindow)
	arrivalWindow = 700 * time.Millisecond
	token, _ := fakeBoxSeat(t, 200, 0, 60000)
	state := sendWaiting(t, token, "eng-junior", "do the thing", 30)
	if state.State != "failed" || !strings.Contains(state.Reason, "never showed") {
		t.Fatalf("state = %+v, want failed naming the message as unseen", state)
	}
}

func TestEchoCountSeesASubmittedAndAQueuedMessageAboveTheBox(t *testing.T) {
	rule := strings.Repeat("─", 40)
	text := "[from eng-platform Beetle-Ox] do the thing now please"
	empty := []string{"> earlier words", rule, "❯", rule, "  auto mode on"}
	if got := echoCount(empty, text); got != 0 {
		t.Fatalf("an empty box with no echo counted %d", got)
	}
	sent := []string{"❯ [from eng-platform Beetle-Ox] do the thing", "  now please", "", "· Thinking…", rule, "❯", rule}
	if got := echoCount(sent, text); got != 1 {
		t.Fatalf("a wrapped echo counted %d, want 1", got)
	}
	queued := append([]string{"❯ [from eng-platform Beetle-Ox] do the thing now please", "  ctrl+enter to send now"}, empty[1:]...)
	if got := echoCount(queued, text); got != 1 {
		t.Fatalf("a queued echo counted %d, want 1", got)
	}
	folded := []string{"❯ [Pasted text #1 +20 lines]", rule, "❯", rule}
	if got := echoCount(folded, text); got != 1 {
		t.Fatalf("a folded paste above the box counted %d, want 1", got)
	}
	inBox := []string{"> earlier words", rule, "❯ " + text, rule}
	if got := echoCount(inBox, text); got != 0 {
		t.Fatalf("text still in the box counted %d as sent", got)
	}
}

func TestBoxHoldsReadsOnlyClaudesInputBox(t *testing.T) {
	rule := strings.Repeat("─", 40)
	typed := []string{"> earlier", rule, "❯ [from eng-platform Beetle-Ox] do the", "  thing now please", rule, "  auto mode on"}
	text := "[from eng-platform Beetle-Ox] do the thing now please"
	if readable, holds := boxHolds("claude", typed, text); !readable || !holds {
		t.Fatal("text wrapped inside the box is still waiting")
	}
	sent := []string{"> [from eng-platform Beetle-Ox] do the thing now please", "", rule, "❯", rule, "  esc to interrupt"}
	if readable, holds := boxHolds("claude", sent, text); !readable || holds {
		t.Fatal("the same words in the transcript above an empty box are a message sent")
	}
	folded := []string{rule, "❯ [Pasted text #1 +20 lines]", rule}
	if _, holds := boxHolds("claude", folded, text); !holds {
		t.Fatal("a folded paste is still waiting")
	}
	if readable, holds := boxHolds("claude", []string{rule, "❯ " + text}, text); readable || holds {
		t.Fatal("a screen caught with half its box is unknown, not unsent and not sent")
	}
	if readable, holds := boxHolds("codex", typed, text); readable || holds {
		t.Fatal("only claude's box is read")
	}
}

// Claude Code 2.1.293 screens read off a PTY on 2026-10-08. Recapture after a Claude Code
// upgrade, since the echo above the box is what a delivered message is judged by.
func TestEchoCountReadsRecordedClaudeScreens(t *testing.T) {
	read := func(name string) []string {
		raw, err := os.ReadFile("testdata/claude-transcripts/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	}
	first := "[from eng-platform Beetle-Ox] Write the numbers 1 to 400, one per line, with a short word after each. No tools."
	second := "[from eng-platform Beetle-Ox] Second message while busy: say only SECOND."
	if got := echoCount(read("submitted-in-hooks.txt"), first); got != 1 {
		t.Fatalf("a message submitted while hooks run counted %d, want 1", got)
	}
	queued := read("queued-while-busy.txt")
	if got := echoCount(queued, second); got != 1 {
		t.Fatalf("a message queued behind a turn counted %d, want 1", got)
	}
	if _, holds := boxHolds("claude", queued, second); holds {
		t.Fatal("the queue hint in the box was read as the message still waiting")
	}
	if got := echoCount(read("submitted-in-hooks.txt"), second); got != 0 {
		t.Fatalf("a message not yet shown counted %d, want 0", got)
	}
}

// COI-2653: a card opened by the paste is up when Enter is due, and Enter would answer
// it, so Enter waits for it to close.
func TestEnterWaitsForACardThatOpenedAfterThePaste(t *testing.T) {
	token, target := fakeCardBoxSeat(t, 200, 0, 0, 0, 1500)
	state := sendWaiting(t, token, "eng-junior", "do the thing", 30)
	if state.State != "delivered" {
		t.Fatalf("state = %+v, want delivered once the card closed", state)
	}
	target.drain(300 * time.Millisecond)
	out := undated(target.output.String())
	if strings.Contains(out, "ENTER_IN_CARD") {
		t.Fatalf("an Enter reached the open card:\n%q", out)
	}
	if !strings.Contains(out, "SUBMITTED [from eng-platform Beetle-Ox] do the thing") {
		t.Fatalf("the message was never submitted:\n%q", out)
	}
}
