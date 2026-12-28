package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseWatchTargetReadsAMergeAndARunSet(t *testing.T) {
	sha := strings.Repeat("a1", 20)
	for _, c := range []struct{ kind, target, repo, ref string }{
		{kindPRMerged, "coilyco/agentic-os#1267", "coilyco/agentic-os", "1267"},
		{kindRunsDone, "coilyco/agentic-os@" + sha, "coilyco/agentic-os", sha},
	} {
		if repo, ref, err := parseWatchTarget(c.kind, c.target); err != nil || repo != c.repo || ref != c.ref {
			t.Errorf("parseWatchTarget(%q, %q) = %q, %q, %v", c.kind, c.target, repo, ref, err)
		}
	}
	for _, c := range []struct{ kind, target string }{
		{kindPRMerged, "coilyco/agentic-os"},
		{kindPRMerged, "coilyco/agentic-os#0"},
		{kindPRMerged, "coilyco/agentic-os#12abc"},
		{kindPRMerged, "other/agentic-os#5"},
		{kindRunsDone, "coilyco/agentic-os@abc123"},
		{kindRunsDone, "coilyco/agentic-os#5"},
		{"tracker-state", "coilyco/agentic-os#5"},
	} {
		if repo, ref, err := parseWatchTarget(c.kind, c.target); err == nil {
			t.Errorf("parseWatchTarget(%q, %q) = %q, %q, want a refusal", c.kind, c.target, repo, ref)
		}
	}
}

// fakeEvents answers the two read endpoints a watch polls, and counts what it was asked.
type fakeEvents struct {
	mu     sync.Mutex
	merged bool
	runs   string
	hits   int
	cached int
}

func (f *fakeEvents) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ghs_read") {
		http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
		return
	}
	f.hits++
	tag := `"v-open"`
	body := `{"state":"open","merged":false,"title":"pin the image"}`
	switch {
	case strings.HasSuffix(r.URL.Path, "/pulls/1267") && f.merged:
		tag = `"v-merged"`
		body = `{"state":"closed","merged":true,"merged_at":"2026-12-27T11:30:00Z","merge_commit_sha":"deadbeef","title":"pin the image"}`
	case strings.HasSuffix(r.URL.Path, "/pulls/1268"):
		tag, body = `"v-closed"`, `{"state":"closed","merged":false,"title":"abandoned"}`
	case strings.HasSuffix(r.URL.Path, "/actions/runs"):
		tag, body = `"v-runs-`+f.runs+`"`, f.runs
	}
	if r.Header.Get("If-None-Match") == tag {
		f.cached++
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("ETag", tag)
	_, _ = w.Write([]byte(body))
}

func newTestEvents(t *testing.T, f *fakeEvents) *githubEvents {
	t.Helper()
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	return &githubEvents{api: server.URL, client: server.Client(),
		bearer: func(context.Context, eventWatch) (string, error) { return "ghs_read", nil }}
}

func TestAPullRequestWatchFiresOnMergeAndOnCloseAndSpendsNoQuotaWhileQuiet(t *testing.T) {
	f := &fakeEvents{}
	g := newTestEvents(t, f)
	w := eventWatch{ID: "watch-aa", Kind: kindPRMerged, Repo: "coilyco/agentic-os", Ref: "1267"}
	fired, _, tag, err := g.check(context.Background(), w, "")
	if err != nil || fired || tag == "" {
		t.Fatalf("an open pull request = fired %v, tag %q, %v", fired, tag, err)
	}
	if fired, _, _, err = g.check(context.Background(), w, tag); err != nil || fired || f.cached != 1 {
		t.Fatalf("a repeat poll sent the body again: fired %v, 304s %d, %v", fired, f.cached, err)
	}
	f.merged = true
	fired, text, _, err := g.check(context.Background(), w, tag)
	if err != nil || !fired || !strings.Contains(text, "coilyco/agentic-os#1267 merged at 2026-12-27T11:30:00Z") ||
		!strings.Contains(text, "deadbeef") {
		t.Fatalf("a merged pull request = %v, %q, %v", fired, text, err)
	}
	closed := eventWatch{ID: "watch-bb", Kind: kindPRMerged, Repo: "coilyco/agentic-os", Ref: "1268"}
	if fired, text, _, err = g.check(context.Background(), closed, ""); err != nil || !fired ||
		!strings.Contains(text, "closed without merging") {
		t.Fatalf("a closed pull request = %v, %q, %v", fired, text, err)
	}
}

