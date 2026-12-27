package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestTranscriptVerbPrintsTheSameItemsForAGooseSeat(t *testing.T) {
	entry, _ := gooseFixtureDB(t)
	reply, err := gooseTranscript(entry, nil, transcriptRequest{Limit: transcriptMaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	view := transcriptView{Session: entry.Name, Reader: reply.Reader, Items: reply.Items, Cursor: reply.Cursor, Older: reply.Older, More: reply.More}
	var text bytes.Buffer
	if err := writeTranscript(&text, view); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"eng-platform-a-1111  goose", "-- prompt", "-- tool ", "cursor: "} {
		if !strings.Contains(text.String(), want) {
			t.Fatalf("the printed transcript has no %q:\n%s", want, text.String())
		}
	}
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	var back transcriptView
	if err := json.Unmarshal(raw, &back); err != nil || len(back.Items) != len(reply.Items) || back.Reader != "goose" {
		t.Fatalf("the json shape does not round-trip: %v %d of %d %q", err, len(back.Items), len(reply.Items), back.Reader)
	}
}

func TestTranscriptVerbNamesWhyADaemonSeatHasNoTranscript(t *testing.T) {
	testDaemon(t)
	tc := dialTest(t)
	tc.spawn("transcript-test", "eng-platform", "Beetle-Ox", "exec cat")
	_, err := transcriptViaDaemon("transcript-test", transcriptRequest{})
	if err == nil || !strings.Contains(err.Error(), reasonNoTranscript) {
		t.Fatalf("a seat with no ledger record should refuse with %q, got %v", reasonNoTranscript, err)
	}
}

func TestToolArgsCarryOnlyNamedKeysAndAreCut(t *testing.T) {
	tool := &transcriptTool{}
	tool.setArg("content", "an edit body stays out")
	tool.setArg("path", "")
	if tool.Args != nil {
		t.Fatalf("an unnamed key or an empty value must add nothing, got %v", tool.Args)
	}
	tool.setArg("file_path", strings.Repeat("a", transcriptArgCap+50))
	if got := len(tool.Args["file_path"]); got != transcriptArgCap {
		t.Fatalf("a long value is cut to %d bytes, got %d", transcriptArgCap, got)
	}
}
