package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeShares is the share-request half of the fake pages API. The caller holds the lock.
type fakeShares struct {
	asked     []map[string]string
	items     []shareItem
	ended     []string
	withdrawn []string
}

func (f *fakeShares) handle(w http.ResponseWriter, r *http.Request) bool {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/share-request"):
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		body["page"] = strings.TrimSuffix(strings.TrimPrefix(path, "/v1/pages/"), "/share-request")
		f.asked = append(f.asked, body)
		item := shareItem{ID: "rq_aaaaaaaaaaaaaaaaaaaa", Page: body["page"], Digest: body["digest"], Expires: body["expires"], State: "pending"}
		f.items = append(f.items, item)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(item)
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/share-requests"):
		_ = json.NewEncoder(w).Encode(map[string]any{"requests": f.items})
	case r.Method == http.MethodDelete && strings.Contains(path, "/public/"):
		f.ended = append(f.ended, path[strings.LastIndex(path, "/")+1:])
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/v1/share-requests/"):
		f.withdrawn = append(f.withdrawn, strings.TrimPrefix(path, "/v1/share-requests/"))
		_ = json.NewEncoder(w).Encode(shareItem{State: "withdrawn"})
	default:
		return false
	}
	return true
}

func TestPageDigestOrdersByPathComponentLikeTheServer(t *testing.T) {
	// A string sort puts assets.css first, the server's walk puts assets/app.js first.
	// The vector was computed apart from this code.
	files := []pageFile{{path: "index.html", data: []byte("<h1>hi</h1>")}, {path: "assets.css", data: []byte("b{}")}, {path: "assets/app.js", data: []byte("1")}}
	const want = "c3f310d3a6e7b4de8dcb4817d1f7eab09a293342abf0d0ac1cac7d52dce11ddd"
	if got := pageDigest(files); got != want {
		t.Fatalf("digest %s, want %s", got, want)
	}
}

func TestTheDaemonScanNamesRuleFileAndLineNeverTheValue(t *testing.T) {
	secret := "ghp_" + strings.Repeat("q", 36)
	found := scanPageFiles([]pageFile{
		{path: "index.html", data: []byte("<p>ok</p>\n<!-- " + secret + " -->\n write to kai@example.org")},
		{path: "logo.png", data: []byte{0x89}},
	})
	line := findingsLine(found, findingSecret)
	if line != "GitHub token in index.html:2" || strings.Contains(line, secret) {
		t.Fatalf("secret line %q", line)
	}
	if got := findingsLine(found, findingPersonal); got != "email address in index.html:3" {
		t.Fatalf("personal line %q", got)
	}
	if !hasFinding(found, findingUnscanned) || found[len(found)-1].File != "logo.png" {
		t.Fatalf("an image is listed as unscanned, last: %+v", found)
	}
}

func TestPublicAskFlagsAndExpiry(t *testing.T) {
	if ask, err := publicAskFlags(false, ""); ask != nil || err != nil {
		t.Fatalf("no flags: %v %v", ask, err)
	}
	if _, err := publicAskFlags(false, "7d"); err == nil {
		t.Fatal("--expires with no --public must be refused")
	}
	for _, bad := range []string{"7 days", "0d", "1000d", "forever"} {
		if _, err := publicAskFlags(true, bad); err == nil {
			t.Errorf("expires %q was accepted", bad)
		}
	}
	for _, good := range []string{"", "7d", "30d", "never"} {
		if _, err := publicAskFlags(true, good); err != nil {
			t.Errorf("expires %q refused: %v", good, err)
		}
	}
}

