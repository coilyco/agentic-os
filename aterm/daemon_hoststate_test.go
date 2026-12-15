package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestADaemonBesideTheHostsKeepsItsOwnState(t *testing.T) {
	const host, own = "/tmp/host/daemon.sock", "/tmp/own/daemon.sock"
	const ownState = "/tmp/own/state/sessions"
	live, custom := defaultLedgerDir(), "/tmp/elsewhere/sessions"
	for _, test := range []struct {
		name                                       string
		token, socket, stateDir, hostState, wanted string
		refused                                    bool
	}{
		{name: "the host's own service", socket: own, wanted: live},
		{name: "a seat restarting the host daemon", token: "t", socket: host, wanted: live},
		{name: "a seat's second daemon", token: "t", socket: own, wanted: ownState},
		{name: "one that names the live directory", token: "t", socket: own, stateDir: live, wanted: ownState},
		{name: "one that inherits the host's chosen directory", token: "t", socket: own, stateDir: custom, hostState: custom, wanted: ownState},
		{name: "one that chose a directory", token: "t", socket: own, stateDir: custom, wanted: custom},
		{name: "one sharing the host's socket directory", token: "t", socket: "/tmp/host/second.sock", wanted: live, refused: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(sessionTokenEnv, test.token)
			t.Setenv(daemonHostSocketEnv, host)
			if test.token == "" {
				t.Setenv(daemonHostSocketEnv, "")
				t.Setenv(daemonSocketEnv, "")
			}
			t.Setenv(stateDirEnv, test.stateDir)
			t.Setenv(daemonHostStateEnv, test.hostState)
			_, err := isolateBesideHost(test.socket)
			if (err != nil) != test.refused {
				t.Fatalf("refusal = %v, wanted refused %v", err, test.refused)
			}
			if got := ledgerDir(); got != test.wanted {
				t.Fatalf("ledger = %s, wanted %s", got, test.wanted)
			}
		})
	}
}

// Through the daemon verb, run as a seat would run it. The "live" directory here is the
// throwaway home's, so a failure cannot reach a real one.
func TestTheDaemonVerbRunFromASeatLeavesTheLiveLedgerAlone(t *testing.T) {
	root := testHoldDir(t)
	socket := filepath.Join(root, "d.sock")
	home := filepath.Join(root, "home")
	live := filepath.Join(home, ".local", "state", "aterm", "sessions")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	daemon := exec.Command(self, "daemon", "--socket", socket, "--websocket", "", "--tailnet-port", "", "--end-sessions")
	daemon.Env = append(os.Environ(), testHomeEnv+"="+home, stateDirEnv+"=",
		sessionTokenEnv+"=seat-token", daemonHostSocketEnv+"=/tmp/aterm-host/daemon.sock")
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = daemon.Process.Signal(os.Interrupt); _ = daemon.Wait() })
	t.Setenv(daemonSocketEnv, socket)
	for waited := 0; waited < 250; waited++ {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	dialTest(t).spawnSeat("frontend-eng-sprite", "frontend-eng", "Sprite", "claude", `printf 'UP\033[?2004h\n'; cat`)
	own := filepath.Join(root, "state", "sessions")
	written := func(dir string) []string {
		found, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		return found
	}
	for waited := 0; len(written(own)) == 0; waited++ {
		if waited > 250 {
			t.Fatalf("no ledger entry under %s, and the live directory holds %v", own, written(live))
		}
		time.Sleep(20 * time.Millisecond)
	}
	if found := written(live); len(found) != 0 {
		t.Fatalf("the daemon wrote the live ledger: %v", found)
	}
}

func TestASeatIsToldWhichStateItsDaemonUses(t *testing.T) {
	d := &daemon{socket: "/tmp/host/daemon.sock", ledgerDir: "/tmp/host/sessions"}
	env := d.withDaemonSocket([]string{daemonHostStateEnv + "=/tmp/stale"})
	if !slices.Contains(env, daemonHostStateEnv+"=/tmp/host/sessions") || slices.Contains(env, daemonHostStateEnv+"=/tmp/stale") {
		t.Fatalf("seat env = %v", env)
	}
}
