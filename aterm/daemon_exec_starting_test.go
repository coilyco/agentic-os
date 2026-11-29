package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func uptimeOf(t *testing.T, up time.Duration) {
	t.Helper()
	saved := hostUptime
	hostUptime = func() (time.Duration, bool) { return up, true }
	t.Cleanup(func() { hostUptime = saved })
}

func TestADaemonThatDoesNotAnswerIsStartingAfterABootAndDownLater(t *testing.T) {
	socket := shortSocket(t)
	t.Setenv(daemonSocketEnv, socket)
	uptimeOf(t, 70*time.Second)
	if _, err := dialDaemon(false); err == nil || !strings.Contains(err.Error(), "booted 1m10s ago") || !strings.Contains(err.Error(), "still starting") {
		t.Fatalf("a fresh boot should read as starting: %v", err)
	}
	uptimeOf(t, 3*time.Hour)
	if _, err := dialDaemon(false); err == nil || !strings.Contains(err.Error(), "down, not starting") || !strings.Contains(err.Error(), socket) {
		t.Fatalf("a long uptime should read as down: %v", err)
	}
}

// hopScript is a stand-in for kubectl that prints text to stderr and exits with code.
func hopScript(t *testing.T, stderr string, code int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kubectl")
	body := "#!/bin/sh\nprintf '%s\\n' '" + stderr + "' >&2\nexit " + strconv.Itoa(code) + "\n"
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAHopThatFailsBeforeTreehouseRunsSaysStartingOrDown(t *testing.T) {
	saved := exitProcess
	exited := -1
	exitProcess = func(code int) { exited = code }
	t.Cleanup(func() { exitProcess = saved })

	uptimeOf(t, 90*time.Second)
	script := hopScript(t, `error: unable to upgrade connection: container not found ("daemon")`, 1)
	err := runHop(script, []string{script, "env", "ATERM_EXEC_HOP=1", "aterm", "passkey", "enroll"})
	if err == nil || !strings.Contains(err.Error(), "before treehouse ran") || !strings.Contains(err.Error(), "still starting") || exitCodeFor(err) != exitMissing {
		t.Fatalf("kubectl failing right after a boot should read as starting: %v", err)
	}
	if exited != -1 {
		t.Fatal("a failed hop should explain itself, not pass the code through")
	}

	uptimeOf(t, 5*time.Hour)
	if err := runHop(script, []string{script}); err == nil || !strings.Contains(err.Error(), "down, not starting") {
		t.Fatalf("kubectl failing on a long-up host should read as down: %v", err)
	}

	spoke := hopScript(t, "treehouse: this is a personal host, so this needs Touch ID here, which did not pass", 6)
	if err := runHop(spoke, []string{spoke}); err != nil || exited != 6 {
		t.Fatalf("when treehouse ran on the far side, its code passes through: %v, exit %d", err, exited)
	}
}
