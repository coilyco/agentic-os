package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fillStanding holds maxStandingArtifacts standing pages p0..p15, oldest first, with
// the given indexes waiting on Kai.
func fillStanding(t *testing.T, r *artifactRig, s *ptySession, cwd string, waiting ...int) {
	t.Helper()
	path := filepath.Join(cwd, "page.html")
	if err := os.WriteFile(path, []byte("<p>x</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxStandingArtifacts; i++ {
		wait := false
		for _, w := range waiting {
			wait = wait || w == i
		}
		reply, err := r.call(s, frame{Type: "artifact_add", URL: fmt.Sprintf("https://claude.ai/artifact/p%d", i), Title: "T", Path: path, Standing: true, Waiting: &wait})
		if err != nil {
			t.Fatalf("page %d should fit: %+v, %v", i, reply, err)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// COI-4141: a page waiting on Kai takes a standing slot from the oldest page that is not
// waiting, and the reply names the page it displaced.
func TestAWaitingStandingPageDisplacesTheOldestPageNotWaiting(t *testing.T) {
	r := newArtifactRig(t)
	s, cwd := r.seat("scientist-evie")
	fillStanding(t, r, s, cwd, 0)
	other, otherCwd := r.seat("scientist-beth")
	path := filepath.Join(otherCwd, "page.html")
	_ = os.WriteFile(path, []byte("<p>x</p>"), 0o600)
	wait := true
	reply, err := r.call(other, frame{Type: "artifact_add", URL: "https://claude.ai/artifact/extra", Title: "T", Path: path, Standing: true, Waiting: &wait})
	if err != nil || !strings.Contains(reply.Text, "p1") {
		t.Fatalf("a waiting page at the limit answered %+v, %v, want it to name p1 as displaced", reply, err)
	}
	r.d.apps.mu.Lock()
	defer r.d.apps.mu.Unlock()
	if e := r.d.apps.artifacts["extra"]; e == nil || !e.Standing || !e.Waiting {
		t.Fatalf("the waiting page is %+v, want it held standing", e)
	}
	if r.d.apps.artifacts["p1"] != nil || r.d.apps.artifacts["p0"] == nil {
		t.Fatal("the oldest page not waiting gives way and a waiting one stays")
	}
}

// With every standing page waiting nothing can give way, and the refusal says so.
func TestAWaitingStandingPageIsRefusedWhenEveryStandingPageWaits(t *testing.T) {
	r := newArtifactRig(t)
	s, cwd := r.seat("scientist-evie")
	all := make([]int, maxStandingArtifacts)
	for i := range all {
		all[i] = i
	}
	fillStanding(t, r, s, cwd, all...)
	other, otherCwd := r.seat("scientist-beth")
	path := filepath.Join(otherCwd, "page.html")
	_ = os.WriteFile(path, []byte("<p>x</p>"), 0o600)
	wait := true
	reply, err := r.call(other, frame{Type: "artifact_add", URL: "https://claude.ai/artifact/extra", Title: "T", Path: path, Standing: true, Waiting: &wait})
	if err == nil || reply.Reason != reasonTooMany || !strings.Contains(err.Error(), "waits on Kai") {
		t.Fatalf("answered %+v, %v, want %s naming that every standing page waits on Kai", reply, err, reasonTooMany)
	}
}

// A standing page Kai dismissed in the client is the first to give way, for any page.
func TestADismissedStandingPageGivesWayFirst(t *testing.T) {
	r := newArtifactRig(t)
	s, cwd := r.seat("scientist-evie")
	fillStanding(t, r, s, cwd)
	if _, _, err := r.d.dismissals.apply(decide("p7", true, time.Now())); err != nil {
		t.Fatal(err)
	}
	other, otherCwd := r.seat("scientist-beth")
	path := filepath.Join(otherCwd, "page.html")
	_ = os.WriteFile(path, []byte("<p>x</p>"), 0o600)
	reply, err := r.call(other, frame{Type: "artifact_add", URL: "https://claude.ai/artifact/extra", Title: "T", Path: path, Standing: true})
	if err != nil || !strings.Contains(reply.Text, "p7") {
		t.Fatalf("a page at the limit answered %+v, %v, want the dismissed p7 displaced", reply, err)
	}
}

// A hosted page takes the same path, and a page that is not waiting still hits the limit.
func TestAHostedWaitingStandingPageDisplacesToo(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	fillStanding(t, r, s, cwd)
	other, otherCwd := r.seat("scientist-beth")
	path := filepath.Join(otherCwd, "page.html")
	_ = os.WriteFile(path, []byte("<p>x</p>"), 0o600)
	plain, err := r.call(other, frame{Type: "page_host", Title: "T", Path: path, Standing: true})
	if err == nil || plain.Reason != reasonTooMany {
		t.Fatalf("a page not waiting answered %+v, %v, want %s", plain, err, reasonTooMany)
	}
	wait := true
	reply, err := r.call(other, frame{Type: "page_host", Title: "T", Path: path, Standing: true, Waiting: &wait})
	if err != nil || reply.PageID == "" || !strings.Contains(reply.Text, "p0") {
		t.Fatalf("a waiting hosted page answered %+v, %v, want p0 displaced", reply, err)
	}
}
