package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// nextFrame reads until a frame of a wanted type, failing on a deadline.
func nextFrame(t *testing.T, c *conn, want ...string) frame {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	// Cleared, or a later request on c fails on this wait's leftover deadline.
	defer func() { _ = c.raw.SetReadDeadline(time.Time{}) }()
	for {
		_ = c.raw.SetReadDeadline(deadline)
		message, err := c.read()
		if err != nil {
			t.Fatalf("waiting for %s: %v", strings.Join(want, " or "), err)
		}
		if slices.Contains(want, message.Type) {
			return message
		}
	}
}

// askingSeat is a live session whose token can ask, plus a connection to ask on.
func askingSeat(t *testing.T) (*testClient, string) {
	t.Helper()
	testDaemon(t)
	seat := dialTest(t)
	seat.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 30`)
	return seat, seat.token()
}

func subscribed(t *testing.T) *conn {
	t.Helper()
	client := dialTest(t)
	if err := client.c.write(frame{Type: "subscribe", ID: "s", Channel: "sessions"}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	nextFrame(t, client.c, "sessions")
	return client.c
}

func startAsk(t *testing.T, token string, ask choiceAsk) (*conn, chan frame) {
	t.Helper()
	asker := dialTest(t).c
	replies := make(chan frame, 1)
	if err := asker.write(frame{Type: "ask", ID: "q", Token: token, Ask: &ask}); err != nil {
		t.Fatalf("ask: %v", err)
	}
	go func() {
		for {
			message, err := asker.read()
			if err != nil {
				close(replies)
				return
			}
			if message.ID == "q" {
				replies <- message
				return
			}
		}
	}()
	return asker, replies
}

var colors = choiceAsk{Question: "Which color?", Options: []choiceOption{{Label: "red"}, {Label: "green", Description: "the calm one"}}}

func TestAskReachesClientsStampedAndReturnsThePick(t *testing.T) {
	_, token := askingSeat(t)
	client := subscribed(t)
	_, replies := startAsk(t, token, colors)
	shown := nextFrame(t, client, "ask").Ask
	if shown.From != "eng-platform Beetle-Ox" || shown.Session != "eng-platform-beetle-ox" || shown.Options[1].Description != "the calm one" {
		t.Fatalf("the ask should arrive stamped with the asker's seat: %+v", shown)
	}
	if err := client.write(frame{Type: "answer", ID: "a", AskID: shown.ID, Picks: []int{1}}); err != nil {
		t.Fatalf("answer: %v", err)
	}
	if settled := nextFrame(t, client, "asked"); settled.AskID != shown.ID || settled.State != "answered" || len(settled.Picks) != 1 || settled.Picks[0] != 1 {
		t.Fatalf("every client should hear it settle, with the pick: %+v", settled)
	}
	reply := receive(t, replies, "reply")
	if reply.Type != "answered" || reply.Answer.State != "answered" || strings.Join(reply.Answer.Labels, ",") != "green" {
		t.Fatalf("the asker should get the pick back: %+v %+v", reply, reply.Answer)
	}
}

func TestAskReplaysToAClientThatSubscribesLate(t *testing.T) {
	_, token := askingSeat(t)
	early := subscribed(t)
	startAsk(t, token, colors)
	id := nextFrame(t, early, "ask").Ask.ID
	late := subscribed(t)
	if replayed := nextFrame(t, late, "ask").Ask; replayed.ID != id {
		t.Fatalf("a pending ask should replay on subscribe: %+v", replayed)
	}
}

func TestAnswerIsHeldToWhatTheAskOffered(t *testing.T) {
	_, token := askingSeat(t)
	client := subscribed(t)
	startAsk(t, token, colors)
	id := nextFrame(t, client, "ask").Ask.ID
	for name, bad := range map[string]frame{
		"a pick past the options": {Picks: []int{2}},
		"two picks on one-pick":   {Picks: []int{0, 1}},
		"text with no other":      {Text: "blue"},
		"nothing at all":          {},
	} {
		bad.Type, bad.ID, bad.AskID = "answer", "bad", id
		if err := client.write(bad); err != nil {
			t.Fatalf("write: %v", err)
		}
		if reply := nextFrame(t, client, "error"); reply.Code != exitUsage {
			t.Fatalf("%s should be refused with exit 2: %+v", name, reply)
		}
	}
}

func TestAskRefusesATokenItNeverIssued(t *testing.T) {
	testDaemon(t)
	c := dialTest(t)
	reply, err := c.c.request(frame{Type: "ask", Token: "forged", Ask: &colors})
	if err == nil || reply.Code != exitUsage {
		t.Fatalf("a forged token must not ask: %v (code %d)", err, reply.Code)
	}
}