func TestAPrivatePublishFilesARequestAndNeverMakesAnythingPublic(t *testing.T) {
	r, pages := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")
	path := filepath.Join(cwd, "answer.html")
	if err := os.WriteFile(path, []byte("<h1>one</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply, err := r.call(s, frame{Type: "page_publish", Title: "One", Path: path, PublicAsk: &publicAsk{Expires: "30d"}})
	if err != nil || reply.Page == nil || reply.Page.Page != "pg_abcdefghijklmnopqrst" {
		t.Fatalf("publish: %+v %v", reply, err)
	}
	if len(pages.share.asked) != 1 {
		t.Fatalf("requests filed: %v", pages.share.asked)
	}
	got := pages.share.asked[0]
	if got["digest"] != pageDigest([]pageFile{{path: "index.html", data: []byte("<h1>one</h1>")}}) || got["expires"] != "30d" {
		t.Fatalf("request %v", got)
	}
	if !strings.Contains(reply.Text, "rq_aaaaaaaaaaaaaaaaaaaa") || !strings.Contains(reply.Text, "30d") {
		t.Fatalf("the seat is not told what was asked: %q", reply.Text)
	}

	reply, err = r.call(s, frame{Type: "page_publish", Title: "Two", Path: path})
	if err != nil || reply.Text != "" || len(pages.share.asked) != 1 {
		t.Fatalf("a publish with no public ask filed one: %+v %v %v", reply, err, pages.share.asked)
	}
}

func TestASecretRefusesTheRequestButNotThePublish(t *testing.T) {
	r, pages := pagesRig(t)
	s, cwd := r.seat("eng-platform-test")
	secret := "ghp_" + strings.Repeat("q", 36)
	path := filepath.Join(cwd, "leaky.html")
	if err := os.WriteFile(path, []byte("<p>x</p>\n<!-- "+secret+" -->"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply, err := r.call(s, frame{Type: "page_publish", Title: "Leaky", Path: path, PublicAsk: &publicAsk{}})
	if err != nil || reply.Page == nil {
		t.Fatalf("the private publish must still succeed: %+v %v", reply, err)
	}
	if len(pages.share.asked) != 0 {
		t.Fatalf("a secret page was asked for: %v", pages.share.asked)
	}
	if !strings.Contains(reply.Text, "GitHub token in index.html:2") || strings.Contains(reply.Text, secret) {
		t.Fatalf("note %q", reply.Text)
	}
	if _, err := r.call(s, frame{Type: "page_publish", Title: "Bad", Path: path, PublicAsk: &publicAsk{Expires: "soon"}}); err == nil {
		t.Fatal("a bad expiry was accepted")
	}
}

func TestShareOutcomesAreOneLineEachAndAWatchSettlesOnce(t *testing.T) {
	for state, want := range map[string]string{"approved": "https://share.example/p/T/", "denied": "declined", "lapsed": "lapsed", "superseded": "changed"} {
		if got := shareOutcome(shareItem{Page: "pg_x", State: state, Expires: "7d", URL: "https://share.example/p/T/"}); !strings.Contains(got, want) || strings.Contains(got, "\n") {
			t.Errorf("%s: %q", state, got)
		}
	}
	if shareOutcome(shareItem{State: "revoked"}) != "" || shareOutcome(shareItem{State: "pending"}) != "" {
		t.Fatal("only a decision is told to the seat")
	}
	var w shareWatcher
	w.asked = map[string]watchedShare{"rq_a": {page: "pg_x"}, "rq_b": {page: "pg_y"}}
	w.settle(nil, shareItem{ID: "rq_a", State: "pending"})
	if len(w.asked) != 2 {
		t.Fatal("a pending request stopped being watched")
	}
	w.settle(nil, shareItem{ID: "rq_a", State: "revoked"})
	w.forget("pg_y")
	if len(w.asked) != 0 {
		t.Fatalf("watches left: %v", w.asked)
	}
}

func TestUnshareEndsApprovedLinksAndWithdrawsPendingRequests(t *testing.T) {
	r, pages := pagesRig(t)
	s, _ := r.seat("eng-platform-test")
	pages.share.items = []shareItem{
		{ID: "rq_aaaaaaaaaaaaaaaaaaaa", State: "approved", Token: "TOKEN1"},
		{ID: "rq_bbbbbbbbbbbbbbbbbbbb", State: "pending"},
		{ID: "rq_cccccccccccccccccccc", State: "denied", Token: "NOPE"},
	}
	reply, err := r.call(s, frame{Type: "page_unshare", PageID: "pg_abcdefghijklmnopqrst"})
	if err != nil || reply.Type != "page_unshared" || !strings.Contains(reply.Text, "ended 1") || !strings.Contains(reply.Text, "withdrawn 1") {
		t.Fatalf("unshare: %+v %v", reply, err)
	}
	if strings.Join(pages.share.ended, ",") != "TOKEN1" || strings.Join(pages.share.withdrawn, ",") != "rq_bbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("ended %v withdrawn %v", pages.share.ended, pages.share.withdrawn)
	}
	if _, err := r.call(s, frame{Type: "page_unshare", PageID: "nope"}); err == nil {
		t.Fatal("a bad page id was accepted")
	}
}
