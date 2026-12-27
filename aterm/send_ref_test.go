package main

import (
	"strings"
	"testing"
)

// COI-5671: `name@ref` names one local session to send to, as it does for close and
// reload, instead of reading the ref as a host.
func TestSendTakesNameAtARefForALocalSeat(t *testing.T) {
	token, _, _ := spawnPair(t, pasteCat)
	asker, err := dialDaemon(false)
	if err != nil {
		t.Fatal(err)
	}
	defer asker.Close()
	listing, err := asker.request(frame{Type: "list"})
	if err != nil {
		t.Fatal(err)
	}
	ref := ""
	for _, view := range listing.Sessions {
		if view.Name == "scientist-evie" {
			ref = view.Ref
		}
	}
	if ref == "" {
		t.Fatal("the listing carries no ref for scientist-evie")
	}
	if state := sendWaiting(t, token, "scientist-evie@"+ref, "by ref", 30); state.State != "delivered" || state.Session != "scientist-evie" {
		t.Fatalf("send by name@ref answered %+v, want delivered to scientist-evie", state)
	}
	_, err = asker.request(frame{Type: "send", Token: token, Target: "scientist-evie@deadbeef", Body: "stale"})
	if err == nil || !strings.Contains(err.Error(), "is not a session") {
		t.Fatalf("a ref no session holds answered %v, want a stale-ref refusal", err)
	}
}
