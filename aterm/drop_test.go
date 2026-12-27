package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// COI-4426: a seat holding a message could not be closed, and nothing could remove it.
func TestADroppedMessageFreesAHeldSessionToClose(t *testing.T) {
	rig := newClearRig(t)
	card, err := filepath.Abs(filepath.Join(claudeScreens, "review.txt"))
	if err != nil {
		t.Fatal(err)
	}
	target := rig.target("drop-target", "claude", `printf 'READY\033[?2004h\n'; cat `+card+`; exec cat`)
	target.until("Submit answers")
	if state := sendAs(t, rig.peer, "frontend-eng", "ping"); state.State != "held" {
		t.Fatalf("state = %s %q, want held behind the card", state.State, state.Reason)
	}

	closing := frame{Type: "close", Target: "drop-target", Force: true}
	if _, err := rig.tc.c.request(closing); err == nil || !strings.Contains(err.Error(), "treehouse drop drop-target") {
		t.Fatalf("close = %v, want a refusal that names the way out", err)
	}
	drop := func(token string) (frame, error) {
		if token != "" {
			if _, err := rig.tc.c.request(frame{Type: "list", Token: token}); err != nil {
				t.Fatalf("list as the caller: %v", err)
			}
		}
		return rig.tc.c.request(frame{Type: "drop", Token: token, Target: "drop-target"})
	}
	if _, err := drop(rig.peer); err == nil || !strings.Contains(err.Error(), "may not drop") {
		t.Fatalf("a peer's drop = %v, want refused", err)
	}
	reply, err := drop(rig.director)
	if err != nil || reply.Type != "dropped" || !strings.HasPrefix(reply.Text, "dropped 1 undelivered") {
		t.Fatalf("the director's drop = %+v %v", reply, err)
	}
	if reply, err = drop(""); err != nil || reply.Text != "no undelivered messages to drop" {
		t.Fatalf("a second drop = %+v %v", reply, err)
	}
	if _, err := rig.tc.c.request(closing); err != nil {
		t.Fatalf("close after the drop: %v", err)
	}
	if strings.Contains(target.output.String(), "[from eng-platform") {
		t.Fatalf("a dropped message was typed:\n%q", target.output.String())
	}
}

func TestADropLeavesTheOperatorsWordsToTheOperator(t *testing.T) {
	typing := &pendingSend{msg: peerMessage{ID: "typing"}}
	composed := &pendingSend{msg: peerMessage{ID: "composed"}, human: true}
	peer := &pendingSend{msg: peerMessage{ID: "peer"}}
	s := &ptySession{pending: []*pendingSend{typing, composed, peer}, sending: typing}
	if got := s.takePending(false); !slices.Equal(got, []*pendingSend{peer}) {
		t.Fatalf("the director took %d messages, want the peer's alone", len(got))
	}
	if got := s.takePending(true); !slices.Equal(got, []*pendingSend{composed}) {
		t.Fatalf("the operator took %d messages, want the composed one", len(got))
	}
	if !slices.Equal(s.pending, []*pendingSend{typing}) {
		t.Fatal("a message being typed stays queued")
	}
}

// The delivery loop may still hold a dropped message, and must not bring it back.
func TestASettledMessageStaysSettled(t *testing.T) {
	p := &pendingSend{done: make(chan struct{})}
	p.setState("failed", "dropped")
	p.setState("held", "a prompt card")
	if got := p.snapshot(); got.State != "failed" || got.Reason != "dropped" {
		t.Fatalf("message = %s %q, want it to stay failed", got.State, got.Reason)
	}
}
