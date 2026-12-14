package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// COI-4426: quoting a dialog is not being at one. Screens are built from recordings, so
// this file spells no dialog's words and a seat printing it is not read as held.

// idleBox is the live input box of an idle claude, cut from a recorded screen.
func idleBox(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(claudeScreens, "idle-named-rule.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	for index, line := range lines {
		if strings.HasPrefix(line, "❯ ") && index > 0 {
			// Emptied, as the recording's text would hold a message as a draft.
			lines[index] = "❯\u00a0"
			return lines[index-1:]
		}
	}
	t.Fatal("the idle recording has no input box")
	return nil
}

// quoted is a screen as another seat's tool output shows it, indented under a result.
func quoted(screen string) []string {
	lines := []string{"⏺ Bash(treehouse status other-seat)"}
	for _, line := range strings.Split(strings.TrimRight(screen, "\n"), "\n") {
		lines = append(lines, "  ⎿  "+line)
	}
	return lines
}

func heldRecordings(t *testing.T) map[string]string {
	t.Helper()
	held := map[string]string{}
	for name, screen := range recordedScreens(t) {
		if kind := recordedKind(name); kind != stateIdle && kind != stateBusy {
			held[name] = screen
		}
	}
	return held
}

func assertNotHeld(t *testing.T, lines []string) {
	t.Helper()
	if got := detectScreen("claude", lines, true, time.Minute); got != stateIdle {
		t.Errorf("detectScreen = %q, want idle for:\n%s", got, strings.Join(lines, "\n"))
	}
	if showsCard("claude", strings.Join(lines, "\n")) {
		t.Error("showsCard = true, so a message would be held for no dialog")
	}
	if got := promptLines("claude", lines); got != nil {
		t.Errorf("promptLines = %q, want none", got)
	}
}

func TestAQuotedDialogAboveTheInputBoxIsNotADialog(t *testing.T) {
	box := idleBox(t)
	for name, screen := range heldRecordings(t) {
		t.Run(name, func(t *testing.T) { assertNotHeld(t, append(quoted(screen), box...)) })
	}
}

func TestAReplyQuotingADialogFooterInProseIsNotADialog(t *testing.T) {
	box := idleBox(t)
	for name, screen := range heldRecordings(t) {
		rows := strings.Split(strings.TrimRight(screen, "\n"), "\n")
		footer := strings.TrimSpace(rows[len(rows)-1])
		t.Run(name, func(t *testing.T) {
			reply := []string{"⏺ The card on that seat ends with " + footer + " and nothing else.", ""}
			assertNotHeld(t, append(reply, box...))
		})
	}
}

func TestADraftQuotingADialogFooterIsNotADialog(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(claudeScreens, "q1.txt"))
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	box := idleBox(t)
	draft := append([]string{box[0], "❯ why does it say " + rows[len(rows)-1], "  and " + rows[len(rows)-1]}, box[2:]...)
	assertNotHeld(t, draft)
}

// A resize can leave an old input box on screen above a dialog the harness then
// draws. The dialog has to win, since a message typed into it would answer it.
func TestADialogUnderALeftoverInputBoxStillReads(t *testing.T) {
	box := idleBox(t)
	for name, screen := range heldRecordings(t) {
		t.Run(name, func(t *testing.T) {
			lines := append(append([]string{}, box...), strings.Split(strings.TrimRight(screen, "\n"), "\n")...)
			if got, want := detectScreen("claude", lines, true, time.Minute), recordedKind(name); got != want {
				t.Fatalf("detectScreen = %q, want %q for:\n%s", got, want, strings.Join(lines, "\n"))
			}
		})
	}
}

// The daemon end of it: a message to a seat whose screen quotes a dialog is typed.
func TestAMessageReachesASeatThatOnlyQuotesADialog(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(claudeScreens, "q1.txt"))
	if err != nil {
		t.Fatal(err)
	}
	screen := filepath.Join(t.TempDir(), "quoting.txt")
	if err := os.WriteFile(screen, []byte(strings.Join(quoted(string(raw)), "\r\n")+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(screen+".box", []byte(strings.Join(idleBox(t), "\r\n")+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	token, _, target := spawnPair(t, `printf 'READY\033[?2004h\n\033[2J\033[H'; cat `+screen+`; sleep 0.3; cat `+screen+`.box; exec cat`)
	target.until("bypass permissions on")
	// A repaint read in two parts holds the send for cardGrace, so only the typing counts.
	sendAs(t, token, "scientist", "ping")
	target.until("[from eng-platform Beetle-Ox] ping")
}
