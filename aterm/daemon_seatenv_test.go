package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSeatEnvFillsOnlyWhatTheLauncherLacks(t *testing.T) {
	t.Setenv("SEATENV_HELD", "from-daemon")
	t.Setenv("SEATENV_UNLISTED", "from-daemon")
	d := &daemon{seatEnv: []string{"SEATENV_HELD", "SEATENV_ABSENT", ""}}

	for name, tc := range map[string]struct{ launcher, want []string }{
		"lacked":       {[]string{"A=1"}, []string{"A=1", "SEATENV_HELD=from-daemon"}},
		"sent empty":   {[]string{"SEATENV_HELD=", "A=1"}, []string{"A=1", "SEATENV_HELD=from-daemon"}},
		"launcher won": {[]string{"SEATENV_HELD=mine"}, []string{"SEATENV_HELD=mine"}},
	} {
		if got := d.withSeatEnv(slices.Clone(tc.launcher)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: withSeatEnv(%v) = %v, want %v", name, tc.launcher, got, tc.want)
		}
	}
}

// A seat launched from a shell without the variable gets the daemon's, and a plain
// terminal never takes the seat path at all.
func TestASpawnedSeatGetsTheDaemonsSeatVariable(t *testing.T) {
	t.Setenv("SEATENV_HELD", "from-daemon")
	testDaemonWith(t, daemonOptions{SeatEnv: []string{"SEATENV_HELD"}})
	out := filepath.Join(t.TempDir(), "seen")
	launcher := slices.DeleteFunc(os.Environ(), func(e string) bool { return strings.HasPrefix(e, "SEATENV_HELD=") })
	window := dialTest(t)
	if _, err := window.c.request(frame{
		Type: "spawn", Session: "seat-env", Role: "dead-role", Identity: "Env-Seat", Seat: "claude",
		Argv: []string{"/bin/sh", "-c", `printf '%s.' "$SEATENV_HELD" > "$1"; exec sleep 30`, "sh", out},
		Env:  launcher, Cwd: "/", Rows: 24, Cols: 80,
	}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if seen, _ := os.ReadFile(out); strings.HasSuffix(string(seen), ".") {
			if string(seen) != "from-daemon." {
				t.Fatalf("the seat saw %q", seen)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the seat never wrote what it saw")
		}
	}
}
