package main

import (
	"os"
	"path/filepath"
	"testing"
)

// COI-4877: a reload ends the seat through the same path as any end, and a page hosted
// without standing keeps its answers across it.
func TestReloadKeepsANonStandingHostedPageAndItsAnswers(t *testing.T) {
	d, _, reopened := reloadRig(t, idleClaude, idleClaude, "c-1")
	if err := d.setHostKind(hostDurable); err != nil {
		t.Fatal(err)
	}
	d.artifactDir = filepath.Join(t.TempDir(), "artifacts")
	tuiEventually(t, d, "eng-platform-beetle-ox", stateIdle)
	seat := d.session("eng-platform-beetle-ox")
	d.mu.Lock()
	d.tokens[seat.token] = seat
	d.mu.Unlock()

	page := filepath.Join(seat.cwd, "answers.html")
	if err := os.WriteFile(page, []byte("<p>when?</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	asSeat := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, asSeat, "welcome")
	hosted, err := asSeat.request(frame{Type: "page_host", Token: seat.token, Title: "Pick a date", Path: page})
	if err != nil || !hostedPageID.MatchString(hosted.PageID) {
		t.Fatalf("host = %+v, %v", hosted, err)
	}
	if _, err := d.storeWrite(hosted.PageID, "date", rawJSON(`"2026-12-01"`), nil, byPerson, nil); err != nil {
		t.Fatal(err)
	}

	reloader := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, reloader, "welcome")
	if reply, err := reloader.request(frame{Type: "reload", Target: "eng-platform-beetle-ox"}); err != nil || reply.Type != "reloaded" {
		t.Fatalf("reload = %+v, %v", reply, err)
	}
	if len(*reopened) != 1 {
		t.Fatalf("the seat was not reopened: %+v", *reopened)
	}

	person := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, person, "welcome")
	got, err := person.request(frame{Type: "page_store_get", ArtifactID: hosted.PageID})
	if err != nil || len(got.Entries) != 1 || string(got.Entries[0].Value) != `"2026-12-01"` {
		t.Fatalf("after the reload the page's answers = %+v, %v, want the person's date", got, err)
	}
}
