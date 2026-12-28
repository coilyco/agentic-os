package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

const (
	expiringPage = "pg_aaaaaaaaaaaaaaaaaaab"
	keptPage     = "pg_aaaaaaaaaaaaaaaaaaac"
)

func hostedEntry(id, title string, s *ptySession, waiting bool) *artifactEntry {
	e := &artifactEntry{artifactView: artifactView{ID: id, Origin: originTreehouse, Title: title, Waiting: waiting}}
	if s != nil {
		e.Owner, e.Started = s.name, s.started
	} else {
		e.SeatEnded = true
	}
	return e
}

func (r *artifactRig) hold(entries ...*artifactEntry) {
	r.d.apps.mu.Lock()
	defer r.d.apps.mu.Unlock()
	if r.d.apps.artifacts == nil {
		r.d.apps.artifacts = map[string]*artifactEntry{}
	}
	for _, e := range entries {
		r.d.apps.artifacts[e.ID] = e
	}
}

func (r *artifactRig) holds(id string) bool {
	r.d.apps.mu.Lock()
	defer r.d.apps.mu.Unlock()
	return r.d.apps.artifacts[id] != nil
}

func dismissAt(t *testing.T, d *daemon, id string, at time.Time) {
	t.Helper()
	if _, _, err := d.dismissals.apply(decide(id, true, at)); err != nil {
		t.Fatal(err)
	}
}

// COI-6270: a page dismissed more than the window ago is gone from the store and the
// list once the clock passes it, and one inside the window stays.
func TestADismissedPageExpiresAfterTheWindow(t *testing.T) {
	r := newArtifactRig(t)
	r.hold(hostedEntry(expiringPage, "Old", nil, false), hostedEntry(keptPage, "Recent", nil, false))
	start := time.Now().UTC()
	dismissAt(t, r.d, expiringPage, start)
	dismissAt(t, r.d, keptPage, start.Add(2*time.Hour))

	r.d.expireDismissed(context.Background(), start.Add(47*time.Hour))
	if !r.holds(expiringPage) || !r.holds(keptPage) {
		t.Fatal("nothing is dismissed 48 hours yet")
	}
	r.d.expireDismissed(context.Background(), start.Add(48*time.Hour))
	if r.holds(expiringPage) || !r.holds(keptPage) {
		t.Fatalf("at 48h the first page goes and the later one stays: first held %v, second held %v", r.holds(expiringPage), r.holds(keptPage))
	}
	r.d.expireDismissed(context.Background(), start.Add(51*time.Hour))
	if r.holds(keptPage) {
		t.Fatal("the later page goes 48 hours after its own dismissal")
	}
	if !r.d.wasRemoved(expiringPage) {
		t.Fatal("an expired hosted page leaves the removed marker an old link reads")
	}
}

// A restore before the window cancels the expiry, and a restore is a decision that stays.
func TestARestoredPageDoesNotExpire(t *testing.T) {
	r := newArtifactRig(t)
	r.hold(hostedEntry(expiringPage, "Old", nil, false))
	start := time.Now().UTC()
	dismissAt(t, r.d, expiringPage, start)
	if _, _, err := r.d.dismissals.apply(decide(expiringPage, false, start.Add(47*time.Hour))); err != nil {
		t.Fatal(err)
	}
	r.d.expireDismissed(context.Background(), start.Add(200*time.Hour))
	if !r.holds(expiringPage) {
		t.Fatal("a restored page stays however long ago it was dismissed")
	}
}

// A window of 0 keeps every dismissed page, and the window is the daemon's setting.
func TestAZeroWindowNeverExpires(t *testing.T) {
	r := newArtifactRig(t)
	r.hold(hostedEntry(expiringPage, "Old", nil, false))
	start := time.Now().UTC()
	dismissAt(t, r.d, expiringPage, start)
	r.d.dismissedExpiry = 0
	r.d.expireDismissed(context.Background(), start.Add(1000*time.Hour))
	if !r.holds(expiringPage) {
		t.Fatal("0 is never")
	}
	r.d.dismissedExpiry = 6 * time.Hour
	r.d.expireDismissed(context.Background(), start.Add(7*time.Hour))
	if r.holds(expiringPage) {
		t.Fatal("the window is read from the daemon, not fixed at 48h")
	}
}

// A page still waiting on an answer follows the same rule, and its live seat is told.
func TestAWaitingPageExpiresAndItsSeatIsTold(t *testing.T) {
	r := newArtifactRig(t)
	s, _ := r.seat("scientist-evie")
	r.hold(hostedEntry(expiringPage, "Which lane?", s, true))
	start := time.Now().UTC()
	dismissAt(t, r.d, expiringPage, start)

	r.d.expireDismissed(context.Background(), start.Add(49*time.Hour))
	if r.holds(expiringPage) {
		t.Fatal("a waiting page expires like any other")
	}
	var told []string
	for _, each := range r.d.timers.snapshot() {
		if each.Answer == "expired-"+expiringPage {
			told = append(told, each.Prompt)
		}
	}
	if len(told) != 1 || !strings.Contains(told[0], "Which lane?") || !strings.Contains(told[0], "expired") || !strings.Contains(told[0], "48h") {
		t.Fatalf("the seat should be told once, with the page and the window: %q", told)
	}
}

// A page whose seat ended has nobody to tell, and a page not waiting tells nobody.
func TestAPageWithNoWaitingSeatTellsNobody(t *testing.T) {
	r := newArtifactRig(t)
	s, _ := r.seat("scientist-evie")
	r.hold(hostedEntry(expiringPage, "Ended", nil, true), hostedEntry(keptPage, "Idle", s, false))
	start := time.Now().UTC()
	dismissAt(t, r.d, expiringPage, start)
	dismissAt(t, r.d, keptPage, start)
	r.d.expireDismissed(context.Background(), start.Add(49*time.Hour))
	if r.holds(expiringPage) || r.holds(keptPage) {
		t.Fatal("both expire")
	}
	for _, each := range r.d.timers.snapshot() {
		if strings.HasPrefix(each.Answer, "expired-") {
			t.Fatalf("nobody was waiting, yet %q was typed", each.Prompt)
		}
	}
}

// A published page on the pages host is removed with its dismissal, a pinned one stays,
// and a second sweep finds nothing left to do.
func TestADismissedPublishedPageExpiresOnThePagesHost(t *testing.T) {
	r, pages := pagesRig(t)
	pages.mu.Lock()
	pages.pages[expiringPage] = map[string]string{"index.html": "<p>x</p>"}
	pages.pages[keptPage] = map[string]string{"index.html": "<p>y</p>"}
	pages.titles[expiringPage], pages.titles[keptPage] = "Old", "Pinned"
	pages.pinned[keptPage] = true
	pages.mu.Unlock()
	start := time.Now().UTC()
	dismissAt(t, r.d, expiringPage, start)
	dismissAt(t, r.d, keptPage, start)

	r.d.expireDismissed(context.Background(), start.Add(49*time.Hour))
	pages.mu.Lock()
	_, oldHeld := pages.pages[expiringPage]
	_, pinnedHeld := pages.pages[keptPage]
	pages.mu.Unlock()
	if oldHeld || !pinnedHeld {
		t.Fatalf("the dismissed page goes and the pinned one stays: old held %v, pinned held %v", oldHeld, pinnedHeld)
	}
}
