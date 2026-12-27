package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// update-menu.txt holds the rows COI-2361 quotes from a Codex 0.162.1 start with a newer
// release cached. Recapture on a Codex bump.
const codexUpdateMenu = "testdata/codex-screens/update-menu.txt"

func TestCodexUpdateMenuHoldsTheSeatForAPerson(t *testing.T) {
	raw, err := os.ReadFile(codexUpdateMenu)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	if got := detectScreen("codex", lines, true, time.Minute); got != screenChoice {
		t.Fatalf("detectScreen = %q, want %q", got, screenChoice)
	}
	if got := classify("codex", lines, true, time.Minute); got != statePrompt {
		t.Fatalf("classify = %q, want %q, or a message is typed into the menu", got, statePrompt)
	}
	if !showsCard("codex", string(raw)) {
		t.Fatal("a message would be typed into the update menu")
	}
}

func TestCodexUpdateMenuIsHistoryOnceCodexDrawsItsPrompt(t *testing.T) {
	answered := "› Ask Codex\n  ? for shortcuts"
	if got := heldScreen("codex", answered); got != "" {
		t.Fatalf("a drawn prompt still read %q", got)
	}
}
