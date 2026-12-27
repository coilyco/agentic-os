package main

import (
	"strings"
	"testing"
)

// COI-4917: drop and close reach a linked host, for the operator and the director only.

// ask sends a frame from a client of h and returns the reply and its error.
func (h *meshHost) ask(t *testing.T, request frame) (frame, error) {
	t.Helper()
	request.ID = randomID(4)
	return h.client(t).c.request(request)
}

// listed is the director taking a listing, which is what lets it close by name.
func (h *meshHost) listed(t *testing.T, token string) {
	t.Helper()
	if _, err := h.ask(t, frame{Type: "list", Mesh: true, Token: token}); err != nil {
		t.Fatalf("list: %v", err)
	}
}

func TestTheDirectorClearsAndClosesAStuckSeatOnAnotherHost(t *testing.T) {
	shortAlerts(t)
	mac, pod := linkedPair(t)
	director, _ := mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	sender, _ := mac.seatOn(t, "game-dev-whale", "game-dev", "Whale")
	pod.client(t).spawn("sysadmin-senior-stuck", "sysadmin-senior", "Stuck", permissionCard)
	eventually(t, "the card holds the seat", func() bool {
		return pod.d.session("sysadmin-senior-stuck").view().State == statePrompt
	})
	if _, err := mac.send(t, frame{Token: sender, Target: "sysadmin-senior-stuck@pod", Body: "gate"}); err != nil {
		t.Fatalf("send: %v", err)
	}

	mac.listed(t, director)
	if _, err := mac.ask(t, frame{Type: "close", Token: director, Target: "sysadmin-senior-stuck@pod", Force: true}); err == nil || !strings.Contains(err.Error(), "undelivered") {
		t.Fatalf("close over held mail = %v, want it refused", err)
	}
	reply, err := mac.ask(t, frame{Type: "drop", Token: director, Target: "sysadmin-senior-stuck@pod"})
	if err != nil || reply.Session != "sysadmin-senior-stuck@pod" || !strings.Contains(reply.Text, "dropped 1 undelivered") {
		t.Fatalf("drop = %+v, %v", reply, err)
	}
	reply, err = mac.ask(t, frame{Type: "close", Token: director, Target: "sysadmin-senior-stuck@pod", Force: true})
	if err != nil || reply.Type != "closed" || reply.Session != "sysadmin-senior-stuck@pod" {
		t.Fatalf("close = %+v, %v", reply, err)
	}
	if pod.d.session("sysadmin-senior-stuck") != nil {
		t.Fatal("the seat is still live on the pod")
	}
}

func TestOnlyTheOperatorAndTheDirectorReachAnotherHost(t *testing.T) {
	mac, pod := linkedPair(t)
	worker, _ := mac.seatOn(t, "scientist-evie", "scientist", "Evie")
	director, _ := mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	pod.seatOn(t, "frontend-eng-imp", "frontend-eng", "Imp")

	for _, kind := range []string{"close", "drop"} {
		if _, err := mac.ask(t, frame{Type: kind, Token: worker, Target: "frontend-eng-imp@pod"}); err == nil || !strings.Contains(err.Error(), "only the operator and the director") {
			t.Fatalf("a scientist's %s = %v, want a role refusal", kind, err)
		}
	}
	// A director that never listed the seat cannot close by a name that may be reused.
	if _, err := mac.ask(t, frame{Type: "close", Token: director, Target: "frontend-eng-imp@pod"}); err == nil || !strings.Contains(err.Error(), "not in a listing") {
		t.Fatalf("an unlisted close = %v", err)
	}
	if _, err := mac.ask(t, frame{Type: "close", Token: director, Target: "frontend-eng-imp@00000000@pod"}); err == nil || !strings.Contains(err.Error(), "different session") {
		t.Fatalf("a stale ref = %v", err)
	}
	// The receiving daemon checks the role again, whatever the caller's daemon sent.
	link := mac.d.linkTo("pod")
	if _, err := link.call(frame{Type: meshClose, Target: "frontend-eng-imp@00000000", Role: "scientist", Identity: "Evie"}, meshEndWait); err == nil || !strings.Contains(err.Error(), "only the operator and the director") {
		t.Fatalf("a forwarded scientist close = %v", err)
	}
	if pod.d.session("frontend-eng-imp") == nil {
		t.Fatal("a refused close ended the seat")
	}
}

func TestSplitHostLeavesARefAndABareName(t *testing.T) {
	for target, want := range map[string][2]string{
		"eng-platform-beetle":          {"eng-platform-beetle", ""},
		"eng-platform-beetle@0a1b2c3d": {"eng-platform-beetle@0a1b2c3d", ""},
		"imp@pod":                      {"imp", "pod"},
		"imp@0a1b2c3d@pod":             {"imp@0a1b2c3d", "pod"},
		"imp@":                         {"imp@", ""},
		"@pod":                         {"@pod", ""},
	} {
		rest, host := splitHost(target)
		if rest != want[0] || host != want[1] {
			t.Errorf("splitHost(%q) = %q, %q, want %q, %q", target, rest, host, want[0], want[1])
		}
	}
}
