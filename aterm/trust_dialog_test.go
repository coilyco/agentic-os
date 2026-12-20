package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// COI-2315: Enter on claude's folder-trust dialog confirms "No, exit", so a message waits
// behind it past promptWait. These use the screen recorded off a real claude.
const trustFolderScreen = "testdata/claude-screens/trust-folder.txt"

func TestTheTrustFolderDialogHoldsAMessageAndNothingIsTyped(t *testing.T) {
	raw, err := os.ReadFile(trustFolderScreen)
	if err != nil {
		t.Fatal(err)
	}
	s := dialogSeat("claude")
	s.scr = newScreen(24, 100)
	s.scr.write([]byte(strings.ReplaceAll(string(raw), "\n", "\r\n")))
	s.noteCard()
	if !s.cardUp || !s.startupCard {
		t.Fatalf("the recorded trust dialog should read as a startup card: up %v, startup %v", s.cardUp, s.startupCard)
	}
	send := &pendingSend{text: "ping", done: make(chan struct{})}
	s.pending = []*pendingSend{send}
	// Past promptWait, the moment the old rule typed the message and pressed Enter.
	s.deliverNext(s.started.Add(2 * promptWait))
	got := send.snapshot()
	if got.State != "held" || !strings.Contains(got.Reason, "stopped at a startup dialog") || !strings.Contains(got.Reason, "Nothing was typed") {
		t.Fatalf("a message behind the trust dialog should be held with a reason: %+v", got)
	}
	if len(s.pending) != 1 {
		t.Fatal("the held message must stay queued, not be dropped")
	}
}

// The same dialog on a real PTY, with a program that echoes every byte it is given: the
// message never reaches it while the dialog is up, after promptWait and the report delay.
func TestNothingIsTypedIntoTheTrustDialogOnARealPTY(t *testing.T) {
	savedWait, savedReport := promptWait, startupDialogReport
	promptWait, startupDialogReport = time.Second, time.Second
	t.Cleanup(func() { promptWait, startupDialogReport = savedWait, savedReport })
	screen, err := filepath.Abs(trustFolderScreen)
	if err != nil {
		t.Fatal(err)
	}
	token, _, target := spawnPair(t, `printf 'READY\033[?2004h\n'; cat '`+screen+`'; exec cat`)
	target.until("Yes, I trust this folder")
	if state := sendAs(t, token, "scientist", "ping"); state.State != "held" && state.State != "queued" {
		t.Fatalf("state = %+v, want it waiting behind the dialog", state)
	}
	time.Sleep(5 * time.Second)
	if strings.Contains(target.output.String(), "[from eng-platform") {
		t.Fatalf("the message was typed into the trust dialog:\n%q", target.output.String())
	}
}
