package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestWithGuardShimsLeadsPATHOnceAndKeepsALaunchersEnvFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "claude-env.sh"), []byte("PATH=x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envFile := "CLAUDE_ENV_FILE=" + filepath.Join(dir, "claude-env.sh")
	d := &daemon{}
	if got := d.withGuardShims([]string{"PATH=/usr/bin", "A=1"}); !slices.Equal(got, []string{"PATH=/usr/bin", "A=1"}) {
		t.Fatalf("a daemon with no guard directory changes nothing: %v", got)
	}
	d.guardShims = dir
	for name, tc := range map[string]struct{ launcher, want []string }{
		"leads PATH and names the env file": {
			[]string{"PATH=/usr/bin:/bin", "A=1"},
			[]string{"PATH=" + dir + ":/usr/bin:/bin", "A=1", envFile}},
		"already leading stays once": {
			[]string{"PATH=" + dir + ":/usr/bin"},
			[]string{"PATH=" + dir + ":/usr/bin", envFile}},
		"a launcher's env file wins": {
			[]string{"PATH=/bin", "CLAUDE_ENV_FILE=/mine"},
			[]string{"PATH=" + dir + ":/bin", "CLAUDE_ENV_FILE=/mine"}},
		"no PATH stays none": {
			[]string{"A=1"},
			[]string{"A=1", envFile}},
	} {
		if got := d.withGuardShims(slices.Clone(tc.launcher)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
	d.guardShims = t.TempDir()
	for _, entry := range d.withGuardShims([]string{"PATH=/bin"}) {
		if strings.HasPrefix(entry, "CLAUDE_ENV_FILE=") {
			t.Fatalf("a directory with no claude-env.sh must not be named as one: %v", entry)
		}
	}
}

// A seat is spawned with the guard directory ahead of the real tools, and a plain
// terminal, which the daemon does not treat as a seat, is not.
func TestOnlyASpawnedSeatGetsTheGuardDirectoryOnPATH(t *testing.T) {
	dir := t.TempDir()
	testDaemonWith(t, daemonOptions{GuardShims: dir})
	window := dialTest(t)
	seen := func(kind, session string) string {
		out := filepath.Join(t.TempDir(), "seen")
		if _, err := window.c.request(frame{
			Type: "spawn", Session: session, Role: "dead-role", Identity: "Guard-Seat", Seat: "claude", Kind: kind,
			Argv: []string{"/bin/sh", "-c", `printf '%s.' "$PATH" > "$1"; exec sleep 30`, "sh", out},
			Env:  []string{"PATH=/usr/bin:/bin"}, Cwd: "/", Rows: 24, Cols: 80,
		}); err != nil {
			t.Fatalf("spawn %s: %v", kind, err)
		}
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			if got, _ := os.ReadFile(out); strings.HasSuffix(string(got), ".") {
				return strings.TrimSuffix(string(got), ".")
			}
			if time.Now().After(deadline) {
				t.Fatalf("the %s never wrote its PATH", kind)
			}
		}
	}
	if got, want := seen("", "guard-seat"), dir+":/usr/bin:/bin"; !strings.HasPrefix(got, dir+":") {
		t.Errorf("a seat's PATH is %q, want it to lead with %q", got, want)
	}
	if got := seen(kindTerminal, "guard-terminal"); strings.Contains(got, dir) {
		t.Errorf("a terminal's PATH is %q, which names the guard directory", got)
	}
}