func TestARunsWatchWaitsForEveryRunAndForAtLeastOne(t *testing.T) {
	f := &fakeEvents{}
	g := newTestEvents(t, f)
	sha := strings.Repeat("b2", 20)
	w := eventWatch{ID: "watch-cc", Kind: kindRunsDone, Repo: "coilyco/agentic-os", Ref: sha}
	for _, c := range []struct {
		runs  string
		fired bool
	}{
		{`{"workflow_runs":[]}`, false},
		{`{"workflow_runs":[{"name":"ci","status":"completed","conclusion":"success"},{"name":"dev-base-pr","status":"in_progress"}]}`, false},
		{`{"workflow_runs":[{"name":"ci","status":"completed","conclusion":"success"},{"name":"dev-base-pr","status":"completed","conclusion":"failure"}]}`, true},
	} {
		f.runs = c.runs
		fired, text, _, err := g.check(context.Background(), w, "")
		if err != nil || fired != c.fired {
			t.Fatalf("runs %s = fired %v, %v, want %v", c.runs, fired, err, c.fired)
		}
		if fired && !strings.Contains(text, "ci success, dev-base-pr failure") {
			t.Fatalf("the wake text is %q", text)
		}
	}
}

func TestWatchesSurviveOnDiskAndAnUnreadableFileIsSetAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), watchesFile)
	var first watchStore
	if err := first.load(path); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := first.add(eventWatch{ID: "watch-aa", Kind: kindPRMerged, Repo: "coilyco/agentic-os", Ref: "7", Conversation: "c-1"}); err != nil {
		t.Fatalf("add: %v", err)
	}
	var second watchStore
	if err := second.load(path); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got := second.snapshot(); len(got) != 1 || got[0].Ref != "7" || got[0].Conversation != "c-1" {
		t.Fatalf("after a restart the store holds %+v", got)
	}
	if err := os.WriteFile(path, []byte("{half"), 0o600); err != nil {
		t.Fatal(err)
	}
	var third watchStore
	if err := third.load(path); err == nil || len(third.snapshot()) != 0 {
		t.Fatalf("an unreadable file loaded as %d watches, %v", len(third.snapshot()), err)
	}
	if kept, err := os.ReadFile(path + ".unreadable"); err != nil || string(kept) != "{half" {
		t.Fatalf("the unreadable file was not kept: %q, %v", kept, err)
	}
}

