package main

import (
	"strings"
	"testing"
	"time"
)

// sendAcking sends with an ack deadline, as `treehouse send --ack` does.
func sendAcking(t *testing.T, token, target, body string, within int) peerMessage {
	t.Helper()
	c, err := dialDaemon(false)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	reply, err := c.request(frame{Type: "send", Token: token, Target: target, Body: body, Wait: 1, Ack: within})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	return *reply.Message
}

const heldAtACard = `echo TOKEN=$ATERM_SESSION_TOKEN; printf 'READY\033[?2004h\n'; printf 'Do you want to proceed?\r\n1. Yes\r\nEsc to cancel\r\n'; sleep 30; exec cat`

// COI-5985: a dispatch to a seat at a card raises a sender notice after the deadline.
func TestASendToASeatAtACardRaisesASenderNoticeAfterTheDeadline(t *testing.T) {
	token, sender, target := spawnPair(t, heldAtACard)
	target.until("Esc to cancel")
	state := sendAcking(t, token, "scientist", "take COI-1", 1)
	if state.State != "held" {
		t.Fatalf("state = %+v, want held behind the card", state)
	}
	sender.until("was not acknowledged within 1s (held")
	if !strings.Contains(sender.output.String(), "message "+state.ID+" to scientist-evie") {
		t.Fatalf("the notice should name the message and its target:\n%q", sender.output.String())
	}
}

// A message from the target back to the sender is the acknowledgement.
func TestAReplyClearsTheAckDeadline(t *testing.T) {
	token, sender, target := spawnPair(t, heldAtACard)
	targetToken := target.token()
	target.until("Esc to cancel")
	sendAcking(t, token, "scientist", "take COI-2", 1)
	if state := sendWaiting(t, targetToken, "eng-platform", "taking it", 1); state.State == "failed" {
		t.Fatalf("the reply failed: %+v", state)
	}
	sender.drain(2500 * time.Millisecond)
	if strings.Contains(sender.output.String(), "not acknowledged") {
		t.Fatalf("a reply should clear the deadline:\n%q", sender.output.String())
	}
}

// A sender that has ended leaves the notice to a live prod-director.
func TestAnEndedSenderLeavesTheNoticeToALiveDirector(t *testing.T) {
	token, _, target := spawnPair(t, heldAtACard)
	target.until("Esc to cancel")
	director := dialTest(t)
	director.spawn("prod-director-calm-griffin", "prod-director", "Calm-Griffin", pasteCat)
	director.until("READY")
	sendAcking(t, token, "scientist", "take COI-3", 3)
	if _, err := dialTest(t).c.request(frame{Type: "close", Target: "eng-platform-beetle-ox", Force: true}); err != nil {
		t.Fatalf("close: %v", err)
	}
	director.until("its sender eng-platform-beetle-ox has ended")
}

func TestParseAck(t *testing.T) {
	for _, tc := range []struct {
		text     string
		dispatch bool
		want     time.Duration
		bad      bool
	}{
		{"", false, 0, false},
		{"", true, defaultAckWithin, false},
		{"90s", true, 90 * time.Second, false},
		{"2h", false, 2 * time.Hour, false},
		{"soon", false, 0, true},
		{"-5m", false, 0, true},
		{"48h", false, 0, true},
	} {
		got, err := parseAck(tc.text, tc.dispatch)
		if (err != nil) != tc.bad || got != tc.want {
			t.Errorf("parseAck(%q, %v) = %v, %v", tc.text, tc.dispatch, got, err)
		}
	}
}
