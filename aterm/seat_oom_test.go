package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestASeatOOMScoreIsOptInAndLinuxOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oom_score_adj")
	for _, c := range []struct{ goos, raw string }{{"linux", ""}, {"linux", "  "}, {"darwin", "1000"}} {
		if err := raiseSeatOOMScore(c.goos, c.raw, path); err != nil {
			t.Errorf("%s %q: %v", c.goos, c.raw, err)
		}
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("%s %q wrote a score, want none", c.goos, c.raw)
		}
	}
}

func TestAnOutOfRangeSeatOOMScoreIsRefusedBeforeAnyWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oom_score_adj")
	for _, raw := range []string{"high", "1001", "-1001", "10.5", "1000 now"} {
		if err := raiseSeatOOMScore("linux", raw, path); err == nil || !strings.Contains(err.Error(), seatOOMScoreEnv) {
			t.Errorf("%q: want an error naming %s, got %v", raw, seatOOMScoreEnv, err)
		}
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("%q wrote a score, want none", raw)
		}
	}
}

func TestASeatOOMScoreIsWrittenAsAWholeNumber(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oom_score_adj")
	if err := raiseSeatOOMScore("linux", " 1000 ", path); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "1000" {
		t.Fatalf("wrote %q, want 1000", raw)
	}
}

// The score lands in the real process table: the forked seat carries it and the test
// process keeps its own.
func TestAHolderStartsItsSeatAtTheNamedOOMScore(t *testing.T) {
	own := readOOMScore(t, os.Getpid())
	if own == "1000" {
		t.Skip("this process already runs at 1000, so the raise cannot be seen")
	}
	t.Setenv(seatOOMScoreEnv, "1000")
	dir := t.TempDir()
	pid, err := startHolder(holdSocketPath(dir, "oom~t1"), frame{
		Type: "spawn", Session: "oom~t1", Argv: []string{"/bin/sh", "-c", "while :; do sleep 1; done"},
		Env: os.Environ(), Cwd: dir, Rows: 24, Cols: 80,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	if got := readOOMScore(t, pid); got != "1000" {
		t.Fatalf("seat %d runs at %s, want 1000", pid, got)
	}
	if after := readOOMScore(t, os.Getpid()); after != own {
		t.Fatalf("the daemon side moved from %s to %s", own, after)
	}
}

func readOOMScore(t *testing.T, pid int) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "oom_score_adj"))
	if err != nil {
		t.Skipf("no /proc oom_score_adj: %v", err)
	}
	return strings.TrimSpace(string(raw))
}
