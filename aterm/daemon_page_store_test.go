package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// durableRig is an artifact rig on a durable host, with notices sent at once.
func durableRig(t *testing.T) *artifactRig {
	t.Helper()
	r := newArtifactRig(t)
	if err := r.d.setHostKind(hostDurable); err != nil {
		t.Fatal(err)
	}
	old := answerNoticeDelay
	answerNoticeDelay = 600 * time.Millisecond
	t.Cleanup(func() { answerNoticeDelay = old })
	return r
}

func (r *artifactRig) host(s *ptySession, cwd, content string, standing bool) string {
	r.t.Helper()
	path := filepath.Join(cwd, "answers.html")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
	reply, err := r.call(s, frame{Type: "page_host", Title: "Pick a date", Path: path, Standing: standing})
	if err != nil || !hostedPageID.MatchString(reply.PageID) {
		r.t.Fatalf("host = %+v, %v, want a pg_ id", reply, err)
	}
	return reply.PageID
}

// person is a client outside every session, as a browser on this host is.
func (r *artifactRig) person() *conn {
	r.t.Helper()
	c := pipeClient(r.t, r.d, peerStanding{pids: []int{os.Getpid()}})
	if !slices.Contains(nextFrame(r.t, c, "welcome").Features, pageStoreFeature) {
		r.t.Fatalf("a durable daemon's welcome should offer %q", pageStoreFeature)
	}
	return c
}

func rawJSON(s string) json.RawMessage { return json.RawMessage(s) }

func TestAPersonsAnswerReachesTheSeatMarkedPersonWithOneNotice(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	page := r.host(s, cwd, "<p>when?</p>", false)
	if f := nextFrame(t, r.watcher, "artifact"); f.Artifact.Origin != originTreehouse || f.Artifact.URL != "" || f.Artifact.ID != page {
		t.Fatalf("a hosted page reaches the watcher as treehouse with no url: %+v", f.Artifact)
	}
	person := r.person()
	put := frame{Type: "page_store_put", ArtifactID: page, Key: "date", Value: rawJSON(`"2026-12-01"`)}
	if reply, err := person.request(put); err != nil || reply.Type != "page_stored" || reply.ArtifactID != page {
		t.Fatalf("a person's put = %+v, %v", reply, err)
	}
	// The second answer skips the pipe, whose round trip under load can outlast the window.
	if _, err := r.d.storeWrite(page, "time", rawJSON(`"10:00"`), nil, byPerson, nil); err != nil {
		t.Fatal(err)
	}
	if changed := nextFrame(t, r.watcher, "page_store_changed"); changed.ArtifactID != page || len(changed.Entries) != 1 || changed.Entries[0].By != byPerson {
		t.Fatalf("watchers hear only the changed entry: %+v", changed)
	}
	reply, err := r.call(s, frame{Type: "page_store_read", PageID: page})
	if err != nil || reply.Rev != 2 || !reply.Full || len(reply.Entries) != 2 {
		t.Fatalf("the seat's read = %+v, %v", reply, err)
	}
	if e := reply.Entries[0]; e.Key != "date" || string(e.Value) != `"2026-12-01"` || e.By != byPerson {
		t.Fatalf("the entry is the person's value: %+v", e)
	}
	var notices []inboxMessage
	waitFor(t, "the answer notice", 5*time.Second, func() bool {
		notices = append(notices, s.inbox.take(false)...)
		return len(notices) > 0
	})
	time.Sleep(3 * answerNoticeDelay)
	notices = append(notices, s.inbox.take(false)...)
	if len(notices) != 1 || !strings.Contains(notices[0].Text, `page `+page+` "Pick a date": date, time changed, rev 2`) {
		t.Fatalf("two writes in the window make one notice naming both keys: %+v", notices)
	}
	if strings.Contains(notices[0].Text, "2026-12-01") {
		t.Fatal("a notice never carries a value")
	}
}

