package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// handlePagesToken grants a publish token for a daemon proof, the way accounts does.
func (a *fakeAccounts) handlePagesToken(w http.ResponseWriter, r *http.Request) {
	var req struct{ Cert, Proof string }
	if err := decodeStrict(r, &req); err != nil {
		http.Error(w, `{"error":"bad_request"}`, http.StatusBadRequest)
		return
	}
	if _, ok := provenJkt(req.Cert, req.Proof); !ok {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"token": "publish-token", "scope": "publish", "expires_in": 600})
}

// fakePages is the pages API: it takes only the token accounts granted, and keeps what it
// was sent by page id and file path.
type fakePages struct {
	server *httptest.Server
	mu     sync.Mutex
	pages  map[string]map[string]string
	titles map[string]string
	pinned map[string]bool
	// seats is the Treehouse-Seat header a publish carried, by page.
	seats map[string]string
	share fakeShares
	// dismissed is the account's set, merged later-at-wins like the host. down answers 404.
	dismissed map[string]pageDismissal
	down      bool
}

func newFakePages(t *testing.T) *fakePages {
	p := &fakePages{pages: map[string]map[string]string{}, titles: map[string]string{}, pinned: map[string]bool{}, seats: map[string]string{}}
	p.server = httptest.NewServer(http.HandlerFunc(p.handle))
	t.Cleanup(p.server.Close)
	return p
}

func (p *fakePages) handle(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer publish-token" {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.share.handle(w, r) {
		return
	}
	if r.URL.Path == "/v1/dismissals" {
		p.handleDismissals(w, r)
		return
	}
	id, _ := strings.CutPrefix(r.URL.Path, "/v1/pages/")
	if page, ok := strings.CutSuffix(id, "/pin"); ok {
		if p.pages[page] == nil {
			http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
			return
		}
		p.pinned[page] = r.Method == http.MethodPut
		_ = json.NewEncoder(w).Encode(pageItem{Page: page, Title: p.titles[page], Pinned: p.pinned[page]})
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v1/pages":
		var items []pageItem
		for page, files := range p.pages {
			items = append(items, pageItem{Page: page, Title: p.titles[page], Files: len(files), Pinned: p.pinned[page]})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"pages": items})
	case r.Method == http.MethodDelete:
		if p.pages[id] == nil {
			http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
			return
		}
		delete(p.pages, id)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost || r.Method == http.MethodPut:
		page := "pg_abcdefghijklmnopqrst"
		if r.Method == http.MethodPut {
			if p.pages[id] == nil {
				http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
				return
			}
			page = id
		}
		mr, err := r.MultipartReader()
		if err != nil {
			http.Error(w, `{"error":"bad_request"}`, http.StatusBadRequest)
			return
		}
		files := map[string]string{}
		for {
			part, err := mr.NextPart()
			if err != nil {
				break
			}
			_, params, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
			body, _ := io.ReadAll(part)
			if name, ok := params["filename"]; ok {
				files[name] = string(body)
			} else if params["name"] == "title" {
				p.titles[page] = string(body)
			}
		}
		p.pages[page], p.seats[page] = files, r.Header.Get("Treehouse-Seat")
		chars := 5
		scripted := strings.Contains(files["index.html"], "<script")
		_ = json.NewEncoder(w).Encode(pageItem{Page: page, Title: p.titles[page], Files: len(files), Seat: p.seats[page], TextChars: &chars, ScriptWritten: scripted})
	default:
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
	}
}

