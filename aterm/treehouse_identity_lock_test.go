package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestASecondDaemonOnOneIdentityDirectoryDoesNotDialTheBroker(t *testing.T) {
	r := newBrokeredRig(t)
	if r.d.treehouse.Load() == nil {
		t.Fatal("the first daemon dials the broker")
	}
	old := identityPoll
	identityPoll = 20 * time.Millisecond
	t.Cleanup(func() { identityPoll = old })

	logs := &lockedBuffer{}
	stray := newDaemon(func(format string, args ...any) { fmt.Fprintf(logs, format+"\n", args...) })
	stray.holdDir = testHoldDir(t)
	wsSession(t, stray, false)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	stray.startTreehouse(ctx, r.options())
	time.Sleep(200 * time.Millisecond)
	if stray.treehouse.Load() != nil || !strings.Contains(logs.String(), "another daemon holds the identity") {
		t.Fatalf("a second daemon on the same key directory leaves the dial to the first: %s", logs.String())
	}

	r.cancel()
	deadline := time.Now().Add(5 * time.Second)
	for stray.treehouse.Load() == nil {
		if time.Now().After(deadline) {
			t.Fatalf("the second daemon never took the identity once the first ended: %s", logs.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
}
