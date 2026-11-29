package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// shortSocket is a path under /tmp, since a test temp dir can outrun a unix socket name.
func shortSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "aterm-exec-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "daemon.sock")
}

func captureExec(t *testing.T, args ...string) *[]string {
	t.Helper()
	var got []string
	saved, savedHop, savedArgs := execProcess, hopRunner, os.Args
	execProcess = func(_ string, argv []string, _ []string) error {
		got = argv
		return errors.New("captured")
	}
	// A passkey verb runs the hop as a child, captured the same way.
	hopRunner = func(_ string, argv []string) error {
		got = argv
		return errors.New("captured")
	}
	os.Args = args
	t.Cleanup(func() { execProcess, hopRunner, os.Args = saved, savedHop, savedArgs })
	return &got
}

func TestADialWithNoSocketNamesThePathAndTheSeams(t *testing.T) {
	socket := shortSocket(t)
	t.Setenv(daemonSocketEnv, socket)
	_, err := dialDaemon(false)
	if err == nil {
		t.Fatal("dialed a socket that does not exist")
	}
	for _, want := range []string{socket, "does not exist", daemonSocketEnv, daemonExecEnv} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
}

func TestADaemonExecPrefixReRunsTheCommandThroughIt(t *testing.T) {
	t.Setenv(daemonSocketEnv, "")
	t.Setenv(daemonExecEnv, "env  ATERM_DAEMON_SOCKET=/data/run/daemon.sock")
	got := captureExec(t, "/usr/local/bin/aterm", "passkey", "enroll", "--no-publish")
	_, err := dialDaemon(false)
	if err == nil || !strings.Contains(err.Error(), "captured") {
		t.Fatalf("dial did not exec through the prefix: %v", err)
	}
	// The far side runs the alias every image carries, marked so it stays quiet (COI-3950).
	want := []string{"env", "ATERM_DAEMON_SOCKET=/data/run/daemon.sock", "env", "ATERM_EXEC_HOP=1", "aterm", "passkey", "enroll", "--no-publish"}
	if !slices.Equal(*got, want) {
		t.Errorf("argv %q, want %q", *got, want)
	}
}

func TestAnExplicitSocketOrASessionNeverExecsThroughThePrefix(t *testing.T) {
	t.Setenv(daemonExecEnv, "env")
	socket := shortSocket(t)
	t.Setenv(daemonSocketEnv, socket)
	got := captureExec(t, "aterm", "status")
	if _, err := dialDaemon(false); err == nil || !strings.Contains(err.Error(), socket) {
		t.Errorf("an explicit socket did not win: %v", err)
	}
	t.Setenv(daemonSocketEnv, "")
	os.Args = []string{"aterm", sessionCommand}
	if prefix := daemonExecPrefix(); prefix != nil {
		t.Errorf("a session process would move through %q", prefix)
	}
	if *got != nil {
		t.Errorf("exec ran: %q", *got)
	}
}

func TestAPrefixNotOnPathSaysSo(t *testing.T) {
	t.Setenv(daemonSocketEnv, "")
	t.Setenv(daemonExecEnv, "no-such-aterm-reach-command -n aterm")
	captureExec(t, "aterm", "status")
	_, err := dialDaemon(false)
	if err == nil || !strings.Contains(err.Error(), "not on PATH") {
		t.Errorf("error %v, want it to say the prefix is not on PATH", err)
	}
}

func TestTheTTYPlaceholderBecomesDashTOnlyForATerminal(t *testing.T) {
	t.Setenv(daemonSocketEnv, "")
	t.Setenv(daemonExecEnv, "kubectl exec -i {tty} deploy/aterm --")
	saved := stdinTerminal
	t.Cleanup(func() { stdinTerminal = saved })
	for _, terminal := range []bool{true, false} {
		stdinTerminal = func() bool { return terminal }
		want := []string{"kubectl", "exec", "-i", "deploy/aterm", "--"}
		if terminal {
			want = []string{"kubectl", "exec", "-i", "-t", "deploy/aterm", "--"}
		}
		if got := daemonExecPrefix(); !slices.Equal(got, want) {
			t.Errorf("terminal %v: prefix %q, want %q", terminal, got, want)
		}
	}
}