func TestAPutIsRefusedLockedFromALockedDeviceAndFromInsideASession(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	page := r.host(s, cwd, "<p>x</p>", false)
	device := pipeClient(t, r.d, peerStanding{web: true, remote: true})
	nextFrame(t, device, "welcome")
	if reply, err := device.request(frame{Type: "page_store_get", ArtifactID: page}); err == nil || reply.Reason != reasonPasskeyRequired {
		t.Fatalf("a locked device reads nothing: %+v, %v", reply, err)
	}
	reply, err := device.request(frame{Type: "page_store_put", ArtifactID: page, Key: "k", Value: rawJSON(`1`)})
	if err == nil || reply.Reason != reasonPasskeyRequired || reply.ArtifactID != page {
		t.Fatalf("a locked device's put = %+v, %v, want %s echoing the page", reply, err, reasonPasskeyRequired)
	}
	r.d.processes = func() ([]processEntry, error) {
		return []processEntry{{PID: s.pid, PPID: 1}, {PID: os.Getpid(), PPID: s.pid}}, nil
	}
	inside := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, inside, "welcome")
	reply, err = inside.request(frame{Type: "page_store_put", ArtifactID: page, Key: "k", Value: rawJSON(`1`)})
	if err == nil || reply.Reason != reasonSessionDescendant {
		t.Fatalf("a put from inside a session = %+v, %v, want %s", reply, err, reasonSessionDescendant)
	}
}

func TestStoreRefusalsConflictKeySizeRateAndNotDurable(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	page := r.host(s, cwd, "<p>x</p>", false)
	person := r.person()
	put := func(key, value string, ifRev *int64) (frame, error) {
		return person.request(frame{Type: "page_store_put", ArtifactID: page, Key: key, Value: rawJSON(value), IfRev: ifRev})
	}
	zero := int64(0)
	if _, err := put("a", `1`, &zero); err != nil {
		t.Fatalf("if_rev 0 writes a new key: %v", err)
	}
	if reply, err := put("a", `2`, &zero); err == nil || reply.Reason != reasonStoreConflict {
		t.Fatalf("a stale if_rev = %+v, %v, want %s", reply, err, reasonStoreConflict)
	}
	if reply, err := put("no spaces", `1`, nil); err == nil || reply.Reason != reasonBadKey {
		t.Fatalf("a bad key = %+v, %v", reply, err)
	}
	if reply, err := put("big", `"`+strings.Repeat("x", maxStoreValue)+`"`, nil); err == nil || reply.Reason != reasonTooLarge {
		t.Fatalf("a value over 64 KiB = %+v, %v", reply, err)
	}
	// A pipe round trip is slower than 10 a second, so the window is filled directly.
	r.d.apps.mu.Lock()
	store := r.d.storeLocked(page)
	for range maxStoreWrites {
		store.writes = append(store.writes, time.Now())
	}
	r.d.apps.mu.Unlock()
	limited, err := put("n", `1`, nil)
	if err == nil || limited.Reason != reasonRateLimited || limited.RetryAfter < 1 || limited.ArtifactID != page {
		t.Fatalf("past %d writes a second = %+v, want %s with retry_after", maxStoreWrites, limited, reasonRateLimited)
	}
	if reply, err := person.request(frame{Type: "page_store_get", ArtifactID: "pg_aaaaaaaaaaaaaaaaaaaa"}); err == nil || reply.Reason != reasonNoArtifact {
		t.Fatalf("an unknown page = %+v, %v", reply, err)
	}
	if err := r.d.setHostKind(hostPersonal); err != nil {
		t.Fatal(err)
	}
	if reply, err := person.request(frame{Type: "page_store_get", ArtifactID: page}); err == nil || reply.Reason != reasonNotDurable {
		t.Fatalf("a personal host = %+v, %v, want %s", reply, err, reasonNotDurable)
	}
	path := filepath.Join(cwd, "again.html")
	_ = os.WriteFile(path, []byte("<p>y</p>"), 0o600)
	if reply, err := r.call(s, frame{Type: "page_host", Title: "Again", Path: path}); err == nil || reply.Reason != reasonNotDurable {
		t.Fatalf("hosting on a personal host = %+v, %v, want %s", reply, err, reasonNotDurable)
	}
	if slices.Contains(welcomeFeatures(t), pageStoreFeature) {
		t.Fatalf("a personal daemon never offers %q", pageStoreFeature)
	}
}

