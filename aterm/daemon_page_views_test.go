package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func listedPage(t *testing.T, r *artifactRig, s *ptySession, page string) pageItem {
	t.Helper()
	reply, err := r.call(s, frame{Type: "page_list"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, p := range reply.Pages {
		if p.Page == page {
			return p
		}
	}
	t.Fatalf("page_list = %+v, want %s in it", reply.Pages, page)
	return pageItem{}
}

func TestAPublishedPageShowsZeroViewsThenOneAfterAPersonOpensIt(t *testing.T) {
	r, _ := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")
	page := publishedBy(t, r, s, cwd, "Income plan")

	if p := listedPage(t, r, s, page); p.Views == nil || *p.Views != 0 || p.LastViewed != "" {
		t.Fatalf("an unopened page lists 0 views and no time: %+v", p)
	}
	before := time.Now().UTC().Add(-time.Second)
	reply, err := owner(t, r).request(frame{Type: "page_view", PageID: page})
	if err != nil || reply.Type != "page_viewed" || reply.Views == nil || *reply.Views != 1 || reply.Counted == nil || !*reply.Counted {
		t.Fatalf("a person's open = %+v, %v", reply, err)
	}
	p := listedPage(t, r, s, page)
	seen, err := time.Parse(time.RFC3339Nano, p.LastViewed)
	if p.Views == nil || *p.Views != 1 || err != nil || seen.Before(before) {
		t.Fatalf("an opened page lists 1 view at a time after the open: %+v, %v", p, err)
	}
	if line := pageListLine(p); !strings.Contains(line, "views=1 last_viewed="+p.LastViewed) {
		t.Fatalf("list line = %q", line)
	}
}

func TestAPageListLineNamesItsSeatAndDaemonWhenTheHostDoes(t *testing.T) {
	views := 2
	full := pageListLine(pageItem{Page: "pg_a", Updated: "u", Title: "T", Pinned: true, Seat: "eng-platform-x", Daemon: "dmn_abc", Views: &views, LastViewed: "never"})
	if want := "pg_a  u  T  pinned  seat=eng-platform-x  daemon=dmn_abc  views=2 last_viewed=never"; full != want {
		t.Fatalf("list line = %q, want %q", full, want)
	}
	if line := pageListLine(pageItem{Page: "pg_a", Updated: "u", Title: "T"}); line != "pg_a  u  T" {
		t.Fatalf("an older page lists no seat or daemon: %q", line)
	}
}

func TestOpeningAPageAgainWithinAMinuteIsOneView(t *testing.T) {
	d, _ := wsDaemon(t)
	d.artifactDir = filepath.Join(t.TempDir(), "artifacts")
	const page = "pg_aaaaaaaaaaaaaaaaaaaa"
	start := time.Date(2026, 12, 20, 22, 0, 0, 0, time.UTC)

	if v, counted := d.countView(page, start); !counted || v.Views != 1 {
		t.Fatalf("first open = %+v, %v", v, counted)
	}
	if v, counted := d.countView(page, start.Add(viewDedupe-time.Second)); counted || v.Views != 1 || !v.LastViewed.Equal(start) {
		t.Fatalf("an open inside the minute changes nothing, even the time: %+v, %v", v, counted)
	}
	later := start.Add(viewDedupe)
	if v, counted := d.countView(page, later); !counted || v.Views != 2 || !v.LastViewed.Equal(later) {
		t.Fatalf("an open a full minute later counts: %+v, %v", v, counted)
	}

	fresh, _ := wsDaemon(t)
	fresh.artifactDir = d.artifactDir
	fresh.restoreViews()
	if got := fresh.viewsOf(page); got.Views != 2 || !got.LastViewed.Equal(later) {
		t.Fatalf("the count survives a restart: %+v", got)
	}
	fresh.forgetViews(page)
	if _, err := os.Stat(fresh.viewsFile(page)); !os.IsNotExist(err) {
		t.Fatalf("a removed page keeps no count file: %v", err)
	}
}

func TestOnlyAPersonsClientCountsAView(t *testing.T) {
	r, _ := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")
	page := publishedBy(t, r, s, cwd, "Income plan")

	if reply, err := owner(t, r).request(frame{Type: "page_view", PageID: "pg_bbbbbbbbbbbbbbbbbbbb"}); err == nil || reply.Reason != reasonNoPage {
		t.Fatalf("a page this daemon does not track = %+v, %v, want %s", reply, err, reasonNoPage)
	}
	wsSession(t, r.d, true)
	inside := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, inside, "welcome")
	if reply, err := inside.request(frame{Type: "page_view", PageID: page}); err == nil || reply.Reason != reasonSessionDescendant {
		t.Fatalf("a process inside a seat = %+v, %v, want %s", reply, err, reasonSessionDescendant)
	}
	if got := r.d.viewsOf(page); got.Views != 0 {
		t.Fatalf("a refused open counts nothing: %+v", got)
	}
}

func TestAHostedPageIsCountedAndListedBesideThePublishedOnes(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	page := r.host(s, cwd, "<p>when?</p>", false)

	if reply, err := r.person().request(frame{Type: "page_view", PageID: page}); err != nil || reply.Views == nil || *reply.Views != 1 {
		t.Fatalf("a person opens a hosted page = %+v, %v", reply, err)
	}
	counts, err := r.person().request(frame{Type: "page_views_get"})
	if err != nil || counts.PageViews[page].Views != 1 || counts.PageViews[page].LastViewed == "" {
		t.Fatalf("the client's view counts = %+v, %v", counts, err)
	}
	listed, err := r.call(s, frame{Type: "page_list"})
	if err != nil || len(listed.Pages) != 1 || !listed.Pages[0].Hosted || listed.Pages[0].Views == nil || *listed.Pages[0].Views != 1 {
		t.Fatalf("a durable host with no pages host lists its hosted page with a count: %+v, %v", listed, err)
	}
}
