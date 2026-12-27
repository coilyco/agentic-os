package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Each harness is handed the other's evidence too, so a no-op is shown, not assumed.
func TestEachHarnessReadsAndAnswersOnlyItsOwnUsageLimit(t *testing.T) {
	menu, err := os.ReadFile(filepath.Join(claudeScreens, "usage-limit.txt"))
	if err != nil {
		t.Fatal(err)
	}
	rollout, err := os.ReadFile(filepath.Join("testdata", "codex-rollouts", "usage-limit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	screen := strings.Split(string(menu), "\n")
	var records [][]byte
	for _, line := range strings.Split(strings.TrimSpace(string(rollout)), "\n") {
		records = append(records, []byte(line))
	}
	since := time.Date(2026, 12, 18, 21, 0, 0, 0, time.UTC)

	for seat, want := range map[string]struct {
		screen, rollout bool
		keys            string
	}{
		"claude":   {screen: true, keys: "\x1b"},
		"codex":    {rollout: true},
		"goose":    {},
		"opencode": {},
		"":         {},
	} {
		limits := usageLimitsFor(seat)
		if got := limits.fromScreen(screen, since) != nil; got != want.screen {
			t.Errorf("%q read a limit off the screen: %t, want %t", seat, got, want.screen)
		}
		if got := limits.fromRollout(records) != nil; got != want.rollout {
			t.Errorf("%q read a limit off the rollout: %t, want %t", seat, got, want.rollout)
		}
		if keys, _ := limits.dismissal(); string(keys) != want.keys {
			t.Errorf("%q dismisses with %q, want %q", seat, keys, want.keys)
		}
	}
	if _, listed := harnessUsageLimits["goose"]; !listed {
		t.Error("goose must be listed, so its no-op stays a decision")
	}
}