func TestSinceRevReturnsOnlyLaterChangesWithDeletionsAsNull(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	page := r.host(s, cwd, "<p>x</p>", false)
	for _, w := range []frame{
		{Type: "page_store_write", PageID: page, Key: "a", Value: rawJSON(`1`)},
		{Type: "page_store_write", PageID: page, Key: "b", Value: rawJSON(`2`)},
		{Type: "page_store_write", PageID: page, Key: "a", Value: rawJSON(`null`)},
	} {
		if _, err := r.call(s, w); err != nil {
			t.Fatalf("seat write: %v", err)
		}
	}
	since := int64(1)
	reply, err := r.call(s, frame{Type: "page_store_read", PageID: page, SinceRev: &since})
	if err != nil || reply.Full || len(reply.Entries) != 2 || reply.Entries[1].Key != "a" || string(reply.Entries[1].Value) != "null" || reply.Entries[0].By != bySeat {
		t.Fatalf("since 1 = %+v, %v, want b then a's deletion, marked seat", reply, err)
	}
	reply, _ = r.call(s, frame{Type: "page_store_read", PageID: page})
	if !reply.Full || len(reply.Entries) != 1 || reply.Entries[0].Key != "b" {
		t.Fatalf("a full read leaves deletions out: %+v", reply)
	}
}

