package main

import (
	"strings"
	"testing"
	"time"
)

func TestGooseReplyIsTheAnswerThatEndsTheTurn(t *testing.T) {
	entry, run := gooseFixtureDB(t)
	// The fixture ends on tool steps after a reply, so the turn has no answer yet.
	mid, err := replyOf(entry, nil)
	if err != nil || mid.Text != "" || mid.Complete {
		t.Fatalf("mid-turn: %v %+v", err, mid)
	}
	run(`INSERT INTO messages VALUES (23, 'msg_23', '20260101_1', 'assistant', '[{"type":"text","text":"All done."}]', 1794000050, '{}');`)
	done, err := replyOf(entry, nil)
	if err != nil || done.Text != "All done." || !done.Complete || done.Session != entry.Name {
		t.Fatalf("after the answer: %v %+v", err, done)
	}
	if want := time.Date(2026, 11, 6, 21, 20, 50, 0, time.UTC); !done.At.Equal(want) {
		t.Fatalf("reply time %v, want %v", done.At, want)
	}
	if !strings.HasSuffix(done.Source, "sessions.db") {
		t.Fatalf("source %q", done.Source)
	}
}

func TestLastGooseReplyJoinsTheTrailingReplies(t *testing.T) {
	yes := true
	items := []transcriptItem{
		{Kind: transcriptKindReply, Text: "before the tool"},
		{Kind: transcriptKindTool},
		{Kind: transcriptKindReply, Text: "first"},
		{Kind: transcriptKindReply, Text: "second", Complete: &yes, At: "2026-11-06T21:20:50Z"},
	}
	text, complete, at := lastGooseReply(items)
	if text != "first\n\nsecond" || !complete || at.IsZero() {
		t.Fatalf("got %q %t %v", text, complete, at)
	}
	if text, complete, _ := lastGooseReply(items[:2]); text != "" || complete {
		t.Fatalf("a tool step ends the turn open: %q %t", text, complete)
	}
	if text, complete, _ := lastGooseReply(nil); text != "" || complete {
		t.Fatalf("no items: %q %t", text, complete)
	}
}
