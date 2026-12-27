package main

import (
	"strings"
	"testing"
	"time"
)

// A name live on two hosts is the sender's to disambiguate (COI-5443): the local seat
// used to win silently and the send read delivered.
func TestMeshRefusesABareNameTwoHostsAnswerTo(t *testing.T) {
	mac, pod := linkedPair(t)
	_, macSeat := mac.seatOn(t, "eng-platform-hearty-beetle", "eng-platform", "Hearty Beetle")
	_, podSeat := pod.seatOn(t, "eng-platform-hearty-beetle", "eng-platform", "Hearty Beetle")
	senderToken, _ := pod.seatOn(t, "prod-manager-cozy", "prod-manager", "Cozy")
	eventually(t, "the pod sees the Mac's seat", func() bool { return len(pod.d.remoteSeats()) > 0 })
	time.Sleep(1600 * time.Millisecond)

	for _, target := range []string{"hearty-beetle", "eng-platform-hearty-beetle", "Hearty Beetle"} {
		_, err := pod.send(t, frame{Token: senderToken, Target: target, Body: "which one"})
		if err == nil || !strings.Contains(err.Error(), "name one") ||
			!strings.Contains(err.Error(), "eng-platform-hearty-beetle@pod") ||
			!strings.Contains(err.Error(), "eng-platform-hearty-beetle@mac") {
			t.Fatalf("%q named on two hosts should be refused with both, got %v", target, err)
		}
	}

	state, err := pod.send(t, frame{Token: senderToken, Target: "eng-platform-hearty-beetle@mac", Body: "to the Mac"})
	if err != nil || state.State != "delivered" {
		t.Fatalf("a qualified remote name: %+v, %v", state, err)
	}
	macSeat.until("to the Mac")
	state, err = pod.send(t, frame{Token: senderToken, Target: "eng-platform-hearty-beetle@pod", Body: "to this host"})
	if err != nil || state.State != "delivered" {
		t.Fatalf("a name qualified with this host: %+v, %v", state, err)
	}
	podSeat.until("to this host")
}

func TestMeshKeepsARoleLocalFirstWhenAnotherHostHasTheSame(t *testing.T) {
	mac, pod := linkedPair(t)
	mac.seatOn(t, "eng-platform-hearty-beetle", "eng-platform", "Hearty Beetle")
	_, podSeat := pod.seatOn(t, "eng-platform-keen-beetle", "eng-platform", "Keen Beetle")
	senderToken, _ := pod.seatOn(t, "prod-manager-cozy", "prod-manager", "Cozy")
	eventually(t, "the pod sees the Mac's seat", func() bool { return len(pod.d.remoteSeats()) > 0 })
	time.Sleep(1600 * time.Millisecond)

	state, err := pod.send(t, frame{Token: senderToken, Target: "eng-platform", Body: "by role"})
	if err != nil || state.State != "delivered" || state.Session != "eng-platform-keen-beetle" {
		t.Fatalf("a role stays local-first: %+v, %v", state, err)
	}
	podSeat.until("by role")
}
