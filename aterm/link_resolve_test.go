package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeIssues is the gateway, serving RetrieveEntities only. ABC-9 moved
// to ABC-2, ABC-404 is left out of the list, ABC-405 is refused as missing.
func fakeIssues(t *testing.T, calls *atomic.Int32, authorized string) *httptest.Server {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "fake", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "RetrieveEntities"}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
		Entities []struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		} `json:"entities"`
		SelectByType map[string]map[string]any `json:"selectByType"`
	}) (*mcp.CallToolResult, any, error) {
		calls.Add(1)
		// The real gateway's success is YAML-like prose with the JSON only in
		// structuredContent (COI-6168), and a refusal is only its words.
		say := func(bad bool, text string) (*mcp.CallToolResult, any, error) {
			if bad {
				return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
			}
			var plain any
			_ = json.Unmarshal([]byte(text), &plain)
			prose := "entities:\n -\n  id: not json\n"
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: prose}}, StructuredContent: plain}, nil, nil
		}
		if len(in.Entities) != 1 || in.Entities[0].Type != "Issue" || in.SelectByType["Issue"]["title"] != true {
			return say(true, `{"error":"invalid_request","message":"want one Issue and a title selection","status":400}`)
		}
		switch ref := in.Entities[0].ID; ref {
		case "ABC-1", "ABC-9":
			id := map[string]string{"ABC-1": "ABC-1", "ABC-9": "ABC-2"}[ref]
			issue, _ := json.Marshal(map[string]any{"entities": []any{map[string]any{
				"entityName": "Issue", "id": "5c0e8c1e-0000-4000-8000-000000000001", "identifier": id,
				"title": "A real\x1b one", "url": "https://linear.app/example/issue/" + id + "/a-real-one",
				"status": "In Review", "statusType": "started",
				"assignee": map[string]any{"id": "u-1", "name": "Sam"},
			}}})
			return say(false, string(issue))
		case "ABC-403":
			return say(true, `{"error":"forbidden","message":"You do not have access","status":403}`)
		case "ABC-405":
			return say(true, `{"error":"invalid_request","message":"Could not find referenced Issue.","status":400}`)
		case "ABC-429":
			return say(true, `{"error":"rate_limited","message":"Rate limited. Retry after 600 seconds","retryAfter":600}`)
		case "ABC-500":
			return say(true, `{"error":"internal","status":500}`)
		}
		return say(false, `{"entities":[]}`)
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != authorized {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(web.Close)
	return web
}

const (
	testBare = `\bABC-[0-9]+\b`
	testURL  = `https://linear\.app/example/issue/ABC-[0-9]+(/[a-z0-9-]*)?`
)