// COI-5990 end to end: a seat registers for a merge through the verb, the pull request
// merges, and the daemon's own poll types the wake into the seat, with no timer armed.
func TestAWatchedPullRequestMergeWakesTheSeatWithNoTimer(t *testing.T) {
	// The App read is what this test covers, so the seat's own login stays out of it.
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	every := watchEvery
	watchEvery = 100 * time.Millisecond
	t.Cleanup(func() { watchEvery = every })
	timer := timerEvery
	timerEvery = 50 * time.Millisecond
	t.Cleanup(func() { timerEvery = timer })

	key, encoded := testApp(t)
	app := &fakeGithub{t: t, pub: &key.PublicKey, expires: time.Now().Add(time.Hour)}
	events := &fakeEvents{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/coilyco/agentic-os/installation" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"id":42}`))
		case r.URL.Path == "/app/installations/42/access_tokens":
			var body struct {
				Permissions map[string]string `json:"permissions"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			for name, level := range body.Permissions {
				if level != "read" {
					t.Errorf("the watch poll asked for %s=%s, and a poll only reads", name, level)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "ghs_read", "expires_at": app.expires})
		default:
			events.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv(githubAPIEnv, server.URL)
	t.Setenv(githubAppIDEnv, "12345")
	t.Setenv(githubAppKeyEnv, encoded)
	t.Setenv(stateDirEnv, filepath.Join(t.TempDir(), "sessions"))

	testDaemon(t)
	seat := dialTest(t)
	typed := filepath.Join(t.TempDir(), "typed")
	seat.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox",
		`echo TOKEN=$ATERM_SESSION_TOKEN; `+capturingClaude(typed))
	t.Setenv(sessionTokenEnv, seat.token())

	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		command := newWatchCommand()
		command.Writer = &out
		err := command.Run(context.Background(), append([]string{"watch"}, args...))
		return out.String(), err
	}
	armed, err := run("add", kindPRMerged, "coilyco/agentic-os#1267", "send", "the", "image", "tag")
	if err != nil || !strings.HasPrefix(armed, watchIDPrefix) {
		t.Fatalf("add = %q, %v", armed, err)
	}
	id, _, _ := strings.Cut(armed, " ")
	if listed, err := run("list"); err != nil || !strings.Contains(listed, id) || !strings.Contains(listed, "coilyco/agentic-os#1267") {
		t.Fatalf("list = %q, %v", listed, err)
	}
	var armedTimers bytes.Buffer
	timerList := newTimerCommand()
	timerList.Writer = &armedTimers
	if err := timerList.Run(context.Background(), []string{"timer", "list"}); err != nil ||
		!strings.Contains(armedTimers.String(), "no pending timer") {
		t.Fatalf("registering a watch left a timer behind: %q, %v", armedTimers.String(), err)
	}

	time.Sleep(500 * time.Millisecond)
	if got, _ := os.ReadFile(typed); bytes.Contains(got, []byte("[from treehouse "+watchIDPrefix)) {
		t.Fatalf("the seat was woken before the merge: %q", got)
	}
	events.mu.Lock()
	events.merged = true
	events.mu.Unlock()
	waitFor(t, "the wake in the seat", 15*time.Second, func() bool {
		got, _ := os.ReadFile(typed)
		return bytes.Contains(got, []byte("[from treehouse "+id+", sent ")) &&
			bytes.Contains(got, []byte("coilyco/agentic-os#1267 merged at 2026-12-27T11:30:00Z")) &&
			bytes.Contains(got, []byte("Your note: send the image tag"))
	})
	got, _ := os.ReadFile(typed)
	if n := bytes.Count(got, []byte("[from treehouse "+id+", sent ")); n != 1 {
		t.Fatalf("the seat read the wake %d times: %q", n, got)
	}
	waitFor(t, "the watch to be forgotten", 15*time.Second, func() bool {
		listed, err := run("list")
		return err == nil && strings.Contains(listed, "no registered watch")
	})
}

func TestWatchCancelBelongsToItsSeat(t *testing.T) {
	t.Setenv(stateDirEnv, filepath.Join(t.TempDir(), "sessions"))
	testDaemon(t)
	other := dialTest(t)
	other.spawn("frontend-eng-imp-dragonfly", "frontend-eng", "Imp-Dragonfly", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 30`)
	seat := dialTest(t)
	seat.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 30`)
	mine := seat.token()
	t.Setenv(sessionTokenEnv, mine)
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		command := newWatchCommand()
		command.Writer = &out
		err := command.Run(context.Background(), append([]string{"watch"}, args...))
		return out.String(), err
	}
	armed, err := run("add", kindPRMerged, "coilyco/agentic-os#9")
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	id, _, _ := strings.Cut(armed, " ")
	t.Setenv(sessionTokenEnv, other.token())
	if _, err := run("cancel", id); err == nil || !strings.Contains(err.Error(), "belongs to") {
		t.Fatalf("another seat's cancel = %v, want a refusal", err)
	}
	t.Setenv(sessionTokenEnv, mine)
	if _, err := run("cancel", id); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if listed, _ := run("list"); !strings.Contains(listed, "no registered watch") {
		t.Fatalf("after cancel list = %q", listed)
	}
}
