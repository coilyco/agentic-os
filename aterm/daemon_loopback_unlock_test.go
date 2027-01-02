package main

import (
	"os"
	"testing"
)

// COI-3569: a browser on this host outside every session tree types as the operator
// unless the daemon is told to ask it for a passkey or device key first.
func loopbackBrowser() *client {
	return &client{peerStanding: peerStanding{web: true, pids: []int{os.Getpid()}}}
}

func TestLoopbackBrowserTypesFreelyUntilTheDaemonAsksForAnUnlock(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	if err := d.typingRefusal(loopbackBrowser(), ""); err != nil {
		t.Fatalf("with the setting off a loopback browser was refused: %v", err)
	}
}

func TestLoopbackBrowserNeedsAnUnlockWhenTheDaemonAsksForOne(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	d.loopbackUnlock = true
	cl := loopbackBrowser()
	if err := d.typingRefusal(cl, ""); reasonFor(err) != reasonPasskeyRequired {
		t.Fatalf("a locked loopback browser got %v, want %s", err, reasonPasskeyRequired)
	}
	if standing := d.typingStanding(cl); standing.Allowed || standing.Reason != reasonPasskeyRequired || standing.Passkey == "" {
		t.Fatalf("the welcome standing = %+v, want a passkey_required read-only state with enrollment", standing)
	}
	cl.asserted = true
	if err := d.typingRefusal(cl, ""); err != nil {
		t.Fatalf("an unlocked loopback browser was refused: %v", err)
	}
}

func TestTheLoopbackUnlockLeavesOtherPeersAsTheyWere(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	d.loopbackUnlock = true
	if err := d.typingRefusal(&client{peerStanding: peerStanding{pids: []int{os.Getpid()}}}, ""); err != nil {
		t.Fatalf("a unix socket peer outside every session was refused: %v", err)
	}
	inside := loopbackBrowser()
	d.sessions["seat"] = &ptySession{name: "seat", pid: os.Getpid()}
	if err := d.typingRefusal(inside, "cannot type"); reasonFor(err) != reasonSessionDescendant {
		t.Fatalf("a browser inside a session got %v, want %s", err, reasonSessionDescendant)
	}
}