// pagesRig is an artifact rig whose daemon publishes to a fake pages API, with a
// certificate from a fake accounts.
func pagesRig(t *testing.T) (*artifactRig, *fakePages) {
	t.Helper()
	r := newArtifactRig(t)
	a := newFakeAccounts(t)
	pages := newFakePages(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	link := &brokerLink{key: key, cert: a.daemonCert(jwkThumbprint(&key.PublicKey), time.Hour), post: accountsPoster(a.server.URL)}
	client, err := newPagesClient(pages.server.URL, link)
	if err != nil {
		t.Fatal(err)
	}
	r.d.pages = client
	return r, pages
}

func TestPublishPageSendsAFileOrADirectoryAsTheDaemon(t *testing.T) {
	r, pages := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")

	single := filepath.Join(cwd, "answer.html")
	if err := os.WriteFile(single, []byte("<h1>one</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply, err := r.call(s, frame{Type: "page_publish", Title: "One", Path: single})
	if err != nil || reply.Type != "page_published" || reply.Page == nil || reply.Page.Page != "pg_abcdefghijklmnopqrst" {
		t.Fatalf("publish a file: %+v %v", reply, err)
	}
	if got := pages.pages["pg_abcdefghijklmnopqrst"]; got["index.html"] != "<h1>one</h1>" || len(got) != 1 {
		t.Fatalf("a single file is sent as index.html: %v", got)
	}
	if pages.seats["pg_abcdefghijklmnopqrst"] != "eng-platform-test" || reply.Page.Seat != "eng-platform-test" {
		t.Fatalf("a publish names its seat to the host: %q, reply %+v", pages.seats["pg_abcdefghijklmnopqrst"], reply.Page)
	}

	dir := filepath.Join(cwd, "site")
	for path, body := range map[string]string{"index.html": "<p>i</p>", "assets/app.js": "1", ".git/HEAD": "x", ".env": "SECRET=1"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reply, err = r.call(s, frame{Type: "page_publish", Title: "Site", Path: dir, PageID: "pg_abcdefghijklmnopqrst"})
	if err != nil || reply.Page.Files != 2 {
		t.Fatalf("replace with a directory: %+v %v", reply, err)
	}
	got := pages.pages["pg_abcdefghijklmnopqrst"]
	if got["assets/app.js"] != "1" || got["index.html"] != "<p>i</p>" || len(got) != 2 {
		t.Fatalf("dot files stay home and paths keep their directories: %v", got)
	}

	listed, err := r.call(s, frame{Type: "page_list"})
	if err != nil || len(listed.Pages) != 1 || listed.Pages[0].Title != "Site" {
		t.Fatalf("list: %+v %v", listed, err)
	}
	if _, err := r.call(s, frame{Type: "page_remove", PageID: "pg_abcdefghijklmnopqrst"}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(pages.pages) != 0 {
		t.Fatalf("remove left %v", pages.pages)
	}
	_, err = r.call(s, frame{Type: "page_remove", PageID: "pg_abcdefghijklmnopqrst"})
	if err == nil || !strings.Contains(err.Error(), "on the host that hosts it") {
		t.Fatalf("a missing page should say where a hosted one is removed: %v", err)
	}
}

// COI-6407: a page the host guesses is written by script says so to its seat.
func TestPublishPageWarnsWhenItsWordsComeFromScript(t *testing.T) {
	r, _ := pagesRig(t)
	s, _ := r.seat("eng-platform-test")
	built, err := r.call(s, frame{Type: "page_publish", Title: "Built", HTML: "<div id=app></div><script>app.innerText='hi'</script>"})
	if err != nil || !strings.Contains(built.Text, "Read aloud may find little to read") {
		t.Fatalf("a script-built page should warn: %+v %v", built, err)
	}
	if line := publishedLine(*built.Page, built.Text); !strings.Contains(line, "words may come from script") {
		t.Fatalf("the CLI line carries the note: %q", line)
	}
	plain, err := r.call(s, frame{Type: "page_publish", Title: "Plain", HTML: "<h1>words</h1>"})
	if err != nil || plain.Text != "" {
		t.Fatalf("a page with words has no note: %+v %v", plain, err)
	}
}

// COI-4677: a seat with no way to write a file sends the page in the call.
func TestPublishPageTakesAnInlinePage(t *testing.T) {
	r, pages := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")
	reply, err := r.call(s, frame{Type: "page_publish", Title: "Inline", HTML: "<h1>no file</h1>"})
	if err != nil || reply.Page == nil {
		t.Fatalf("publish inline: %+v %v", reply, err)
	}
	if got := pages.pages[reply.Page.Page]; got["index.html"] != "<h1>no file</h1>" || len(got) != 1 {
		t.Fatalf("an inline page is sent as index.html: %v", got)
	}

	file := filepath.Join(cwd, "p.html")
	if err := os.WriteFile(file, []byte("<p>f</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		request frame
		reason  string
	}{
		"both":      {frame{Type: "page_publish", Title: "T", Path: file, HTML: "<p>i</p>"}, ""},
		"neither":   {frame{Type: "page_publish", Title: "T"}, ""},
		"too large": {frame{Type: "page_publish", Title: "T", HTML: strings.Repeat("x", maxInlinePage+1)}, reasonTooLarge},
		"a token":   {frame{Type: "page_publish", Title: "T", HTML: "<p>" + s.token + "</p>"}, reasonSecretInPage},
	} {
		if reply, err := r.call(s, c.request); err == nil || reply.Reason != c.reason {
			t.Fatalf("%s: %+v %v", name, reply, err)
		}
	}
}

func TestPublishPageRefusesWhatShouldNotLeaveTheHost(t *testing.T) {
	r, pages := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")
	write := func(name, body string) string {
		path := filepath.Join(cwd, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	outside := filepath.Join(t.TempDir(), "elsewhere.html")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(cwd, "linked")
	write("linked/index.html", "<p>")
	if err := os.Symlink(outside, filepath.Join(linked, "leak.html")); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		path, reason string
	}{
		"outside the roots": {outside, reasonBadPath},
		"a symlink inside":  {linked, reasonBadPath},
		"no index":          {filepath.Dir(write("noindex/other.html", "x")), reasonBadPath},
		"not html":          {write("notes.txt", "x"), reasonBadPath},
		"a session token":   {write("leak/index.html", "token "+s.token), reasonSecretInPage},
		"over the byte cap": {write("big.html", strings.Repeat("a", maxPageBytes+1)), reasonTooLarge},
		"a bad file name":   {filepath.Dir(write("odd/sp ace.html", "x")), reasonBadPath},
	}
	write("odd/index.html", "x")
	for name, c := range cases {
		reply, err := r.call(s, frame{Type: "page_publish", Title: "T", Path: c.path})
		if err == nil || reply.Reason != c.reason {
			t.Errorf("%s: %+v %v, want reason %s", name, reply, err, c.reason)
		}
	}
	if len(pages.pages) != 0 {
		t.Fatalf("a refused page reached the host: %v", pages.pages)
	}
}

func TestPagesNeedAConfiguredHostAndALiveSeat(t *testing.T) {
	r := newArtifactRig(t)
	s, cwd := r.seat("eng-platform-test")
	path := filepath.Join(cwd, "p.html")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if reply, err := r.call(s, frame{Type: "page_publish", Title: "T", Path: path}); err == nil || reply.Reason != reasonNoPages {
		t.Fatalf("no pages host: %+v %v", reply, err)
	}
	c := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}})
	welcome := nextFrame(t, c, "welcome")
	for _, f := range welcome.Features {
		if f == pagesFeature {
			t.Fatal("a daemon with no pages host advertises pages")
		}
	}
	if _, err := c.request(frame{Type: "page_list", Token: "not-a-token"}); err == nil {
		t.Fatal("a request with no live seat's token was answered")
	}
	if _, err := newPagesClient("http://pages.example", nil); err == nil {
		t.Fatal("a plain-http pages host was accepted")
	}
}

// COI-4648, COI-6371: each page has its URL, a coordinator's new page is kept quietly,
// and it pushes only when it needs Kai.
func TestACoordinatorsNewPageIsKeptQuietlyAndPushesOnlyWhenItNeedsKai(t *testing.T) {
	r, _ := pagesRig(t)
	r.d.roster = flaggedRoster(t, "eng-platform")
	link, err := url.Parse("https://client.example/aterm/")
	if err != nil {
		t.Fatal(err)
	}
	r.d.pageLink = link
	brokered := make(chan waitEvent, 8)
	r.d.local().brokerEvent = func(e waitEvent) { brokered <- e }
	worker, workerDir := r.seat("scientist-test")
	boss, bossDir := r.seat("eng-platform-test")
	boss.role = "eng-platform"
	publishAs := func(s *ptySession, cwd, page string, needs bool) frame {
		t.Helper()
		path := filepath.Join(cwd, "answer.html")
		if err := os.WriteFile(path, []byte("<h1>one</h1>"), 0o600); err != nil {
			t.Fatal(err)
		}
		reply, err := r.call(s, frame{Type: "page_publish", Title: "Grading", Path: path, PageID: page, NeedsYou: needs})
		if err != nil || reply.Page == nil {
			t.Fatalf("publish: %+v %v", reply, err)
		}
		return reply
	}
	publish := func(s *ptySession, cwd, page string) frame { return publishAs(s, cwd, page, false) }
	quiet := func(step string) {
		t.Helper()
		select {
		case got := <-brokered:
			t.Fatalf("%s pinged: %+v", step, got)
		case <-time.After(200 * time.Millisecond):
		}
	}

	const want = "https://client.example/aterm/p/pg_abcdefghijklmnopqrst"
	if got := publish(worker, workerDir, "").Page.URL; got != want {
		t.Fatalf("url = %q, want %q", got, want)
	}
	quiet("a worker seat's page")
	publish(boss, bossDir, "pg_abcdefghijklmnopqrst")
	quiet("a replaced page")
	publish(boss, bossDir, "")
	quiet("a coordinator's new page that asks nothing")
	kept, _ := r.d.notifyLog.history()
	if len(kept) != 1 || !kept[0].Quiet || kept[0].Needs || kept[0].Page != "pg_abcdefghijklmnopqrst" {
		t.Fatalf("the quiet page is kept for the Notifications page: %+v", kept)
	}
	time.Sleep(notifyGap + 50*time.Millisecond)
	publishAs(boss, bossDir, "", true)
	select {
	case got := <-brokered:
		if got.Kind != "notify" || got.Title != "Grading" || got.Page != "pg_abcdefghijklmnopqrst" {
			t.Fatalf("event = %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a coordinator's page that needs Kai pinged nobody")
	}
}

// COI-5881: a seat pins a published page through the daemon, which holds the host token.
func TestAPinAndUnpinReachThePagesHostAsTheDaemon(t *testing.T) {
	r, pages := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")
	path := filepath.Join(cwd, "p.html")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	published, err := r.call(s, frame{Type: "page_publish", Title: "Keep", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	id := published.Page.Page
	reply, err := r.call(s, frame{Type: "page_pin", PageID: id})
	if err != nil || reply.Type != "page_pinned" || reply.Page == nil || !reply.Page.Pinned || !pages.pinned[id] {
		t.Fatalf("pin: %+v %v", reply, err)
	}
	if line := pageListLine(*reply.Page); !strings.HasSuffix(line, "  pinned") {
		t.Fatalf("a pinned page lists as pinned: %q", line)
	}
	reply, err = r.call(s, frame{Type: "page_unpin", PageID: id})
	if err != nil || reply.Page.Pinned || pages.pinned[id] {
		t.Fatalf("unpin: %+v %v", reply, err)
	}
	if line := pageListLine(pageItem{Page: id, Updated: "u", Title: "T", Expires: "e"}); !strings.HasSuffix(line, "  expires=e") {
		t.Fatalf("an unpinned page lists its expiry: %q", line)
	}
	if _, err := r.call(s, frame{Type: "page_pin", PageID: "not-a-page"}); err == nil {
		t.Fatal("a malformed page id was sent to the host")
	}
	if _, err := r.call(s, frame{Type: "page_pin", PageID: "pg_aaaaaaaaaaaaaaaaaaaa"}); err == nil {
		t.Fatal("pinning a page the host does not hold should fail")
	}
}

func (p *fakePages) handleDismissals(w http.ResponseWriter, r *http.Request) {
	if p.down {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		return
	}
	var in struct {
		Dismissals []pageDismissal `json:"dismissals"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if p.dismissed == nil {
		p.dismissed = map[string]pageDismissal{}
	}
	for _, each := range in.Dismissals {
		if held, ok := p.dismissed[each.PageID]; !ok || each.At.After(held.At) {
			p.dismissed[each.PageID] = each
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"dismissals": sorted(p.dismissed)})
}
