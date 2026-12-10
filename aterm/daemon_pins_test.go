package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// subscribedClient is a person's client on the sessions channel, past its replayed set.
func pinsClient(t *testing.T, d *daemon) (*conn, pinSet) {
	t.Helper()
	c := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	if !slices.Contains(nextFrame(t, c, "welcome").Features, pinsFeature) {
		t.Fatalf("the welcome should offer %q", pinsFeature)
	}
	if _, err := c.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	return c, *nextFrame(t, c, "pins").Pins
}

func yes() *bool { v := true; return &v }
func no() *bool  { v := false; return &v }

// COI-3917: a pin set on one client shows on another, and an unpin clears both.
func TestAPinOnOneClientReachesEveryOther(t *testing.T) {
	d, _ := wsDaemon(t)
	phone, start := pinsClient(t, d)
	desktop, _ := pinsClient(t, d)
	if len(start.Pinned) != 0 || len(start.Unpinned) != 0 {
		t.Fatalf("a fresh daemon replays no pins: %+v", start)
	}
	reply, err := phone.request(frame{Type: "pin", Session: "scientist-evie", Pinned: yes()})
	if err != nil || reply.Pins == nil || !slices.Equal(reply.Pins.Pinned, []string{"scientist-evie"}) {
		t.Fatalf("pin = %+v, %v", reply, err)
	}
	if got := nextFrame(t, desktop, "pins").Pins; !slices.Equal(got.Pinned, []string{"scientist-evie"}) {
		t.Fatalf("the other client hears the pin: %+v", got)
	}
	unpinned, err := desktop.request(frame{Type: "pin", Session: "scientist-evie", Pinned: no()})
	if err != nil || unpinned.Pins == nil {
		t.Fatalf("unpin = %+v, %v", unpinned, err)
	}
	// request drops the desktop's own broadcast when it beats the reply, so the desktop is
	// read from the reply. The phone may still hold its pin broadcast, so it reads on.
	heard := nextFrame(t, phone, "pins").Pins
	if len(heard.Unpinned) == 0 {
		heard = nextFrame(t, phone, "pins").Pins
	}
	for _, got := range []*pinSet{unpinned.Pins, heard} {
		if len(got.Pinned) != 0 || !slices.Equal(got.Unpinned, []string{"scientist-evie"}) {
			t.Fatalf("an unpin clears the pin on every client and is remembered against a role default: %+v", got)
		}
	}
	_, replayed := pinsClient(t, d)
	if !slices.Equal(replayed.Unpinned, []string{"scientist-evie"}) {
		t.Fatalf("a late subscriber is replayed the set: %+v", replayed)
	}
}

// A device's local pins move over once, and what the daemon already holds wins.
func TestADevicesPinsMergeWithoutOverridingTheDaemons(t *testing.T) {
	d, _ := wsDaemon(t)
	c, _ := pinsClient(t, d)
	if _, err := c.request(frame{Type: "pin", Session: "prod-director-griffin", Pinned: no()}); err != nil {
		t.Fatal(err)
	}
	reply, err := c.request(frame{Type: "pins_merge", Pins: &pinSet{
		Pinned:   []string{"prod-director-griffin", "eng-platform-beetle", "bad name"},
		Unpinned: []string{"scientist-evie"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := reply.Pins; !slices.Equal(got.Pinned, []string{"eng-platform-beetle"}) || !slices.Equal(got.Unpinned, []string{"prod-director-griffin", "scientist-evie"}) {
		t.Fatalf("merge keeps the daemon's choice, adds the rest, drops a bad name: %+v", got)
	}
}

func TestPinsSurviveARestartAndStayInMemoryWithoutAPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), pinsFile)
	var store pinStore
	if err := store.load(path); err != nil {
		t.Fatalf("a missing file is an empty set: %v", err)
	}
	if _, err := store.apply(func(set *pinSet) { set.Pinned = append(set.Pinned, "scientist-evie") }); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("pins are kept 0600: %v, %v", info, err)
	}
	var restarted pinStore
	if err := restarted.load(path); err != nil || !slices.Equal(restarted.snapshot().Pinned, []string{"scientist-evie"}) {
		t.Fatalf("a restart reads the set back: %+v, %v", restarted.snapshot(), err)
	}
	_ = os.WriteFile(path, []byte(`{"format":"other"}`), 0o600)
	if err := restarted.load(path); err == nil || len(restarted.snapshot().Pinned) != 0 {
		t.Fatal("a file in another format starts empty and says so")
	}
}

func TestAPinIsJudgedAsTypingIs(t *testing.T) {
	d, _ := wsDaemon(t)
	device := pipeClient(t, d, peerStanding{web: true, remote: true})
	nextFrame(t, device, "welcome")
	if reply, err := device.request(frame{Type: "pin", Session: "scientist-evie", Pinned: yes()}); err == nil || reply.Reason != reasonPasskeyRequired {
		t.Fatalf("a locked device's pin = %+v, %v, want %s", reply, err, reasonPasskeyRequired)
	}
	wsSession(t, d, true)
	inside := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, inside, "welcome")
	if reply, err := inside.request(frame{Type: "pin", Session: "scientist-evie", Pinned: yes()}); err == nil || reply.Reason != reasonSessionDescendant {
		t.Fatalf("a process inside a seat = %+v, %v, want %s", reply, err, reasonSessionDescendant)
	}
	if got := d.pins.snapshot(); len(got.Pinned) != 0 {
		t.Fatalf("a refused pin changes nothing: %+v", got)
	}
}
