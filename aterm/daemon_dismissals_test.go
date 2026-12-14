package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

// dismissalsClient is a person's client on the sessions channel, past its replayed set.
func dismissalsClient(t *testing.T, d *daemon) (*conn, []pageDismissal) {
	t.Helper()
	c := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	if !slices.Contains(nextFrame(t, c, "welcome").Features, pageDismissalsFeature) {
		t.Fatalf("the welcome should offer %q", pageDismissalsFeature)
	}
	if _, err := c.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	return c, *nextFrame(t, c, "page_dismissals").Dismissals
}

func decisions(set []pageDismissal) map[string]bool {
	out := map[string]bool{}
	for _, each := range set {
		out[each.PageID] = each.Dismissed
	}
	return out
}

// COI-4804: a page dismissed on one client is gone on another, and a restore likewise.
func TestADismissalOnOneClientReachesEveryOther(t *testing.T) {
	d, _ := wsDaemon(t)
	phone, start := dismissalsClient(t, d)
	desktop, _ := dismissalsClient(t, d)
	if len(start) != 0 {
		t.Fatalf("a fresh daemon replays nothing dismissed: %+v", start)
	}
	reply, err := desktop.request(frame{Type: "page_dismiss", PageID: "pg_pfq6zktnm5525pecjf43"})
	if err != nil || reply.Dismissals == nil || !decisions(*reply.Dismissals)["pg_pfq6zktnm5525pecjf43"] {
		t.Fatalf("page_dismiss = %+v, %v", reply, err)
	}
	if got := *nextFrame(t, phone, "page_dismissals").Dismissals; !decisions(got)["pg_pfq6zktnm5525pecjf43"] || got[0].At.IsZero() {
		t.Fatalf("the other client hears it with its time: %+v", got)
	}
	restored, err := phone.request(frame{Type: "page_dismiss", PageID: "pg_pfq6zktnm5525pecjf43", Dismissed: no()})
	if err != nil || restored.Dismissals == nil || decisions(*restored.Dismissals)["pg_pfq6zktnm5525pecjf43"] {
		t.Fatalf("a restore = %+v, %v", restored, err)
	}
	_, replayed := dismissalsClient(t, d)
	if dismissed, kept := decisions(replayed)["pg_pfq6zktnm5525pecjf43"]; !kept || dismissed {
		t.Fatalf("a late subscriber is replayed the restore too: %+v", replayed)
	}
}

