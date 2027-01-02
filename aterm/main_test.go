package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// testRepaintGapEnv widens repaintGap in a daemon a test starts.
const testRepaintGapEnv = "ATERM_TEST_REPAINT_GAP"

// A holder or daemon the tests start is this test binary run again with the
// verb, since os.Executable is what the daemon launches.
func TestMain(m *testing.M) {
	// A real prompt would land on Kai's screen, from a test or a daemon it starts. Tests of
	// the gate set their own.
	touchIDGate = func(string) error { return nil }
	touchIDProbe = func() error { return nil }
	// A host that scopes its seats would start a test's holders in its real user manager.
	_ = os.Unsetenv(seatSliceEnv)
	_ = os.Unsetenv(seatCPUWeightEnv)
	if home := os.Getenv(testHomeEnv); home != "" {
		useTestHome(home)
	}
	if gap, err := time.ParseDuration(os.Getenv(testRepaintGapEnv)); err == nil {
		repaintGap = gap
	}
	if hold, err := time.ParseDuration(os.Getenv(testCloseHoldEnv)); err == nil {
		closeTypingHold = hold
	}
	// Anything but a test flag is a re-run a test started.
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		endWithOwner()
	}
	if len(os.Args) > 1 && (os.Args[1] == holdCommand || os.Args[1] == "daemon") {
		main()
		os.Exit(0)
	}
	if len(os.Args) > 3 && os.Args[1] == fakeBoxCommand {
		runFakeBox()
		os.Exit(0)
	}
	if len(os.Args) > 3 && os.Args[1] == fakeOpencodeCommand {
		runFakeOpencode()
		os.Exit(0)
	}
	if len(os.Args) > 2 && os.Args[1] == fakeStashBoxCommand {
		runFakeStashBox(os.Args[2] == "phantom")
		os.Exit(0)
	}
	if len(os.Args) > 1 && os.Args[1] == fakeDraftsAskCommand {
		runFakeDraftsAsk()
		os.Exit(0)
	}
	if len(os.Args) > 1 && os.Args[1] == fakeMCPCommand {
		runFakeMCP()
		os.Exit(0)
	}
	os.Exit(runIsolated(m))
}

// sharedStateDir is where a test that names no state directory of its own keeps state.
var sharedStateDir string

// realLedgerViolations are the writes the guard refused, which fail the whole run.
var (
	realLedgerMu         sync.Mutex
	realLedgerViolations []string
)

// realLedgerGuard refuses any ledger directory at or under real and records it.
func realLedgerGuard(real string, record func(string)) func(string) error {
	return func(dir string) error {
		if relative, err := filepath.Rel(filepath.Clean(real), filepath.Clean(dir)); err == nil && !strings.HasPrefix(relative, "..") {
			record(dir)
			return fmt.Errorf("a test touched the real ledger directory %s, so the write was refused", dir)
		}
		return nil
	}
}

// hostLedgerDir is the ledger as it stood before the tests got a throwaway home.
var hostLedgerDir string

// runIsolated gives every test a throwaway home, state dir and unlistened socket, so
// none can reach the real ledger or a live daemon, and fails the run if one tries.
func runIsolated(m *testing.M) int {
	hostLedgerDir = defaultLedgerDir()
	sweepStaleTestRoots("/tmp", pidAlive, time.Now())
	root, err := os.MkdirTemp("/tmp", testRootOwned(os.Getpid())+"*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "aterm tests: no temp directory:", err)
		return 1
	}
	defer os.RemoveAll(root)
	sharedStateDir = filepath.Join(root, "state")
	_ = os.Setenv(stateDirEnv, sharedStateDir)
	_ = os.Setenv(daemonSocketEnv, filepath.Join(root, "no-daemon.sock"))
	_ = os.Setenv(keepAwakeEnv, "off")
	_ = os.Setenv(testOwnerEnv, strconv.Itoa(os.Getpid()))
	// bubbletea's init waits 5s for a terminal to name its colours, and a fake seat is
	// this binary on a pty that never answers. A dumb terminal is not asked.
	_ = os.Setenv("TERM", "dumb")
	// The host's own headless preference must not change what a launch test sees.
	_ = os.Unsetenv(headlessEnv)
	headlessConfig = func() (string, bool) { return "", false }
	ledgerGuard = realLedgerGuard(hostLedgerDir, func(dir string) {
		realLedgerMu.Lock()
		defer realLedgerMu.Unlock()
		realLedgerViolations = append(realLedgerViolations, dir)
	})
	code := runAwayFromHome(m, root)
	endChildren(os.Getpid())
	realLedgerMu.Lock()
	defer realLedgerMu.Unlock()
	if len(realLedgerViolations) > 0 {
		fmt.Fprintf(os.Stderr, "FAIL: tests touched the real ledger %s (%d refused writes)\n", hostLedgerDir, len(realLedgerViolations))
		return 1
	}
	return code
}
