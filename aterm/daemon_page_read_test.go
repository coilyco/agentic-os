package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func exitSeat(t *testing.T, s *ptySession) {
	t.Helper()
	s.end()
	select {
	case <-s.forgotten:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s never ended", s.name)
	}
}

// answered hosts a page as publisher and leaves one answer on it.
func answered(t *testing.T, r *artifactRig, publisher *ptySession, cwd string, standing bool) string {
	t.Helper()
	page := r.host(publisher, cwd, "<p>which?</p>", standing)
	if _, err := r.d.storeWrite(page, "pick", rawJSON(`"b"`), nil, byPerson, nil); err != nil {
		t.Fatal(err)
	}
	return page
}

func wantRead(t *testing.T, r *artifactRig, s *ptySession, page string) {
	t.Helper()
	reply, err := r.call(s, frame{Type: "page_store_read", PageID: page})
	if err != nil || len(reply.Entries) != 1 || string(reply.Entries[0].Value) != `"b"` {
		t.Fatalf("%s (%s) should read the answer: %+v, %v", s.name, s.role, reply, err)
	}
}

func wantRefused(t *testing.T, r *artifactRig, s *ptySession, page string) {
	t.Helper()
	reply, err := r.call(s, frame{Type: "page_store_read", PageID: page})
	if err == nil || reply.Reason != reasonArtifactOwned || len(reply.Entries) != 0 {
		t.Fatalf("%s (%s) must be refused: %+v, %v", s.name, s.role, reply, err)
	}
}

func TestAPagesAnswersAreReadByItsRoleAndTheDirectorBeforeAndAfterItsSeatEnds(t *testing.T) {
	for _, standing := range []bool{false, true} {
		t.Run(fmt.Sprintf("standing=%t", standing), func(t *testing.T) {
			r := durableRig(t)
			publisher, cwd := r.seatAs("scientist-evie", "scientist")
			peer, _ := r.seatAs("scientist-ada", "scientist")
			director, _ := r.seatAs("prod-director-gem", directorRole)
			other, otherCwd := r.seatAs("game-dev-pip", "game-dev")
			page := answered(t, r, publisher, cwd, standing)
			for _, s := range []*ptySession{publisher, peer, director} {
				wantRead(t, r, s, page)
			}
			wantRefused(t, r, other, page)
			// Reading is all a second seat gains while the publisher lives.
			if reply, err := r.call(peer, frame{Type: "page_store_write", PageID: page, Key: "k", Value: rawJSON(`1`)}); err == nil || reply.Reason != reasonArtifactOwned {
				t.Fatalf("a same-role seat must not write a live seat's page: %+v, %v", reply, err)
			}

			exitSeat(t, publisher)
			wantRead(t, r, peer, page)
			wantRead(t, r, director, page)
			wantRefused(t, r, other, page)

			// Taking an ended page over must not take its answers with it.
			path := filepath.Join(otherCwd, "mine.html")
			if err := os.WriteFile(path, []byte("<p>mine now</p>"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := r.call(other, frame{Type: "page_host", Title: "Mine", Path: path, PageID: page}); err != nil {
				t.Fatalf("an ended page may still be replaced: %v", err)
			}
			wantRefused(t, r, other, page)
			wantRead(t, r, peer, page)
		})
	}
}

func TestASeatCannotReadAStoreAsAClient(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	page := r.host(s, cwd, "<p>x</p>", false)
	r.d.processes = func() ([]processEntry, error) {
		return []processEntry{{PID: s.pid, PPID: 1}, {PID: os.Getpid(), PPID: s.pid}}, nil
	}
	inside := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, inside, "welcome")
	reply, err := inside.request(frame{Type: "page_store_get", ArtifactID: page})
	if err == nil || reply.Reason != reasonSessionDescendant {
		t.Fatalf("a get from inside a session = %+v, %v, want %s", reply, err, reasonSessionDescendant)
	}
}

func TestARestartKeepsAHostedPageOfAGoneSeatAndNamesItsRole(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	page := answered(t, r, s, cwd, false)
	// What an older daemon wrote names no role.
	file := r.d.artifactFile(page)
	var kept map[string]any
	raw, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(raw, &kept)
	}
	if err != nil {
		t.Fatal(err)
	}
	delete(kept, "role")
	raw, _ = json.Marshal(kept)
	ledger := t.TempDir()
	record, _ := json.Marshal(ledgerEntry{Format: ledgerFormat, Name: s.name, Role: "scientist"})
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ledger, s.name+".json"), record, 0o600); err != nil {
		t.Fatal(err)
	}

	d := newDaemon(func(string, ...any) {})
	d.artifactDir, d.ledgerDir = r.d.artifactDir, ledger
	if err := d.setHostKind(hostDurable); err != nil {
		t.Fatal(err)
	}
	d.restoreArtifacts()
	got := d.apps.artifacts[page]
	if got == nil || !got.SeatEnded || got.Role != "scientist" || got.StoreRev != 1 {
		t.Fatalf("a non-standing hosted page comes back ended with its role: %+v", got)
	}
	if _, _, err := d.readStore(page, "scientist", nil); err != nil {
		t.Fatalf("its role reads it: %v", err)
	}
	if _, _, err := d.readStore(page, "game-dev", nil); reasonFor(err) != reasonArtifactOwned {
		t.Fatalf("another role is refused: %v", err)
	}
}