// The later decision wins, so a restore survives a device that still holds the older
// dismissal, and a clock running ahead cannot pin a page forever.
func TestAMergeKeepsTheLaterDecision(t *testing.T) {
	d, _ := wsDaemon(t)
	c, _ := dismissalsClient(t, d)
	if _, err := c.request(frame{Type: "page_dismiss", PageID: "one", Dismissed: no()}); err != nil {
		t.Fatal(err)
	}
	past, ahead := time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour)
	reply, err := c.request(frame{Type: "page_dismissals_merge", Dismissals: &[]pageDismissal{
		{PageID: "one", At: past, Dismissed: true},
		{PageID: "two", At: past, Dismissed: true},
		{PageID: "three", At: ahead, Dismissed: true},
		{PageID: "bad id", At: past, Dismissed: true},
		{PageID: "timeless", Dismissed: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	got := decisions(*reply.Dismissals)
	if len(got) != 3 || got["one"] || !got["two"] || !got["three"] {
		t.Fatalf("merge = %+v", got)
	}
	for _, each := range *reply.Dismissals {
		if each.At.After(time.Now()) {
			t.Fatalf("a time ahead of this clock is read as now: %+v", each)
		}
	}
	if after, err := c.request(frame{Type: "page_dismiss", PageID: "three", Dismissed: no()}); err != nil || decisions(*after.Dismissals)["three"] {
		t.Fatalf("a later restore beats it: %+v, %v", after, err)
	}
}

func TestDismissalsSurviveARestartAndAreBounded(t *testing.T) {
	path := filepath.Join(t.TempDir(), pageDismissalsFile)
	var store dismissalStore
	if err := store.load(path); err != nil {
		t.Fatalf("a missing file is an empty set: %v", err)
	}
	start := time.Now().UTC().Add(-time.Hour)
	for i := range maxPageDismissals + 1 {
		if _, _, err := store.apply(decide("page-"+strconv.Itoa(i), true, start.Add(time.Duration(i)*time.Millisecond))); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the set is kept 0600: %v, %v", info, err)
	}
	var restarted dismissalStore
	if err := restarted.load(path); err != nil {
		t.Fatal(err)
	}
	got := restarted.snapshot()
	if len(got) != maxPageDismissals || got[0].PageID != "page-1" || !got[0].Dismissed {
		t.Fatalf("a restart reads back the newest %d: %d, first %+v", maxPageDismissals, len(got), got[0])
	}
	_ = os.WriteFile(path, []byte(`{"format":"other"}`), 0o600)
	if err := restarted.load(path); err == nil || len(restarted.snapshot()) != 0 {
		t.Fatal("a file in another format starts empty and says so")
	}
}

func TestADismissalIsJudgedAsTypingIs(t *testing.T) {
	d, _ := wsDaemon(t)
	device := pipeClient(t, d, peerStanding{web: true, remote: true})
	nextFrame(t, device, "welcome")
	if reply, err := device.request(frame{Type: "page_dismiss", PageID: "one"}); err == nil || reply.Reason != reasonPasskeyRequired {
		t.Fatalf("a locked device's dismiss = %+v, %v, want %s", reply, err, reasonPasskeyRequired)
	}
	wsSession(t, d, true)
	inside := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, inside, "welcome")
	if reply, err := inside.request(frame{Type: "page_dismiss", PageID: "one"}); err == nil || reply.Reason != reasonSessionDescendant {
		t.Fatalf("a process inside a seat = %+v, %v, want %s", reply, err, reasonSessionDescendant)
	}
	if got := d.dismissals.snapshot(); len(got) != 0 {
		t.Fatalf("a refused dismiss changes nothing: %+v", got)
	}
}

// A page a person dismissed comes back when its seat asks for them again.
func TestAPageThatStartsWaitingAgainIsRestored(t *testing.T) {
	r := newArtifactRig(t)
	seat, cwd := r.seat("scientist-evie")
	added, err := r.add(seat, cwd, "<p>one</p>", true)
	if err != nil {
		t.Fatal(err)
	}
	id := added.ArtifactID
	if _, _, err := r.d.dismissals.apply(decide(id, true, time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	quiet, waiting := false, true
	for _, want := range []*bool{&quiet, &waiting} {
		if _, err := r.call(seat, frame{Type: "artifact_waiting", ArtifactID: id, Waiting: want}); err != nil {
			t.Fatal(err)
		}
		if got := decisions(r.d.dismissals.snapshot())[id]; got != !*want {
			t.Fatalf("waiting %v leaves dismissed %v", *want, got)
		}
	}
}

// COI-4804: a client sorts by these and drops an ended seat's page by the second.
func TestAPageCarriesWhenItWasReplacedAndWhenItsSeatEnded(t *testing.T) {
	r := newArtifactRig(t)
	seat, cwd := r.seat("scientist-evie")
	stamp := func(value string) time.Time {
		t.Helper()
		at, err := time.Parse(time.RFC3339Nano, value)
		if err != nil || at.Location() != time.UTC {
			t.Fatalf("not an RFC3339 UTC time: %q, %v", value, err)
		}
		return at
	}
	added, err := r.add(seat, cwd, "<p>one</p>", true)
	if err != nil {
		t.Fatal(err)
	}
	view := func() artifactView {
		r.d.apps.mu.Lock()
		defer r.d.apps.mu.Unlock()
		return r.d.apps.artifacts[added.ArtifactID].artifactView
	}
	first := stamp(view().UpdatedAt)
	if view().EndedAt != "" {
		t.Fatalf("a live seat's page has not ended: %+v", view())
	}
	time.Sleep(time.Millisecond)
	if _, err := r.add(seat, cwd, "<p>two</p>", true); err != nil {
		t.Fatal(err)
	}
	if second := stamp(view().UpdatedAt); !second.After(first) {
		t.Fatalf("a replace moves updated_at: %v then %v", first, second)
	}
	r.d.endArtifacts(seat)
	if got := view(); !got.SeatEnded || stamp(got.EndedAt).Before(first) {
		t.Fatalf("an ended seat's page says when: %+v", got)
	}
}
