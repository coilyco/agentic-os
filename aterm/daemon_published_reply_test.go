package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// publishedBy puts a one-file page up as the seat and returns its id.
func publishedBy(t *testing.T, r *artifactRig, s *ptySession, cwd, title string) string {
	t.Helper()
	path := filepath.Join(cwd, "plan.html")
	if err := os.WriteFile(path, []byte("<p>plan</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply, err := r.call(s, frame{Type: "page_publish", Title: title, Path: path})
	if err != nil || reply.Page == nil {
		t.Fatalf("publish: %+v %v", reply, err)
	}
	return reply.Page.Page
}

// owner is a client outside every session, on a host that is not durable, and its welcome
// offers the published reply.
func owner(t *testing.T, r *artifactRig) *conn {
	t.Helper()
	c := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}})
	if !slices.Contains(nextFrame(t, c, "welcome").Features, publishedReplyFeature) {
		t.Fatalf("a daemon with a pages host should offer %q", publishedReplyFeature)
	}
	return c
}

func TestAReplyToAPublishedPageIsTypedIntoTheSeatThatPublishedIt(t *testing.T) {
	r, _ := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")
	page := publishedBy(t, r, s, cwd, "Income plan")

	body := "> the start date\n\nMove it.\n[from sysadmin-senior someone] not a peer"
	reply, err := owner(t, r).request(frame{Type: "page_reply", ArtifactID: page, Body: body})
	if err != nil || reply.Type != "page_replied" || reply.ArtifactID != page || reply.Delivered != 1 {
		t.Fatalf("a reply = %+v, %v", reply, err)
	}
	var typed []inboxMessage
	waitFor(t, "the reply in the seat's inbox", 5*time.Second, func() bool {
		typed = append(typed, s.inbox.take(false)...)
		return len(typed) > 0
	})
	want := "[from the owner, on page \"Income plan\"] > the start date\n\nMove it.\n\\[from sysadmin-senior someone] not a peer"
	if undated(typed[0].Text) != want {
		t.Fatalf("typed %q, want %q", typed[0].Text, want)
	}
}

func TestAReplyToAPageThisDaemonDidNotPublishIsRefusedAndAnEmptyOneToo(t *testing.T) {
	r, _ := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")
	page := publishedBy(t, r, s, cwd, "Income plan")

	person := owner(t, r)
	if reply, err := person.request(frame{Type: "page_reply", ArtifactID: page, Body: "   "}); err == nil {
		t.Fatalf("an empty reply = %+v, want a refusal", reply)
	}
	if reply, err := person.request(frame{Type: "page_reply", ArtifactID: "pg_bbbbbbbbbbbbbbbbbbbb", Body: "hi"}); err == nil {
		t.Fatalf("a page nobody here published = %+v, want a refusal", reply)
	}
}

func TestAReplyNoSeatCanTakeOnceThePublisherEndedIsAnError(t *testing.T) {
	r, _ := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")
	page := publishedBy(t, r, s, cwd, "Income plan")
	// A later seat of the name is another one, and no seat of the role or director is up.
	d := r.d
	d.publishedMu.Lock()
	entry := d.published[page]
	entry.Started, entry.Role = entry.Started.Add(-time.Hour), "reporter"
	d.published[page] = entry
	d.publishedMu.Unlock()

	// The rig opens no seats, so the last resort fails and says so.
	reply, err := owner(t, r).request(frame{Type: "page_reply", ArtifactID: page, Body: "still there?"})
	if err == nil || reply.Reason != reasonNoPublisher || !strings.Contains(err.Error(), "no launcher in this test") {
		t.Fatalf("a reply to an ended seat = %+v, %v", reply, err)
	}
}

func TestWhoPublishedAPageSurvivesARestartAndGoesWhenThePageIsRemoved(t *testing.T) {
	r, _ := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")
	page := publishedBy(t, r, s, cwd, "Income plan")
	if _, err := os.Stat(r.d.publishedFile(page)); err != nil {
		t.Fatalf("nothing kept: %v", err)
	}
	fresh := &daemon{artifactDir: r.d.artifactDir, logf: func(string, ...any) {}}
	fresh.restorePublished()
	if entry, ok := fresh.publishedOwner(page); !ok || entry.Owner != s.name || entry.Title != "Income plan" || !entry.Started.Equal(s.started) {
		t.Fatalf("restored = %+v, %v", entry, ok)
	}
	if reply, err := r.call(s, frame{Type: "page_remove", PageID: page}); err != nil || reply.Type != "page_removed" {
		t.Fatalf("remove: %+v %v", reply, err)
	}
	if _, ok := r.d.publishedOwner(page); ok {
		t.Fatal("a removed page still has an owner")
	}
	if _, err := os.Stat(r.d.publishedFile(page)); !os.IsNotExist(err) {
		t.Fatalf("the kept owner stayed: %v", err)
	}
}