func TestAStandingPagesStoreSurvivesARestartAndAClosedPagesIsDeleted(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	standing := r.host(s, cwd, "<p>kept</p>", true)
	plain := r.host(s, cwd, "<p>plain</p>", false)
	for _, page := range []string{standing, plain} {
		if _, err := r.call(s, frame{Type: "page_store_write", PageID: page, Key: "k", Value: rawJSON(`"v"`)}); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(r.d.storeFile(standing)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("a store is kept 0600: %v, %v", info, err)
	}
	if _, err := r.call(s, frame{Type: "artifact_remove", ArtifactID: plain}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(r.d.storeFile(plain)); !os.IsNotExist(err) {
		t.Fatalf("a removed page's store is deleted: %v", err)
	}
	restarted := newDaemon(func(string, ...any) {})
	restarted.artifactDir = r.d.artifactDir
	restarted.restoreArtifacts()
	entry := restarted.apps.artifacts[standing]
	if entry == nil || !entry.SeatEnded || entry.StoreRev != 1 || entry.Origin != originTreehouse {
		t.Fatalf("a standing hosted page comes back ended with its store rev: %+v", entry)
	}
	restarted.apps.mu.Lock()
	got := restarted.storeLocked(standing).Entries["k"]
	restarted.apps.mu.Unlock()
	if string(got.Value) != `"v"` {
		t.Fatalf("its store comes back too: %+v", got)
	}
}

// COI-5059: page_remove reaches a hosted page, with no pages host configured.
func TestPageRemoveDropsAHostedPageForItsSeat(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	other, _ := r.seat("eng-platform-test")
	page := r.host(s, cwd, "<p>kept</p>", true)
	remove := frame{Type: "page_remove", PageID: page}
	if reply, err := r.call(other, remove); err == nil || reply.Reason != reasonArtifactOwned {
		t.Fatalf("another live seat's remove = %+v, %v", reply, err)
	}
	if reply, err := r.call(s, remove); err != nil || reply.Type != "page_removed" || reply.PageID != page {
		t.Fatalf("the hosting seat's remove = %+v, %v", reply, err)
	}
	if _, err := os.Stat(r.d.storeFile(page)); !os.IsNotExist(err) {
		t.Fatalf("its store is deleted: %v", err)
	}
	if reply, err := r.call(s, remove); err == nil || reply.Reason != reasonNoPages {
		t.Fatalf("a page nobody holds = %+v, %v", reply, err)
	}
}

// COI-5636: an old link asks page_find, which says the page was removed.
func TestPageFindSaysAHostedPageWasRemoved(t *testing.T) {
	r := durableRig(t)
	r.d.artifactDir = t.TempDir()
	s, cwd := r.seat("scientist-evie")
	page := r.host(s, cwd, "<p>going</p>", false)
	person := r.person()
	find := func(id string) frame {
		if err := person.write(frame{Type: "page_find", ID: "f", PageID: id}); err != nil {
			t.Fatal(err)
		}
		return nextFrame(t, person, "page_found")
	}
	if got := find(page); !got.Held || got.Gone {
		t.Fatalf("a kept page = %+v", got)
	}
	if reply, err := r.call(s, frame{Type: "page_remove", PageID: page}); err != nil {
		t.Fatalf("remove = %+v, %v", reply, err)
	}
	if got := find(page); got.Held || !got.Gone {
		t.Fatalf("a removed page = %+v", got)
	}
	if got := find("pg_aaaaaaaaaaaaaaaaaaaa"); got.Held || got.Gone {
		t.Fatalf("a page never hosted = %+v", got)
	}
}

// COI-5174: a seat with no way to write a file sends the hosted page in the call.
func TestHostPageTakesAnInlinePage(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	reply, err := r.call(s, frame{Type: "page_host", Title: "Inline", HTML: "<p>i</p>"})
	if err != nil || !hostedPageID.MatchString(reply.PageID) {
		t.Fatalf("host inline = %+v, %v", reply, err)
	}
	if f := nextFrame(t, r.watcher, "artifact"); f.Artifact.HTML != "<p>i</p>" {
		t.Fatalf("the watcher gets the inline page: %+v", f.Artifact)
	}
	file := filepath.Join(cwd, "p.html")
	if err := os.WriteFile(file, []byte("<p>f</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		request frame
		reason  string
	}{
		"both":      {frame{Type: "page_host", Title: "T", Path: file, HTML: "<p>i</p>"}, ""},
		"neither":   {frame{Type: "page_host", Title: "T"}, ""},
		"too large": {frame{Type: "page_host", Title: "T", HTML: strings.Repeat("x", maxArtifactBytes+1)}, reasonTooLarge},
		"a token":   {frame{Type: "page_host", Title: "T", HTML: "<p>" + s.token + "</p>"}, reasonSecretInPage},
	} {
		if reply, err := r.call(s, c.request); err == nil || reply.Reason != c.reason {
			t.Fatalf("%s: %+v %v", name, reply.Reason, err)
		}
	}
}

func TestHostingRefusesATokenAndAPageTooBigForAFrame(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	path := filepath.Join(cwd, "leak.html")
	_ = os.WriteFile(path, []byte("<p>"+s.token+"</p>"), 0o600)
	if reply, err := r.call(s, frame{Type: "page_host", Title: "Leak", Path: path}); err == nil || reply.Reason != reasonSecretInPage {
		t.Fatalf("a page holding a token = %+v, %v, want %s", reply, err, reasonSecretInPage)
	}
	// Under Go's default escaping every < > & is six bytes, so this page encoded past 4 MiB.
	html := strings.Repeat("<a>&</a>", maxArtifactBytes/8)
	big := artifactView{ID: "pg_aaaaaaaaaaaaaaaaaaaa", Origin: originTreehouse, Title: "Big", HTML: html}
	if err := checkArtifactSize(&big); err != nil {
		t.Fatalf("a 2 MiB HTML-heavy page must fit a frame: %v", err)
	}
	encoded, _ := encodeJSON(frame{Type: "artifact", Artifact: &big})
	if len(encoded) > maxFrame {
		t.Fatalf("the frame is %d bytes, over %d", len(encoded), maxFrame)
	}
	quotes := artifactView{HTML: strings.Repeat(`"`, maxArtifactBytes)}
	if err := checkArtifactSize(&quotes); reasonFor(err) != reasonTooLarge {
		t.Fatalf("a page that escapes past a frame is refused %s: %v", reasonTooLarge, err)
	}
}

func TestAnOpaqueOriginIsRefusedByEveryListenerPath(t *testing.T) {
	d, _ := wsDaemon(t)
	handler := d.handler(loopbackPolicy())
	for _, path := range []string{"/", "/ws", gatewayPrefix + "x", reachPath} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7419"+path, nil)
		req.Header.Set("Origin", "null")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code < 400 {
			t.Fatalf("%s from Origin null answered %d, want a refusal", path, rec.Code)
		}
	}
}

// The expected strings are the ones aterm-client/src/lib/page-open.test.ts holds for
// publishedAddress and keptAddress, so a drift on either side breaks a test on that side.
func TestPageAddressMirrorsTheClientsAtClient(t *testing.T) {
	const page, daemon = "pg_aaaaaaaaaaaaaaaaaaaa", "dmn_01HZX3KA4B8N"
	client, err := url.Parse("https://client.example.test/aterm/?code=spent#top")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pageAddress(client, page), "https://client.example.test/aterm/p/"+page; got != want {
		t.Fatalf("under a base path = %q, want %q", got, want)
	}
	root, err := url.Parse("https://client.example.test/")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pageAddress(root, page), "https://client.example.test/p/"+page; got != want {
		t.Fatalf("at the root = %q, want %q", got, want)
	}
	if got := pageAddress(nil, page); got != "" {
		t.Fatalf("no client named, got %q", got)
	}
}

// A page's address names no machine, so a client asks each one, locked or not (COI-5509).
func TestAMachineSaysWhetherItKeepsAPageEvenToALockedDevice(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	page := r.host(s, cwd, "<p>x</p>", false)
	device := pipeClient(t, r.d, peerStanding{web: true, remote: true})
	nextFrame(t, device, "welcome")
	found, err := device.request(frame{Type: "page_find", PageID: page})
	if err != nil || found.Type != "page_found" || !found.Held || found.PageID != page {
		t.Fatalf("a kept page = %+v, %v", found, err)
	}
	gone, err := device.request(frame{Type: "page_find", PageID: "pg_bbbbbbbbbbbbbbbbbbbb"})
	if err != nil || gone.Held {
		t.Fatalf("an unknown page = %+v, %v", gone, err)
	}
	if _, err := device.request(frame{Type: "page_find", PageID: "../etc"}); err == nil {
		t.Fatal("a malformed id was answered")
	}
	// The exception is only this frame: the page itself stays shut to a locked device.
	if reply, err := device.request(frame{Type: "page_store_get", ArtifactID: page}); err == nil {
		t.Fatalf("a locked device read the page's store: %+v", reply)
	}
}

func TestAHostedPageReturnsTheAddressThatOpensItOnTheAccountRoute(t *testing.T) {
	const daemon = "dmn_01HZX3KA4B8N"
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	path := filepath.Join(cwd, "answers.html")
	if err := os.WriteFile(path, []byte("<p>when?</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	host := func() frame {
		t.Helper()
		reply, err := r.call(s, frame{Type: "page_host", Title: "Pick a date", Path: path})
		if err != nil || reply.Type != "page_hosted" {
			t.Fatalf("host = %+v, %v", reply, err)
		}
		return reply
	}
	if got := host().URL; got != "" {
		t.Fatalf("no client and no Treehouse identity, url = %q", got)
	}
	client, err := url.Parse("https://client.example.test/aterm/")
	if err != nil {
		t.Fatal(err)
	}
	r.d.pageLink = client
	if got := host().URL; got != "" {
		t.Fatalf("a client but no Treehouse identity, url = %q", got)
	}
	r.d.treehouse.Store(&brokerLink{identity: daemonIdentity{ID: daemon}})
	reply := host()
	if want := "https://client.example.test/aterm/p/" + reply.PageID; reply.URL != want {
		t.Fatalf("url = %q, want %q", reply.URL, want)
	}
	if line := hostedLine(reply); !strings.HasSuffix(line, "\n"+reply.URL) || !strings.HasPrefix(line, "hosted "+reply.PageID+", shown to ") {
		t.Fatalf("line = %q", line)
	}
}

func TestAPagesOwnPathServesTheClient(t *testing.T) {
	d := &daemon{clientFS: fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<title>shell</title>")}}}
	for path, want := range map[string]int{
		"/p/pg_aaaaaaaaaaaaaaaaaaaa":         200,
		"/p/pg_aaaaaaaaaaaaaaaaaaaa/a-title": 200,
		"/p/pg_short":                        404,
		"/p/":                                404,
	} {
		w := httptest.NewRecorder()
		d.serveClient(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want || (want == 200 && w.Body.String() != "<title>shell</title>") {
			t.Fatalf("%s answered %d %q, want %d", path, w.Code, w.Body.String(), want)
		}
	}
}