func TestEndedPagesPastTheCapDropTheUnansweredAndOldestFirst(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	d.apps.artifacts = map[string]*artifactEntry{}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	add := func(id string, rev int64, age int, standing bool) {
		d.apps.artifacts[id] = &artifactEntry{artifactView: artifactView{ID: id, Origin: originTreehouse, SeatEnded: true,
			Standing: standing, StoreRev: rev, EndedAt: pageStamp(start.Add(time.Duration(age) * time.Second))}}
	}
	add("answered-old", 1, 0, false)
	add("standing-old", 0, 0, true)
	for i := range maxEndedPages {
		add("empty-"+strconv.Itoa(i), 0, i+1, false)
	}
	d.apps.mu.Lock()
	d.trimEndedPagesLocked()
	d.apps.mu.Unlock()
	if d.apps.artifacts["empty-0"] != nil {
		t.Fatal("the oldest unanswered page goes first")
	}
	for _, id := range []string{"answered-old", "standing-old", "empty-1"} {
		if d.apps.artifacts[id] == nil {
			t.Fatalf("%s should stay", id)
		}
	}
}

// hostOnMesh publishes and answers a page from a seat on h.
func hostOnMesh(t *testing.T, h *meshHost, token string) string {
	t.Helper()
	scratch := filepath.Join("/tmp", "claude-"+strconv.Itoa(os.Getuid()))
	if err := os.MkdirAll(scratch, 0o700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(scratch, "aterm-page-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "p.html")
	if err := os.WriteFile(path, []byte("<p>which?</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	hosted, err := h.client(t).c.request(frame{Type: "page_host", ID: randomID(4), Token: token, Title: "Which", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.d.storeWrite(hosted.PageID, "pick", rawJSON(`"b"`), nil, byPerson, nil); err != nil {
		t.Fatal(err)
	}
	return hosted.PageID
}

func TestMeshReadsAPagesAnswersByRole(t *testing.T) {
	// Made before the daemons, so it outlives the seats' last page writes.
	artifacts := t.TempDir()
	mac, pod := linkedPair(t)
	pod.d.artifactDir = artifacts
	if err := pod.d.setHostKind(hostDurable); err != nil {
		t.Fatal(err)
	}
	publisher, _ := pod.seatOn(t, "eng-platform-ada", "eng-platform", "Ada")
	peer, _ := mac.seatOn(t, "eng-platform-bo", "eng-platform", "Bo")
	director, _ := mac.seatOn(t, "prod-director-gem", directorRole, "Gem")
	other, _ := mac.seatOn(t, "game-dev-pip", "game-dev", "Pip")
	page := hostOnMesh(t, pod, publisher)

	read := func(token, ref string) (frame, error) {
		return mac.client(t).c.request(frame{Type: "page_store_read", ID: randomID(4), Token: token, PageID: ref})
	}
	// The Mac keeps no pages of its own and still reads the pod's, by id or name.
	for _, ref := range []string{page, page + "@pod"} {
		for _, token := range []string{peer, director} {
			reply, err := read(token, ref)
			if err != nil || reply.ArtifactID != page || len(reply.Entries) != 1 || string(reply.Entries[0].Value) != `"b"` {
				t.Fatalf("%s should read across hosts: %+v, %v", ref, reply, err)
			}
		}
		reply, err := read(other, ref)
		if err == nil || reply.Reason != reasonArtifactOwned || len(reply.Entries) != 0 || !strings.Contains(err.Error(), "pod") {
			t.Fatalf("another role over the mesh must be refused by the pod: %+v, %v", reply, err)
		}
	}
	if reply, err := read(peer, "pg_aaaaaaaaaaaaaaaaaaaa"); err == nil || reply.Reason == reasonArtifactOwned {
		t.Fatalf("a page no host keeps: %+v, %v", reply, err)
	}
	if _, err := read(peer, page+"@elsewhere"); err == nil || !strings.Contains(err.Error(), "Linked hosts: pod") {
		t.Fatalf("an unlinked host: %v", err)
	}
}

// The CLI and MCP tools share hostPage and pageStoreCall, which check the welcome.
func TestTheClientReadsAnEndedSeatsAnswersAsAnotherSeatOfItsRole(t *testing.T) {
	testDaemon(t)
	person := dialTest(t)
	seat := func(name, role, identity string) (string, *testClient) {
		c := dialTest(t)
		c.spawn(name, role, identity, `echo TOKEN=$ATERM_SESSION_TOKEN; printf 'READY\033[?2004h\n'; cat`)
		token := c.token()
		c.until("READY")
		return token, c
	}
	publisher, _ := seat("eng-platform-ada", "eng-platform", "Ada")
	peer, _ := seat("eng-platform-bo", "eng-platform", "Bo")
	other, _ := seat("game-dev-pip", "game-dev", "Pip")

	// On a host that keeps no page a read still reaches the daemon, which says why not.
	t.Setenv(sessionTokenEnv, peer)
	if _, err := pageStoreCall(frame{Type: "page_store_read", PageID: "pg_aaaaaaaaaaaaaaaaaaaa"}); reasonFor(err) != reasonNotDurable {
		t.Fatalf("a personal host with no mesh: %v", err)
	}
	if _, err := person.c.request(frame{Type: "host_kind", ID: randomID(4), HostKind: string(hostDurable)}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("/tmp", "claude-"+strconv.Itoa(os.Getuid()), "aterm-cli-"+randomID(6)+".html")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("<p>which?</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
	t.Setenv(sessionTokenEnv, publisher)
	hosted, err := hostPage("Which", path, "", "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := person.c.request(frame{Type: "page_store_put", ID: randomID(4), ArtifactID: hosted.PageID, Key: "pick", Value: rawJSON(`"b"`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := person.c.request(frame{Type: "close", ID: randomID(4), Target: "eng-platform-ada", Force: true}); err != nil {
		t.Fatal(err)
	}

	read := func(token string) (frame, error) {
		t.Setenv(sessionTokenEnv, token)
		return pageStoreCall(frame{Type: "page_store_read", PageID: hosted.PageID})
	}
	if reply, err := read(peer); err != nil || len(reply.Entries) != 1 || string(reply.Entries[0].Value) != `"b"` {
		t.Fatalf("its role reads after the publisher closed: %+v, %v", reply, err)
	}
	if reply, err := read(other); reasonFor(err) != reasonArtifactOwned || len(reply.Entries) != 0 {
		t.Fatalf("another role is refused: %+v, %v", reply, err)
	}
}

// COI-5636: a page a linked host keeps is removed there once its hosting seat ended.
func TestMeshRemovesAPageOnlyOnceItsHostingSeatEnded(t *testing.T) {
	artifacts := t.TempDir()
	mac, pod := linkedPair(t)
	pod.d.artifactDir = artifacts
	if err := pod.d.setHostKind(hostDurable); err != nil {
		t.Fatal(err)
	}
	publisher, _ := pod.seatOn(t, "eng-platform-ada", "eng-platform", "Ada")
	peer, _ := mac.seatOn(t, "eng-platform-bo", "eng-platform", "Bo")
	page := hostOnMesh(t, pod, publisher)

	remove := func(ref string) (frame, error) {
		return mac.client(t).c.request(frame{Type: "page_remove", ID: randomID(4), Token: peer, PageID: ref})
	}
	if reply, err := remove(page); err == nil || reply.Reason != reasonArtifactOwned || !strings.Contains(err.Error(), "eng-platform-ada") {
		t.Fatalf("its hosting seat is live: %+v, %v", reply, err)
	}
	if _, err := mac.client(t).c.request(frame{Type: "close", ID: randomID(4), Target: "eng-platform-ada@pod", Force: true}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	reply, err := remove(page)
	for err != nil && reply.Reason == reasonArtifactOwned && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		reply, err = remove(page)
	}
	if err != nil || reply.Type != "page_removed" || reply.PageID != page {
		t.Fatalf("once it ended = %+v, %v", reply, err)
	}
	if !pod.d.wasRemoved(page) {
		t.Fatal("the pod should keep that the page was removed")
	}
	if reply, err := remove(page + "@pod"); err == nil || reply.Reason == reasonArtifactOwned {
		t.Fatalf("a page nobody keeps: %+v, %v", reply, err)
	}
}
