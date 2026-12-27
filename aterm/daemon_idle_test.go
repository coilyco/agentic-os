package main

import (
	"testing"
	"time"
)

func TestParseIdleLock(t *testing.T) {
	for value, want := range map[string]time.Duration{"15m": 15 * time.Minute, "off": 0, "0": 0, " 2h ": 2 * time.Hour} {
		if got, err := parseIdleLock(value); err != nil || got != want {
			t.Errorf("%q reads as %v, %v, want %v", value, got, err, want)
		}
	}
	for _, bad := range []string{"-1m", "soon", ""} {
		if _, err := parseIdleLock(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

// watched waits for the idle sweep to have the device, which happens just after the
// frame that unlocked it.
func watched(t *testing.T, d *daemon) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		d.mu.Lock()
		n := len(d.idleClients)
		d.mu.Unlock()
		if n == 1 {
			return
		}
	}
	t.Fatal("the idle sweep never took the unlocked device")
}

// resumeRefused asserts a redial can no longer resume with proof.
func resumeRefused(t *testing.T, d *daemon, proof string) {
	t.Helper()
	redialed, standing := redial(t, d)
	if standing.Allowed {
		t.Fatalf("a redial starts locked: %+v", standing)
	}
	if reply, err := redialed.request(frame{Type: "resume", Resume: proof}); err == nil || reply.Reason != reasonResumeEnded {
		t.Fatalf("a revoked proof must not resume: %+v, %v", reply, err)
	}
}

func TestAnIdleRemoteDeviceIsLockedAndCannotResume(t *testing.T) {
	d, _ := resumeDaemon(t, testResumeWindow)
	d.idleLimit = time.Hour
	device, _, done := unlock(t, d, newSoftKey(t))
	watched(t, d)

	d.sweepIdle(time.Now().Add(30 * time.Minute))
	if _, err := device.request(frame{Type: "ping"}); err != nil {
		t.Fatalf("a device inside the limit stays connected: %v", err)
	}
	d.sweepIdle(time.Now().Add(2 * time.Hour))
	if told := nextFrame(t, device, "locked"); told.Reason != reasonIdle {
		t.Fatalf("an idle device is told why: %+v", told)
	}
	resumeRefused(t, d, done.Resume)
}

func TestAPingDoesNotKeepADeviceUnlocked(t *testing.T) {
	d, _ := resumeDaemon(t, testResumeWindow)
	d.idleLimit = 200 * time.Millisecond
	device, _, _ := unlock(t, d, newSoftKey(t))
	watched(t, d)
	time.Sleep(120 * time.Millisecond)
	if _, err := device.request(frame{Type: "ping"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(120 * time.Millisecond)
	d.sweepIdle(time.Now())
	nextFrame(t, device, "locked")
}

func TestAnActionKeepsADeviceUnlocked(t *testing.T) {
	d, _ := resumeDaemon(t, testResumeWindow)
	d.idleLimit = 200 * time.Millisecond
	device, _, _ := unlock(t, d, newSoftKey(t))
	watched(t, d)
	time.Sleep(120 * time.Millisecond)
	if _, err := device.request(frame{Type: "list"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(120 * time.Millisecond)
	d.sweepIdle(time.Now())
	if _, err := device.request(frame{Type: "ping"}); err != nil {
		t.Fatalf("an action inside the limit keeps the unlock: %v", err)
	}
}

func TestTheLockFrameEndsAnUnlockAtOnce(t *testing.T) {
	d, _ := resumeDaemon(t, testResumeWindow)
	device, _, done := unlock(t, d, newSoftKey(t))
	if err := device.write(frame{Type: "lock", ID: "l1"}); err != nil {
		t.Fatal(err)
	}
	if told := nextFrame(t, device, "locked"); told.Reason != reasonLockButton || told.ID != "l1" {
		t.Fatalf("a lock is answered with why: %+v", told)
	}
	resumeRefused(t, d, done.Resume)
}

func TestALocalConnectionHasNoLock(t *testing.T) {
	d, _ := wsDaemon(t)
	local := pipeClient(t, d, peerStanding{web: true})
	nextFrame(t, local, "welcome")
	if _, err := local.request(frame{Type: "lock"}); err == nil {
		t.Fatal("a local connection has nothing to lock")
	}
	if _, err := local.request(frame{Type: "ping"}); err != nil {
		t.Fatalf("a refused lock leaves the connection: %v", err)
	}
}

func TestALockedDeviceCannotSendLockEither(t *testing.T) {
	d, _ := resumeDaemon(t, testResumeWindow)
	locked, _ := redial(t, d)
	if reply, err := locked.request(frame{Type: "lock"}); err == nil || reply.Reason != reasonPasskeyRequired {
		t.Fatalf("a locked device is refused every frame but unlock: %+v, %v", reply, err)
	}
}
