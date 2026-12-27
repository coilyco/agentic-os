package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"
	"time"
)

const (
	syncedPage   = "pg_pfq6zktnm5525pecjf43"
	otherPage    = "pg_aaaaaaaaaaaaaaaaaaaa"
	artifactPage = "art_local1"
)

// syncRig is a daemon whose pages client talks to a fake pages host.
func syncRig(t *testing.T) (*daemon, *fakePages) {
	t.Helper()
	d, _ := wsDaemon(t)
	a := newFakeAccounts(t)
	pages := newFakePages(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	link := &brokerLink{key: key, cert: a.daemonCert(jwkThumbprint(&key.PublicKey), time.Hour), post: accountsPoster(a.server.URL)}
	if d.pages, err = newPagesClient(pages.server.URL, link); err != nil {
		t.Fatal(err)
	}
	return d, pages
}

// COI-4822: a pages host page dismissed on one daemon reaches the account's others.
func TestADismissalReachesAnotherDaemonOfTheAccount(t *testing.T) {
	one, pages := syncRig(t)
	if _, _, err := one.dismissals.apply(decide(syncedPage, true, time.Now().Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}
	one.syncDismissals(context.Background())

	two, _ := syncRig(t)
	two.pages = one.pages
	phone, _ := dismissalsClient(t, two)
	two.syncDismissals(context.Background())
	if got := *nextFrame(t, phone, "page_dismissals").Dismissals; !decisions(got)[syncedPage] {
		t.Fatalf("the second daemon's client hears %+v", got)
	}
	if !decisions(two.dismissals.snapshot())[syncedPage] || len(pages.dismissed) != 1 {
		t.Fatalf("local %+v, host %+v", two.dismissals.snapshot(), pages.dismissed)
	}
}

// An artifact exists on one daemon only, so its decision never leaves.
func TestAnArtifactDismissalStaysOnItsDaemon(t *testing.T) {
	d, pages := syncRig(t)
	for _, id := range []string{artifactPage, syncedPage} {
		if _, _, err := d.dismissals.apply(decide(id, true, time.Now().Add(-time.Minute))); err != nil {
			t.Fatal(err)
		}
	}
	d.syncDismissals(context.Background())
	if _, sent := pages.dismissed[artifactPage]; sent || len(pages.dismissed) != 1 {
		t.Fatalf("the host holds %+v", pages.dismissed)
	}
}

// The later decision wins both ways, so a restore elsewhere brings the page back here.
func TestARestoreOnTheHostBringsThePageBackHere(t *testing.T) {
	d, pages := syncRig(t)
	if _, _, err := d.dismissals.apply(decide(syncedPage, true, time.Now().Add(-time.Hour))); err != nil {
		t.Fatal(err)
	}
	pages.dismissed = map[string]pageDismissal{syncedPage: {PageID: syncedPage, At: time.Now().Add(-time.Minute), Dismissed: false}}
	d.syncDismissals(context.Background())
	if got := decisions(d.dismissals.snapshot()); got[syncedPage] {
		t.Fatalf("the later restore lost: %+v", got)
	}
}

// A host without the route leaves the set alone, and the next run recovers.
func TestAHostWithoutTheRouteLeavesTheLocalSetAndRecovers(t *testing.T) {
	d, pages := syncRig(t)
	if _, _, err := d.dismissals.apply(decide(otherPage, true, time.Now().Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}
	pages.down = true
	d.syncDismissals(context.Background())
	if !d.dismissSyncDown || !decisions(d.dismissals.snapshot())[otherPage] || len(pages.dismissed) != 0 {
		t.Fatalf("down %v, local %+v, host %+v", d.dismissSyncDown, d.dismissals.snapshot(), pages.dismissed)
	}
	pages.down = false
	d.syncDismissals(context.Background())
	if d.dismissSyncDown || !decisions(sorted(pages.dismissed))[otherPage] {
		t.Fatalf("it did not recover: down %v, host %+v", d.dismissSyncDown, pages.dismissed)
	}
}

func TestADaemonWithNoPagesHostSyncsNothingAndKicksSafely(t *testing.T) {
	d, _ := wsDaemon(t)
	d.syncDismissals(context.Background())
	d.kickDismissals()
}

// A local decision kicks the loop, so another host hears it in seconds, not minutes.
func TestALocalDismissalKicksTheSync(t *testing.T) {
	d, _ := wsDaemon(t)
	d.dismissKick = make(chan struct{}, 1)
	c, _ := dismissalsClient(t, d)
	if _, err := c.request(frame{Type: "page_dismiss", PageID: syncedPage}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-d.dismissKick:
	case <-time.After(time.Second):
		t.Fatal("a person's dismissal did not kick the sync")
	}
}

func TestOnlyPagesHostIdsAreSentToTheAccount(t *testing.T) {
	at := time.Now()
	got := pagesHostDismissals([]pageDismissal{{PageID: artifactPage, At: at}, {PageID: syncedPage, At: at}, {PageID: "pg", At: at}})
	if len(got) != 1 || got[0].PageID != syncedPage {
		t.Fatalf("kept %+v", got)
	}
}

// The loop syncs once at start, without waiting for a tick, and ends when done closes.
func TestTheSyncLoopRunsAtStartAndStopsWhenDone(t *testing.T) {
	d, pages := syncRig(t)
	if _, _, err := d.dismissals.apply(decide(syncedPage, true, time.Now().Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}
	done, ended := make(chan struct{}), make(chan struct{})
	go func() {
		d.watchDismissals(done, time.Hour)
		close(ended)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		pages.mu.Lock()
		held := len(pages.dismissed)
		pages.mu.Unlock()
		if held == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the loop did not sync at start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(done)
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the loop did not stop when done closed")
	}
}
