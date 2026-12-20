package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const updatePromptLine = "aos: apply the update and close this launch? [y/N] "

func TestLauncherUpdatePromptNamesTheScreenForEverySeat(t *testing.T) {
	lines := []string{"aos: a newer toolchain is available", updatePromptLine, "", ""}
	for _, seat := range []string{"claude", "codex", "goose", "opencode"} {
		if got := detectScreen(seat, lines, false, time.Minute); got != screenUpdate {
			t.Errorf("%s: an unready seat at the update prompt read %q, want %q", seat, got, screenUpdate)
		}
		if got := classify(seat, lines, false, time.Minute); got != stateStarting {
			t.Errorf("%s: the coarse state read %q, want %q", seat, got, stateStarting)
		}
		if !showsCard(seat, strings.Join(lines, "\n")) {
			t.Errorf("%s: a message would be typed into the update prompt", seat)
		}
	}
}

func TestLauncherUpdatePromptIsHistoryOnceAnythingFollowsIt(t *testing.T) {
	answered := []string{updatePromptLine + "n", "aos: update skipped", "", "╭─── Claude Code ───╮"}
	for _, seat := range []string{"claude", "codex"} {
		if got := heldScreen(seat, strings.Join(answered, "\n")); got != "" {
			t.Errorf("%s: an answered prompt still read %q", seat, got)
		}
	}
	box := "aos: apply the update and close this launch? [y/N] \n\n──────────\n❯ \n"
	if got := heldScreen("claude", box); got != "" {
		t.Errorf("a live input box under the prompt read %q", got)
	}
}

func TestLauncherUpdatePromptIsTheHeldRowsAndANoticeKind(t *testing.T) {
	lines := []string{"one", "two", "three", "four", "five", updatePromptLine, "", "after"}
	lines = lines[:6]
	rows := promptLines("claude", lines)
	if len(rows) == 0 || !slices.Contains(rows, updatePromptLine) {
		t.Errorf("promptLines = %q, want the rows around the prompt", rows)
	}
	if !slices.Contains(heldKinds, screenUpdate) {
		t.Error("a director would not hear a seat parked at the update prompt")
	}
}

func TestHarnessCardsStillReadBesideTheLauncherSignature(t *testing.T) {
	if got := heldScreen("claude", "Bash(ls)\nDo you want to proceed?\n❯ 1. Yes"); got != screenPermission {
		t.Errorf("a permission card read %q", got)
	}
}
