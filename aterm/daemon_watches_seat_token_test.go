package main

import (
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const watchTestLogin = "ghp_seatLoginForTheTest"

// seatGithub answers a pull request read only for the seat's own token, and counts what
// reached it, so the App path is shown unused.
type seatGithub struct {
	mu     sync.Mutex
	merged bool
	hits   int
	other  int
	// verbs is every method that reached the token.
	verbs map[string]int
}

func (f *seatGithub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+watchTestLogin {
		f.other++
		http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
		return
	}
	f.hits++
	if f.verbs == nil {
		f.verbs = map[string]int{}
	}
	f.verbs[r.Method]++
	w.Header().Set("X-RateLimit-Remaining", "4000")
	w.Header().Set("X-RateLimit-Reset", "4102444800")
	w.Header().Set("ETag", `"v-open"`)
	body := `{"state":"open","merged":false,"title":"throwaway"}`
	if f.merged {
		w.Header().Set("ETag", `"v-merged"`)
		body = `{"state":"closed","merged":true,"merged_at":"2026-12-28T12:40:00Z","merge_commit_sha":"cafe","title":"throwaway"}`
	}
	_, _ = w.Write([]byte(body))
}

// COI-6180: a daemon with no App key reads the event with the registering seat's own
// token, keeps that token in memory only, and wakes the seat with no timer.
func TestAWatchReadsWithTheSeatsOwnTokenAndNoAppKey(t *testing.T) {
	every := watchEvery
	watchEvery = 100 * time.Millisecond
	t.Cleanup(func() { watchEvery = every })
	timer := timerEvery
	timerEvery = 50 * time.Millisecond
	t.Cleanup(func() { timerEvery = timer })

	events := &seatGithub{}
	server := httptest.NewServer(events)
	t.Cleanup(server.Close)
	t.Setenv(githubAPIEnv, server.URL)
	t.Setenv(githubAppIDEnv, "")
	t.Setenv(githubAppKeyEnv, "")
	t.Setenv("GH_TOKEN", watchTestLogin)
	state := filepath.Join(t.TempDir(), "sessions")
	t.Setenv(stateDirEnv, state)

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
	armed, err := run("add", kindPRMerged, "coilyco/agentic-os-xxx#54", "record", "the", "wake")
	if err != nil || !strings.HasPrefix(armed, watchIDPrefix) {
		t.Fatalf("add = %q, %v", armed, err)
	}
	id, _, _ := strings.Cut(armed, " ")
	again, err := run("add", kindPRMerged, "coilyco/agentic-os-xxx#54")
	if againID, _, _ := strings.Cut(again, " "); err != nil || againID != id {
		t.Fatalf("the same event again made %q, %v, want %s kept", again, err, id)
	}
	if listed, err := run("list"); err != nil || strings.Count(listed, "coilyco/agentic-os-xxx#54") != 1 || strings.Contains(listed, "unreadable") {
		t.Fatalf("list = %q, %v, want one watch with no read error", listed, err)
	}

	events.mu.Lock()
	events.merged = true
	events.mu.Unlock()
	waitFor(t, "the wake in the seat", 15*time.Second, func() bool {
		got, _ := os.ReadFile(typed)
		return bytes.Contains(got, []byte("[from treehouse "+id+", sent ")) &&
			bytes.Contains(got, []byte("coilyco/agentic-os-xxx#54 merged at 2026-12-28T12:40:00Z"))
	})
	events.mu.Lock()
	hits, other, verbs := events.hits, events.other, events.verbs
	events.mu.Unlock()
	if hits == 0 || other != 0 {
		t.Fatalf("the seat's token reached GitHub %d times and another credential %d times", hits, other)
	}
	if len(verbs) != 1 || verbs[http.MethodGet] != hits {
		t.Fatalf("the watch used %v with the seat's token, and a read is GET only", verbs)
	}
	_ = filepath.WalkDir(state, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			if data, _ := os.ReadFile(path); bytes.Contains(data, []byte(watchTestLogin)) {
				t.Errorf("the seat's token is on disk in %s", path)
			}
		}
		return nil
	})
}

func TestARateGateHoldsALowCredentialUntilItsReset(t *testing.T) {
	reset := time.Now().Add(time.Hour)
	var reads int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads++
		w.Header().Set("X-RateLimit-Remaining", "5")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		_, _ = w.Write([]byte(`{"state":"open"}`))
	}))
	t.Cleanup(server.Close)
	token := "tok-one"
	g := &githubEvents{api: server.URL, client: server.Client(),
		bearer: func(context.Context, eventWatch) (string, error) { return token, nil }}
	w := eventWatch{ID: "watch-1", Kind: kindPRMerged, Repo: "coilyco/agentic-os", Ref: "1"}
	if _, _, _, err := g.check(context.Background(), w, ""); err != nil {
		t.Fatalf("first read: %v", err)
	}
	_, _, _, err := g.check(context.Background(), w, "")
	if err == nil || !strings.Contains(err.Error(), "5 left") || reads != 1 {
		t.Fatalf("second read = %v after %d reads, want held with 5 left and no new request", err, reads)
	}
	token = "tok-two"
	if _, _, _, err := g.check(context.Background(), w, ""); err != nil || reads != 2 {
		t.Fatalf("another credential = %v after %d reads, want it read", err, reads)
	}
	if err := g.rate.hold("tok-one", reset.Add(time.Second)); err != nil {
		t.Fatalf("after the reset it is still held: %v", err)
	}
}
