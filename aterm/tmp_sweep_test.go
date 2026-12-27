package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A run killed by -timeout or a signal skips its deferred RemoveAll (COI-5698),
// so each root names its owning pid for the next run to sweep.
const testRootPrefix = "aterm-tests-"

func testRootOwned(pid int) string { return fmt.Sprintf("%sp%d-", testRootPrefix, pid) }

// legacyRootAge is how long a root from before the pid was in its name must sit
// untouched, far past any run's -timeout, before it counts as abandoned.
const legacyRootAge = 24 * time.Hour

func pidAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// sweepStaleTestRoots removes the roots under parent that no live run owns. A reused
// pid keeps a dead run's root until that process exits, which only delays the sweep.
func sweepStaleTestRoots(parent string, alive func(int) bool, now time.Time) (removed int) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return 0
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || !strings.HasPrefix(name, testRootPrefix) {
			continue
		}
		path := filepath.Join(parent, name)
		if rest, owned := strings.CutPrefix(name, testRootPrefix+"p"); owned {
			pidText, _, _ := strings.Cut(rest, "-")
			if pid, err := strconv.Atoi(pidText); err == nil && alive(pid) {
				continue
			}
		} else if info, err := entry.Info(); err != nil || now.Sub(info.ModTime()) < legacyRootAge {
			continue
		}
		if os.RemoveAll(path) == nil {
			removed++
		}
	}
	return removed
}

func TestSweepKeepsALiveRunsRootAndRemovesTheRest(t *testing.T) {
	parent := t.TempDir()
	deadPid := func() int {
		cmd := exec.Command("true")
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		return cmd.Process.Pid
	}()
	mk := func(name string, age time.Duration) string {
		dir := filepath.Join(parent, name)
		if err := os.MkdirAll(filepath.Join(dir, "state"), 0o755); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(-age)
		if err := os.Chtimes(dir, when, when); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	live := mk(testRootOwned(os.Getpid())+"a", 0)
	dead := mk(testRootOwned(deadPid)+"b", 0)
	oldLegacy := mk(testRootPrefix+"123456", 2*legacyRootAge)
	freshLegacy := mk(testRootPrefix+"654321", time.Minute)
	other := mk("unrelated-dir", 2*legacyRootAge)

	if got := sweepStaleTestRoots(parent, pidAlive, time.Now()); got != 2 {
		t.Errorf("removed %d roots, want 2", got)
	}
	for dir, wantKept := range map[string]bool{live: true, dead: false, oldLegacy: false, freshLegacy: true, other: true} {
		if _, err := os.Stat(dir); (err == nil) != wantKept {
			t.Errorf("%s kept = %v, want %v", filepath.Base(dir), err == nil, wantKept)
		}
	}
}

// hangEnv makes the test below block, so a parent can kill the run that holds it.
const hangEnv = "ATERM_TEST_HANG_FOR_SWEEP"

func TestHangUntilKilledForSweepTest(t *testing.T) {
	if os.Getenv(hangEnv) == "" {
		t.Skip("runs only as the child of TestARunKilledMidwayLeavesNothingAfterTheNextSweep")
	}
	select {}
}

func TestARunKilledMidwayLeavesNothingAfterTheNextSweep(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(exe, "-test.run=^TestHangUntilKilledForSweepTest$", "-test.timeout=2m")
	child.Env = append(os.Environ(), hangEnv+"=1")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	pid := child.Process.Pid
	t.Cleanup(func() { _ = child.Process.Kill(); _, _ = child.Process.Wait() })

	pattern := filepath.Join("/tmp", testRootOwned(pid)+"*")
	var roots []string
	for deadline := time.Now().Add(30 * time.Second); len(roots) == 0 && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		roots, _ = filepath.Glob(pattern)
	}
	if len(roots) == 0 {
		t.Fatalf("the child run never made a root matching %s", pattern)
	}
	t.Cleanup(func() { _ = os.RemoveAll(roots[0]) })

	if err := child.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	_, _ = child.Process.Wait()
	if _, err := os.Stat(roots[0]); err != nil {
		t.Fatalf("a killed run should leave its root behind for the sweep: %v", err)
	}

	sweepStaleTestRoots("/tmp", pidAlive, time.Now())
	if left, _ := filepath.Glob(pattern); len(left) != 0 {
		t.Fatalf("after the next sweep, %v is still there", left)
	}
}
