package main

import (
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A holder outlives its daemon by design, so tests end their own (COI-5121):
// testHoldDir per test, runIsolated at the end, endWithOwner when the run dies.

// testOwnerEnv names the test run that a re-run of the test binary belongs to.
const testOwnerEnv = "ATERM_TEST_OWNER"

func pgrep(args ...string) []int {
	out, _ := exec.Command("pgrep", args...).Output()
	var pids []int
	for _, field := range strings.Fields(string(out)) {
		if pid, err := strconv.Atoi(field); err == nil && pid > 1 {
			pids = append(pids, pid)
		}
	}
	return pids
}

// endTree kills what pid started, then pid, each with the process group it
// leads, since a holder's child leads a session of its own.
func endTree(pid int) {
	endChildren(pid)
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(pid, syscall.SIGKILL)
}

func endChildren(pid int) {
	for _, child := range pgrep("-P", strconv.Itoa(pid)) {
		endTree(child)
	}
}

func holdersUnder(dir string) []int {
	return pgrep("-f", "hold --socket "+regexp.QuoteMeta(dir+string(os.PathSeparator)))
}

// endWithOwner kills this process and what it started once its test run is gone,
// which is how a -timeout panic or a kill, both of which skip cleanups, is covered.
func endWithOwner() {
	owner, err := strconv.Atoi(os.Getenv(testOwnerEnv))
	if err != nil || owner <= 1 {
		return
	}
	go func() {
		for syscall.Kill(owner, 0) == nil {
			time.Sleep(100 * time.Millisecond)
		}
		endTree(os.Getpid())
	}()
}

// openSession starts a holder on a shell that never exits, as a test that does
// not close its session leaves behind, and returns both pids.
func openSession(t *testing.T, dir string) (holder, shell int) {
	t.Helper()
	const name = "left-open"
	shell, err := startHolder(holdSocketPath(dir, name), frame{
		Type: "spawn", Session: name, Argv: []string{"/bin/sh", "-c", "while :; do sleep 1; done"},
		Env: os.Environ(), Cwd: dir, Rows: 24, Cols: 80,
	})
	if err != nil {
		t.Fatalf("start a holder: %v", err)
	}
	found := holdersUnder(dir)
	if len(found) != 1 {
		t.Fatalf("holders under %s = %v", dir, found)
	}
	return found[0], shell
}

func waitGone(t *testing.T, pids ...int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for _, pid := range pids {
		for syscall.Kill(pid, 0) == nil {
			if time.Now().After(deadline) {
				t.Fatalf("process %d outlived its test", pid)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}

func TestASessionATestLeavesOpenEndsWithTheTest(t *testing.T) {
	var holder, shell int
	t.Run("leaves a session open", func(t *testing.T) {
		holder, shell = openSession(t, testHoldDir(t))
	})
	waitGone(t, holder, shell)
}

func TestAHolderEndsWhenTheTestRunThatOwnsItDies(t *testing.T) {
	owner := exec.Command("sleep", "60")
	if err := owner.Start(); err != nil {
		t.Fatalf("start the stand-in owner: %v", err)
	}
	t.Cleanup(func() { _ = owner.Process.Kill(); _ = owner.Wait() })
	t.Setenv(testOwnerEnv, strconv.Itoa(owner.Process.Pid))
	holder, shell := openSession(t, testHoldDir(t))
	if syscall.Kill(holder, 0) != nil || syscall.Kill(shell, 0) != nil {
		t.Fatal("the holder ended while its owner lived")
	}
	_ = owner.Process.Kill()
	_ = owner.Wait()
	waitGone(t, holder, shell)
}
