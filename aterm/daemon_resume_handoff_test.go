package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func handoffStore(t *testing.T, path string) *resumeStore {
	t.Helper()
	r := newResumeStore()
	r.untilClose = true
	r.handoffPath = path
	return r
}

// A phone's proof outlives a graceful restart: the next daemon redeems it, once.
func TestAGracefulStopHandsAPhonesUnlockToTheNextDaemon(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resume-handoff.json")
	before := handoffStore(t, path)
	phone := &client{peerStanding: peerStanding{web: true, remote: true}}
	token, err := before.issue(phone)
	if err != nil || token == "" {
		t.Fatalf("issue: %q %v", token, err)
	}
	// The phone is connected when the daemon stops, so its grant goes over as dropped now.
	if n, err := before.handOff(); err != nil || n != 1 {
		t.Fatalf("hand off: %d %v", n, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the handoff should be a 0600 file: %v %v", info, err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), token) {
		t.Fatal("the handoff carries a usable token, not its hash")
	}

	after := handoffStore(t, path)
	if n, err := after.adoptHandoff(); err != nil || n != 1 {
		t.Fatalf("adopt: %d %v", n, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an adopted handoff should be gone, so it is honored once")
	}
	redialed := &client{peerStanding: peerStanding{web: true, remote: true}}
	if next, err := after.redeem(redialed, token); err != nil || next == "" {
		t.Fatalf("the phone should resume on the next daemon: %q %v", next, err)
	}
	if _, err := after.redeem(&client{peerStanding: peerStanding{web: true, remote: true}}, token); err == nil {
		t.Fatal("a proof is still one use after a handoff")
	}
	if n, _ := handoffStore(t, path).adoptHandoff(); n != 0 {
		t.Fatal("a third daemon adopted the same handoff")
	}
}

func TestAStaleHandoffIsRemovedAndNotHonored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resume-handoff.json")
	before := handoffStore(t, path)
	token, _ := before.issue(&client{peerStanding: peerStanding{web: true, remote: true}})
	before.now = func() time.Time { return time.Now().Add(-resumeHandoffFresh - time.Minute) }
	if _, err := before.handOff(); err != nil {
		t.Fatal(err)
	}
	after := handoffStore(t, path)
	if n, err := after.adoptHandoff(); err == nil || n != 0 {
		t.Fatalf("a stale handoff should be refused with a reason: %d %v", n, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("a stale handoff should still be removed")
	}
	if _, err := after.redeem(&client{peerStanding: peerStanding{web: true, remote: true}}, token); err == nil {
		t.Fatal("a stale handoff's proof resumed")
	}
}

// A graceful stop with nothing to hand on still writes, so a file planted before it is
// overwritten rather than adopted.
func TestAGracefulStopOverwritesAPlantedHandoff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resume-handoff.json")
	planted, _ := json.Marshal(resumeHandoff{Written: time.Now().UTC(), Grants: []handoffGrant{{Hash: strings.Repeat("ab", 32), Dropped: time.Now().UTC()}}})
	if err := os.WriteFile(path, planted, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := handoffStore(t, path).handOff(); err != nil {
		t.Fatal(err)
	}
	if n, err := handoffStore(t, path).adoptHandoff(); err != nil || n != 0 {
		t.Fatalf("the planted grant survived the stop: %d %v", n, err)
	}
}

func TestADaemonWithResumeOffWritesNoHandoff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resume-handoff.json")
	off := newResumeStore()
	off.handoffPath = path
	if n, err := off.handOff(); err != nil || n != 0 {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("a daemon with resume off wrote a handoff")
	}
}

// A refusal says, for the log, whether the proof was spent by an earlier redial or was
// never known, so a fingerprint after a drop names its cause (COI-3981).
func TestARefusedResumeSaysWhetherItsProofWasSpentOrUnknown(t *testing.T) {
	r := newResumeStore()
	r.untilClose = true
	token, _ := r.issue(&client{peerStanding: peerStanding{web: true, remote: true}})
	if _, err := r.redeem(&client{peerStanding: peerStanding{web: true, remote: true}}, token); err != nil {
		t.Fatal(err)
	}
	_, err := r.redeem(&client{peerStanding: peerStanding{web: true, remote: true}}, token)
	if err == nil || !strings.Contains(err.Error(), "was spent") {
		t.Fatalf("a second redeem of one proof should say it was spent: %v", err)
	}
	if _, err := r.redeem(&client{peerStanding: peerStanding{web: true, remote: true}}, "never-issued"); err == nil || !strings.Contains(err.Error(), "unknown here") {
		t.Fatalf("a proof never issued should say unknown: %v", err)
	}
}
