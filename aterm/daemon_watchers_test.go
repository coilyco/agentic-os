package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAwaitWatchersReturnsWhenTheLoopsEndAndNotBeforeThen(t *testing.T) {
	var group sync.WaitGroup
	release := make(chan struct{})
	group.Go(func() { <-release })
	returned := make(chan struct{})
	go func() {
		awaitWatchers(&group, time.Minute)
		close(returned)
	}()
	select {
	case <-returned:
		t.Fatal("awaitWatchers returned while a loop still ran")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("awaitWatchers did not return after the loop ended")
	}
}

func TestAwaitWatchersGivesUpAfterTheGraceOnAStuckLoop(t *testing.T) {
	var group sync.WaitGroup
	stuck := make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	group.Go(func() { <-stuck })
	start := time.Now()
	awaitWatchers(&group, 50*time.Millisecond)
	if took := time.Since(start); took < 50*time.Millisecond || took > 5*time.Second {
		t.Fatalf("awaitWatchers took %v, want about the 50ms grace", took)
	}
}

// A loop that outlives runDaemon reads a package setting the next test rewrites, which
// the race detector reports (COI-6300).
func TestRunDaemonReturnsOnlyAfterItsWatchLoopsHaveEnded(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "aterm-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "d.sock")
	t.Setenv(daemonSocketEnv, socket)
	ownState(t, dir)
	fastBoxGrace(t)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		_ = runDaemon(daemonOptions{Socket: socket, Idle: time.Hour, EndSessions: true, Stop: stop}, io.Discard)
	}()
	if err := awaitListening(socket, 10*time.Second); err != nil {
		t.Fatalf("the daemon never listened: %v", err)
	}
	close(stop)
	select {
	case <-stopped:
	case <-time.After(20 * time.Second):
		t.Fatal("the daemon did not stop")
	}
	buf := make([]byte, 4<<20)
	stacks := string(buf[:runtime.Stack(buf, true)])
	for _, loop := range []string{"(*daemon).watchContext", "(*daemon).watchTimers", "(*daemon).watchEvents", "(*daemon).watchWidgets"} {
		if strings.Contains(stacks, loop) {
			t.Fatalf("%s was still running after runDaemon returned:\n%s", loop, stacks)
		}
	}
}