func linksConfig(t *testing.T, server string, more map[string]any) string {
	t.Helper()
	source := map[string]any{
		"source": "linear", "url": server, "patterns": []string{testURL, testBare},
		"headers":   map[string]string{"Authorization": "${TEST_LINK_KEY}"},
		"issue_url": "https://linear.app/example/issue/{key}",
	}
	for name, value := range more {
		source[name] = value
	}
	raw, err := json.Marshal(map[string]any{"sources": []any{source}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "links.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func testLinks(t *testing.T, path string) *linkResolver {
	t.Helper()
	links, err := loadLinks(path, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	// A call still out would log through a test that has ended.
	t.Cleanup(func() { settleLinks(t, links); links.close() })
	return links
}

func TestLinkResolveAnswersEveryState(t *testing.T) {
	t.Setenv("TEST_LINK_KEY", "Bearer yes")
	var calls atomic.Int32
	links := testLinks(t, linksConfig(t, fakeIssues(t, &calls, "Bearer yes").URL, nil))
	address := "https://linear.app/example/issue/ABC-1/a-real-one"
	refs := []string{"ABC-1", address, "ABC-404", "ABC-403", "ABC-500", "nonsense", "see ABC-1", "ABC-9"}
	got := links.resolve(refs)

	want := []struct{ state, key, url string }{
		{linkOK, "ABC-1", address},
		{linkOK, "ABC-1", address},
		{linkNotFound, "ABC-404", "https://linear.app/example/issue/ABC-404"},
		{linkNoAccess, "ABC-403", "https://linear.app/example/issue/ABC-403"},
		{linkUnavailable, "ABC-500", "https://linear.app/example/issue/ABC-500"},
		{linkNotFound, "", ""},
		{linkNotFound, "", ""},
		{linkOK, "ABC-2", "https://linear.app/example/issue/ABC-2/a-real-one"},
	}
	for i, expected := range want {
		answer := got[i]
		source := linkSourceLinear
		if expected.key == "" {
			source = ""
		}
		if answer.Ref != refs[i] || answer.State != expected.state || answer.Key != expected.key || answer.URL != expected.url || answer.Source != source {
			t.Errorf("%q: got %+v, want %+v", refs[i], answer, expected)
		}
	}
	real := got[0]
	if real.Title != "A real one" || real.Assignee != "Sam" || real.Status == nil || *real.Status != (linkStatus{"In Review", "started"}) {
		t.Errorf("an ok link carries the live facts: %+v", real)
	}
	if calls.Load() != 5 {
		t.Errorf("a bare ref and its URL are one call, so 5 calls, not %d", calls.Load())
	}
	links.resolve([]string{"ABC-1", "ABC-404", "ABC-403", "ABC-500"})
	if calls.Load() != 5 {
		t.Errorf("answers are cached and a failure backs off, so 5 calls, not %d", calls.Load())
	}
}

// The gateway holds the key, so no header still resolves a title. A missing issue is
// not_found whether the gateway leaves it out or refuses the call.
func TestLinkResolveAsksAKeylessGatewayForTheTitle(t *testing.T) {
	var calls atomic.Int32
	config := linksConfig(t, fakeIssues(t, &calls, "").URL, map[string]any{"headers": map[string]string{}})
	got := testLinks(t, config).resolve([]string{"ABC-1", "ABC-404", "ABC-405"})
	if got[0].State != linkOK || got[0].Title != "A real one" || got[0].Assignee != "Sam" {
		t.Errorf("a keyless gateway answers with the title: %+v", got[0])
	}
	if got[1].State != linkNotFound || got[2].State != linkNotFound {
		t.Errorf("a left-out and a refused-as-missing issue are both not_found: %+v %+v", got[1], got[2])
	}
}

func TestLinkResolveSaysARefusedSignInIsNoAccess(t *testing.T) {
	var calls atomic.Int32
	server := fakeIssues(t, &calls, "Bearer yes")
	t.Setenv("TEST_LINK_KEY", "Bearer no")
	got := testLinks(t, linksConfig(t, server.URL, nil)).resolve([]string{"ABC-1"})[0]
	if got.State != linkNoAccess || got.Title != "" || got.URL == "" {
		t.Fatalf("a refused sign-in: %+v", got)
	}
	printed := testLinks(t, linksConfig(t, server.URL, map[string]any{"authorization_command": []string{"printf", "Bearer yes\n"}}))
	if got := printed.resolve([]string{"ABC-1"})[0]; got.State != linkOK {
		t.Fatalf("a command's output signs in: %+v", got)
	}
}

func TestLinkResolveGivesUpOnASilentConnector(t *testing.T) {
	wait := linkWait
	t.Cleanup(func() { linkWait = wait })
	linkWait = 200 * time.Millisecond
	release := make(chan struct{})
	silent := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(silent.Close)
	links, err := loadLinks(linksConfig(t, silent.URL, nil), t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	// Released first, so the call still out ends before the test does.
	t.Cleanup(func() { close(release); settleLinks(t, links); links.close() })
	started := time.Now()
	got := links.resolve([]string{"ABC-1"})[0]
	if got.State != linkUnavailable || got.Key != "ABC-1" || got.URL == "" || time.Since(started) > 5*time.Second {
		t.Fatalf("a silent connector is unavailable at the wait: %+v after %s", got, time.Since(started))
	}
}

func TestLinkPatternsReadTheSameInGoAndJavaScript(t *testing.T) {
	for _, pattern := range []string{testBare, testURL, `(?:ABC|XY)-\d+`} {
		if _, err := wholePattern(pattern); err != nil {
			t.Errorf("%q should be kept: %v", pattern, err)
		}
	}
	for _, pattern := range []string{`(?i)abc-\d+`, `(?P<key>ABC-\d+)`, `[[:upper:]]+-\d+`, `\AABC-1`, `\pL+-\d+`, `x*`, `a)|(b`} {
		if _, err := wholePattern(pattern); err == nil {
			t.Errorf("%q should be left out", pattern)
		}
	}
	if _, err := loadLinks(linksConfig(t, "https://example.test", map[string]any{"patterns": []string{`(?i)x`}}), t.Logf); err == nil {
		t.Error("a file with no usable pattern turns nothing on")
	}
	if links, err := loadLinks(filepath.Join(t.TempDir(), "none.json"), t.Logf); links != nil || err != nil {
		t.Errorf("no file is no feature and no complaint: %v %v", links, err)
	}
}

func TestLinkResolveFrame(t *testing.T) {
	t.Setenv("TEST_LINK_KEY", "Bearer yes")
	var calls atomic.Int32
	path := linksConfig(t, fakeIssues(t, &calls, "Bearer yes").URL, nil)
	testDaemonWith(t, daemonOptions{LinksFile: path})
	client := dialTest(t)

	if err := client.c.write(frame{Type: "link_resolve", ID: "a", Refs: []string{"ABC-1", "nonsense"}}); err != nil {
		t.Fatal(err)
	}
	reply := nextFrame(t, client.c, "link_resolve")
	if reply.ID != "a" || len(reply.Links) != 2 || reply.Links[0].State != linkOK || reply.Links[1].State != linkNotFound {
		t.Fatalf("reply: %+v", reply)
	}
	tooMany := make([]string, linkBatch+1)
	for i := range tooMany {
		tooMany[i] = "ABC-1"
	}
	if refusal, err := client.c.request(frame{Type: "link_resolve", ID: "b", Refs: tooMany}); err == nil || refusal.Reason != reasonTooManyRefs || refusal.ID != "b" {
		t.Fatalf("21 refs are refused, not cut: %+v, %v", refusal, err)
	}
}

func TestLinkResolveIsOfferedOnlyWithAConnectorAndNeedsAPasskey(t *testing.T) {
	d, _ := wsDaemon(t)
	d.local().passkeys, _ = newPasskeyStore("", passkeyRPID, []string{passkeyOrigin})
	bare := pipeClient(t, d, peerStanding{})
	if welcome := nextFrame(t, bare, "welcome"); slices.Contains(welcome.Features, linkResolveFeature) || welcome.LinkPatterns != nil {
		t.Fatalf("no connector, no feature: %+v", welcome.Features)
	}
	if refusal, err := bare.request(frame{Type: "link_resolve", Refs: []string{"ABC-1"}}); err == nil || refusal.Reason != reasonNotConfigured {
		t.Fatalf("unconfigured: %+v, %v", refusal, err)
	}

	var calls atomic.Int32
	d.links = testLinks(t, linksConfig(t, fakeIssues(t, &calls, "").URL, nil))
	device := pipeClient(t, d, peerStanding{web: true, remote: true})
	welcome := nextFrame(t, device, "welcome")
	if !slices.Contains(welcome.Features, linkResolveFeature) || len(welcome.LinkPatterns) != 2 || welcome.LinkPatterns[1] != (linkPattern{"linear", testBare}) {
		t.Fatalf("welcome: %+v %+v", welcome.Features, welcome.LinkPatterns)
	}
	encoded, _ := json.Marshal(welcome)
	if strings.Contains(string(encoded), "127.0.0.1") || strings.Contains(string(encoded), "TEST_LINK_KEY") {
		t.Fatalf("no connector address or sign-in reaches a client: %s", encoded)
	}
	refusal, err := device.request(frame{Type: "link_resolve", Refs: []string{"ABC-1"}})
	if err == nil || refusal.Reason != reasonPasskeyRequired || calls.Load() != 0 {
		t.Fatalf("a locked device: %+v, %v, %d calls", refusal, err, calls.Load())
	}
}
