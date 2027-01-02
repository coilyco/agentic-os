package main

import (
	"context"
	"maps"
	"os"
	"slices"
	"testing"
	"time"
)

// atTheAnchor says a person typed at the anchor d at the moment given.
func atTheAnchor(d *daemon, at time.Time) {
	d.budget.mu.Lock()
	d.budget.input = at
	d.budget.mu.Unlock()
}

func pinsOf(h *meshHost) pinSet { return h.d.pins.snapshot() }

// COI-6559: one pin while a person types at the anchor, one per other host when away.
func TestAnAnchorHoldsThePinOnlyWhileAPersonTypesThereAndTheOthersYield(t *testing.T) {
	notifyRoster(t, "scientist")
	mac, pod := linkedPair(t)
	mac.d.pinAnchor = true
	mac.d.canonicalPinRoles = []string{"scientist"}
	pod.d.canonicalPinRoles = []string{"scientist"}
	mac.seatOn(t, "scientist-mac", "scientist", "Mac")
	pod.seatOn(t, "scientist-pod", "scientist", "Pod")

	eventually(t, "away, the pod holds its pin and the anchor holds none", func() bool {
		return slices.Equal(pinsOf(pod).Pinned, []string{"scientist-pod"}) && slices.Equal(pinsOf(mac).Unpinned, []string{"scientist-mac"}) && len(pinsOf(mac).Pinned) == 0
	})

	atTheAnchor(mac.d, time.Now())
	mac.d.tellPinPresence(true)
	mac.d.reconcileCanonicalPins()
	eventually(t, "a person at the anchor gives it the only pin", func() bool {
		return slices.Equal(pinsOf(mac).Pinned, []string{"scientist-mac"}) && slices.Equal(pinsOf(pod).Unpinned, []string{"scientist-pod"}) && len(pinsOf(pod).Pinned) == 0
	})

	atTheAnchor(mac.d, time.Time{})
	mac.d.tellPinPresence(false)
	mac.d.reconcileCanonicalPins()
	eventually(t, "a person who left gives the pin back to the pod", func() bool {
		return slices.Equal(pinsOf(pod).Pinned, []string{"scientist-pod"}) && len(pinsOf(mac).Pinned) == 0
	})
}

func TestAPeerCannotHoldThePinsDownPastOneLease(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	link := &meshLink{host: "mac"}
	far := time.Now().Add(24 * time.Hour)
	d.meshPinPresent(link, frame{Type: meshPinPresence, Due: &far})
	if d.pinsHeld() {
		t.Fatal("a lease from a linked anchor releases this host's pins")
	}
	d.budget.mu.Lock()
	until := d.budget.leases["mac"]
	d.budget.mu.Unlock()
	if until.After(time.Now().Add(pinBudgetPace.lease + time.Second)) {
		t.Fatalf("a lease is cut to one lease, not %s", time.Until(until))
	}
	d.budget.mu.Lock()
	d.budget.leases["mac"] = time.Now().Add(-time.Second)
	d.budget.mu.Unlock()
	if !d.pinsHeld() {
		t.Fatal("an ended lease gives the pins back with no word from the anchor")
	}
}

func TestAnAnchorHoldsByItsOwnPersonAndIgnoresAPeersWord(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	d.pinAnchor = true
	far := time.Now().Add(time.Minute)
	d.meshPinPresent(&meshLink{host: "other"}, frame{Due: &far})
	if d.pinsHeld() {
		t.Fatal("with nobody typing, an anchor holds none")
	}
	atTheAnchor(d, time.Now())
	if !d.pinsHeld() {
		t.Fatal("a person typing makes the anchor hold the pin")
	}
	atTheAnchor(d, time.Now().Add(-pinBudgetPace.window-time.Second))
	if d.pinsHeld() {
		t.Fatal("a person gone past the window takes the pin off the anchor")
	}
}

// The anchor counts typing by a person and never a process inside a seat.
func TestOnlyAPersonsTypingAtTheAnchorMakesThemPresent(t *testing.T) {
	d, _ := wsDaemon(t)
	d.pinAnchor = true
	wsSession(t, d, true)
	inside := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, inside, "welcome")
	if _, err := inside.request(frame{Type: "attach", Session: "scientist-evie", Replay: true, Rows: 24, Cols: 80}); err != nil {
		t.Fatal(err)
	}
	_ = inside.write(frame{Type: "input", Session: "scientist-evie", Data: []byte("x")})
	// Frames on one connection are handled in order, so the pong says the input was.
	if _, err := inside.request(frame{Type: "ping"}); err != nil {
		t.Fatal(err)
	}
	if d.budget.hereAt(time.Now()) {
		t.Fatal("a process inside a seat is not a person")
	}

	d.processes = func() ([]processEntry, error) { return []processEntry{{PID: os.Getpid(), PPID: 1}}, nil }
	d.budget.mu.Lock()
	d.budget.checked = time.Time{}
	d.budget.mu.Unlock()
	outside := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, outside, "welcome")
	if _, err := outside.request(frame{Type: "attach", Session: "scientist-evie", Replay: true, Rows: 24, Cols: 80}); err != nil {
		t.Fatal(err)
	}
	_ = outside.write(frame{Type: "input", Session: "scientist-evie", Data: []byte("x")})
	eventually(t, "a person's input makes the anchor hold", func() bool { return d.budget.hereAt(time.Now()) })

	atTheAnchor(d, time.Time{})
	d.notePerson(&client{peerStanding: peerStanding{remote: true}})
	if d.budget.hereAt(time.Now()) {
		t.Fatal("a device over the tailnet is not the anchor's own keyboard")
	}
}

// COI-6559: a client of another machine reads the pin that machine's daemon holds.
func TestAListReplySaysWhichSeatsThisDaemonHasPinned(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	d.roster = func(context.Context) (listedRoster, error) {
		return listedRoster{Roles: []listedRole{{Slug: "scientist", PinnedByDefault: true}, {Slug: "eng-platform"}}}, nil
	}
	if _, err := d.pins.apply(func(set *pinSet) {
		set.Unpinned = []string{"scientist-b"}
		set.Pinned = []string{"eng-platform-x"}
	}); err != nil {
		t.Fatal(err)
	}
	views := []sessionView{
		{Name: "scientist-a", Role: "scientist"},
		{Name: "scientist-b", Role: "scientist"},
		{Name: "eng-platform-x", Role: "eng-platform"},
		{Name: "eng-platform-y", Role: "eng-platform"},
	}
	d.attachPinned(views)
	got := map[string]bool{}
	for _, view := range views {
		got[view.Name] = *view.Pinned
	}
	want := map[string]bool{"scientist-a": true, "scientist-b": false, "eng-platform-x": true, "eng-platform-y": false}
	if !maps.Equal(got, want) {
		t.Fatalf("a coordinator seat starts pinned unless unpinned and a pin makes any seat so: %v, want %v", got, want)
	}
}
