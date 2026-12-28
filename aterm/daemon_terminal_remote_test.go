package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// remoteShellDaemon is a daemon whose passkey store runs on a clock the test moves, with
// a log it can read, and a login shell of /bin/sh.
func remoteShellDaemon(t *testing.T) (*daemon, *resumeClock, func() []string) {
	t.Helper()
	t.Setenv("SHELL", "/bin/sh")
	d, _ := wsDaemon(t)
	var mu sync.Mutex
	var lines []string
	d.logf = func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(format, args...))
	}
	var err error
	if d.local().passkeys, err = newPasskeyStore(filepath.Join(t.TempDir(), "passkeys.json"), passkeyRPID, []string{passkeyOrigin}); err != nil {
		t.Fatal(err)
	}
	clock := &resumeClock{at: time.Date(2026, 12, 28, 16, 0, 0, 0, time.UTC)}
	d.local().passkeys.now = clock.now
	wsSession(t, d, false)
	t.Cleanup(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		for _, s := range d.terminals {
			s.end()
		}
	})
	return d, clock, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), lines...)
	}
}

// assertPasskey runs a whole assertion on a new remote connection and returns it, or the
// refusal of the finish.
func assertPasskey(t *testing.T, d *daemon, key *softKey) (*conn, error) {
	t.Helper()
	device := pipeClient(t, d, remotePhone)
	nextFrame(t, device, "welcome")
	begin, err := device.request(frame{Type: "passkey_assert_begin"})
	if err != nil || begin.Type != "passkey_assert_options" {
		t.Fatalf("assert begin: %+v, %v", begin, err)
	}
	if _, err := device.request(frame{Type: "passkey_assert_finish", Credential: key.assert(begin.Options)}); err != nil {
		return device, err
	}
	nextFrame(t, device, "typing")
	return device, nil
}

func spawnRemote(device *conn, seat string) (frame, error) {
	return device.request(frame{Type: "spawn", Kind: kindTerminal, Label: seat, Rows: 24, Cols: 80})
}

func TestARemoteDeviceOpensAShellOnlyWithinFiveMinutesOfAUserVerifiedAssertion(t *testing.T) {
	d, clock, logs := remoteShellDaemon(t)
	key := newSoftKey(t)

	// Refused before any proof, and with an enrollment alone, which is no assertion.
	locked := pipeClient(t, d, remotePhone)
	nextFrame(t, locked, "welcome")
	if reply, err := spawnRemote(locked, "seat"); err == nil || reply.Reason != reasonPasskeyRequired {
		t.Fatalf("a locked device is refused as %s: %+v, %v", reasonPasskeyRequired, reply, err)
	}
	enrolled, _, _ := unlock(t, d, key)
	if reply, err := spawnRemote(enrolled, "seat"); err == nil || reply.Reason != reasonRemoteTerminal {
		t.Fatalf("an enrollment alone keeps %s: %+v, %v", reasonRemoteTerminal, reply, err)
	}

	phone, err := assertPasskey(t, d, key)
	if err != nil {
		t.Fatalf("a verified assertion should unlock: %v", err)
	}
	clock.advance(4*time.Minute + 59*time.Second)
	first, err := spawnRemote(phone, "eng-platform-bright-beetle")
	if err != nil || first.Type != "spawned" || first.Kind != kindTerminal {
		t.Fatalf("inside the window a shell opens: %+v, %v", first, err)
	}
	audit := ""
	for _, line := range logs() {
		if strings.HasPrefix(line, "remote terminal opened:") {
			audit = line
		}
	}
	for _, want := range []string{`beside="eng-platform-bright-beetle"`, "shell=" + first.Session, "assertion_age=4m59s", "device="} {
		if !strings.Contains(audit, want) {
			t.Fatalf("the audit line lacks %q: %q", want, audit)
		}
	}

	_, stamp, _ := strings.Cut(audit, "at=")
	stamp, _, _ = strings.Cut(stamp, " ")
	if _, err := time.Parse(time.RFC3339, stamp); err != nil {
		t.Fatalf("the audit line carries a time: %q", audit)
	}

	clock.advance(2 * time.Second)
	if reply, err := spawnRemote(phone, "seat"); err == nil || reply.Reason != reasonRemoteTerminal {
		t.Fatalf("past the window the refusal is %s: %+v, %v", reasonRemoteTerminal, reply, err)
	}
	// The shell that opened stays, and a new assertion opens the window again.
	d.mu.Lock()
	_, kept := d.terminals[first.Session]
	d.mu.Unlock()
	if !kept {
		t.Fatal("the window ending must not kill a shell already open")
	}
	again, err := assertPasskey(t, d, key)
	if err != nil {
		t.Fatal(err)
	}
	if reply, err := spawnRemote(again, "seat"); err != nil || reply.Type != "spawned" {
		t.Fatalf("a new assertion opens a new window: %+v, %v", reply, err)
	}
}

func TestARemoteDeviceWithoutUserVerificationGetsNoShell(t *testing.T) {
	d, _, logs := remoteShellDaemon(t)
	key := newSoftKey(t)
	unlock(t, d, key)
	key.verified = false
	device, err := assertPasskey(t, d, key)
	if err == nil {
		t.Fatal("an assertion without the user-verified flag must be refused")
	}
	if reply, err := spawnRemote(device, "seat"); err == nil || reply.Reason != reasonPasskeyRequired {
		t.Fatalf("a refused assertion leaves the device locked: %+v, %v", reply, err)
	}
	for _, line := range logs() {
		if strings.HasPrefix(line, "remote terminal opened:") {
			t.Fatalf("no shell opened, so no audit line: %q", line)
		}
	}
	// The flag is the one difference, since the same key and flow open a shell with it.
	key.verified = true
	verified, err := assertPasskey(t, d, key)
	if err != nil {
		t.Fatalf("the same key with the flag set should assert: %v", err)
	}
	if reply, err := spawnRemote(verified, "seat"); err != nil || reply.Type != "spawned" {
		t.Fatalf("a verified assertion opens the shell: %+v, %v", reply, err)
	}
}
