package main

import (
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// pinsNow reads the set as a coordinator seat does.
func pinsNow(t *testing.T, token string) pinSet {
	t.Helper()
	reply, err := dialTest(t).c.request(frame{Type: "seat_pins", Token: token})
	if err != nil || reply.Pins == nil {
		t.Fatalf("seat_pins = %+v, %v", reply, err)
	}
	return *reply.Pins
}

func untilPins(t *testing.T, token string, ok func(pinSet) bool) pinSet {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		set := pinsNow(t, token)
		if ok(set) {
			return set
		}
		if time.Now().After(deadline) {
			t.Fatalf("the pins never settled: %+v", set)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// COI-6524: one seat of a configured role stays pinned, and the pin follows a relaunch.
func TestTheCanonicalSeatOfARoleStaysPinnedAcrossARelaunch(t *testing.T) {
	notifyRoster(t, "eng-platform")
	testDaemonWith(t, daemonOptions{CanonicalPinRoles: []string{"scientist"}})
	boss := dialTest(t)
	boss.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	token := boss.token()
	first := dialTest(t)
	first.spawn("scientist-a", "scientist", "A", `sleep 4`)
	set := untilPins(t, token, func(set pinSet) bool { return slices.Contains(set.Pinned, "scientist-a") })
	if len(set.Unpinned) != 0 {
		t.Fatalf("the first seat is the canonical one: %+v", set)
	}
	second := dialTest(t)
	second.spawn("scientist-b", "scientist", "B", `sleep 60`)
	set = untilPins(t, token, func(set pinSet) bool { return slices.Contains(set.Unpinned, "scientist-b") })
	if !slices.Equal(set.Pinned, []string{"scientist-a"}) {
		t.Fatalf("a second seat of the role is not pinned beside the canonical one: %+v", set)
	}
	set = untilPins(t, token, func(set pinSet) bool { return slices.Contains(set.Pinned, "scientist-b") })
	if slices.Contains(set.Pinned, "scientist-a") {
		t.Fatalf("the ended canonical seat is not pinned any more: %+v", set)
	}
}

func TestPinningAnotherSeatOfTheRoleMovesTheCanonicalPin(t *testing.T) {
	notifyRoster(t, "eng-platform")
	testDaemonWith(t, daemonOptions{CanonicalPinRoles: []string{"scientist"}})
	boss := dialTest(t)
	boss.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	token := boss.token()
	dialTest(t).spawn("scientist-a", "scientist", "A", `sleep 60`)
	dialTest(t).spawn("scientist-b", "scientist", "B", `sleep 60`)
	untilPins(t, token, func(set pinSet) bool { return slices.Contains(set.Unpinned, "scientist-b") })
	reply, err := dialTest(t).c.request(frame{Type: "seat_pin", Token: token, Session: "scientist-b", Pinned: yes()})
	if err != nil || reply.Pins == nil || !slices.Equal(reply.Pins.Pinned, []string{"scientist-b"}) || !slices.Equal(reply.Pins.Unpinned, []string{"scientist-a"}) {
		t.Fatalf("pinning b makes it the canonical seat and unpins a: %+v, %v", reply, err)
	}
}

func TestAHostWithNoCanonicalRoleLeavesThePinsAlone(t *testing.T) {
	notifyRoster(t, "eng-platform")
	testDaemonWith(t, daemonOptions{})
	boss := dialTest(t)
	boss.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	token := boss.token()
	dialTest(t).spawn("scientist-a", "scientist", "A", `sleep 60`)
	time.Sleep(time.Second)
	if set := pinsNow(t, token); len(set.Pinned) != 0 || len(set.Unpinned) != 0 {
		t.Fatalf("no configured role, no pins: %+v", set)
	}
}

// COI-6528: a restart that adopts live seats pins one of them with no launch, since the
// roles and the pin set are both in place before the daemon reconciles.
func TestARestartPinsTheCanonicalSeatItAdopts(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	dialTest(t).spawn("scientist-a", "scientist", "A", "sleep 60")
	rig.killDaemon(syscall.SIGTERM)
	t.Setenv(daemonCanonicalPinRolesEnv, "scientist")
	rig.startDaemon()
	waitFor(t, "the canonical pin at start", 10*time.Second, func() bool {
		return strings.Contains(rig.log.String(), "canonical pins are now [scientist-a]")
	})
}
