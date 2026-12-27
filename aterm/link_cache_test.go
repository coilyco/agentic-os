package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// meteredIssues fronts fakeIssues, counting every request and turning them away with
// a 429 while limited is set, as a connector at its budget does.
type meteredIssues struct {
	url             string
	calls, requests atomic.Int32
	limited         atomic.Bool
	retryAfter      int
	hold            chan struct{}
}

func newMeteredIssues(t *testing.T) *meteredIssues {
	t.Helper()
	t.Setenv("TEST_LINK_KEY", "Bearer yes")
	metered := &meteredIssues{}
	target, err := url.Parse(fakeIssues(t, &metered.calls, "Bearer yes").URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		metered.requests.Add(1)
		if metered.hold != nil {
			<-metered.hold
		}
		if metered.limited.Load() {
			w.Header().Set("Retry-After", strconv.Itoa(metered.retryAfter))
			http.Error(w, `{"error":"temporarily_unavailable"}`, http.StatusTooManyRequests)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(front.Close)
	metered.url = front.URL
	return metered
}

// linkClock moves the resolver's clock without waiting.
func linkClock(t *testing.T) func(time.Duration) {
	t.Helper()
	var ahead atomic.Int64
	now := linkNow
	t.Cleanup(func() { linkNow = now })
	linkNow = func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
	return func(by time.Duration) { ahead.Add(int64(by)) }
}

// settle waits out the calls a resolve left running behind its reply.
func settleLinks(t *testing.T, links *linkResolver) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		links.mu.Lock()
		out := 0
		for element := links.cache.order.Front(); element != nil; element = element.Next() {
			if element.Value.(*linkEntry).flight != nil {
				out++
			}
		}
		links.mu.Unlock()
		if out == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d calls never ended", out)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLinkCacheServesAStaleAnswerAndRefreshesBehindIt(t *testing.T) {
	forward := linkClock(t)
	server := newMeteredIssues(t)
	links := testLinks(t, linksConfig(t, server.url, nil))
	for range 5 {
		if got := links.resolve([]string{"ABC-1"})[0]; got.State != linkOK {
			t.Fatalf("answer: %+v", got)
		}
		forward(time.Minute)
	}
	if server.calls.Load() != 1 {
		t.Fatalf("five looks a minute apart are one call, not %d", server.calls.Load())
	}
	forward(linkFresh)
	server.hold = make(chan struct{})
	got := links.resolve([]string{"ABC-1"})[0]
	if got.State != linkOK || got.Title == "" {
		t.Fatalf("a stale title is given while its refresh is still out: %+v", got)
	}
	close(server.hold)
	settleLinks(t, links)
	if server.calls.Load() != 2 {
		t.Fatalf("one refresh, not %d calls", server.calls.Load())
	}
}

func TestLinkCacheSharesOneCallBetweenAskers(t *testing.T) {
	server := newMeteredIssues(t)
	links := testLinks(t, linksConfig(t, server.url, nil))
	var asking sync.WaitGroup
	for range 12 {
		asking.Add(1)
		go func() {
			defer asking.Done()
			if got := links.resolve([]string{"ABC-1", "ABC-1"}); got[0].State != linkOK || got[1].State != linkOK {
				t.Errorf("answers: %+v", got)
			}
		}()
	}
	asking.Wait()
	if server.calls.Load() != 1 {
		t.Fatalf("24 asks of one ref are one call, not %d", server.calls.Load())
	}
}

func TestLinkCacheStopsAskingWhenTurnedAwayForVolume(t *testing.T) {
	forward := linkClock(t)
	server := newMeteredIssues(t)
	links := testLinks(t, linksConfig(t, server.url, nil))
	links.resolve([]string{"ABC-1"})
	forward(linkFresh)
	server.retryAfter = 600
	server.limited.Store(true)
	if got := links.resolve([]string{"ABC-1"})[0]; got.State != linkOK {
		t.Fatalf("the held title stays up: %+v", got)
	}
	settleLinks(t, links)
	refused := server.requests.Load()
	for range 4 {
		forward(time.Minute)
		got := links.resolve([]string{"ABC-1", "ABC-404", "ABC-500"})
		if got[0].State != linkOK || got[1].State != linkUnavailable {
			t.Fatalf("answers while paused: %+v", got)
		}
		settleLinks(t, links)
	}
	if more := server.requests.Load() - refused; more != 0 {
		t.Fatalf("nothing goes out inside the pause, not %d requests", more)
	}
	server.limited.Store(false)
	forward(6 * time.Minute)
	links.resolve([]string{"ABC-404"})
	settleLinks(t, links)
	if got := links.resolve([]string{"ABC-404"})[0]; got.State != linkNotFound {
		t.Fatalf("asked again once the wait is over: %+v", got)
	}
}

func TestLinkCachePausesOnARateLimitSaidInTheReply(t *testing.T) {
	forward := linkClock(t)
	server := newMeteredIssues(t)
	links := testLinks(t, linksConfig(t, server.url, nil))
	links.resolve([]string{"ABC-429"})
	for range 3 {
		forward(90 * time.Second)
		links.resolve([]string{"ABC-1", "ABC-429"})
		settleLinks(t, links)
	}
	if server.calls.Load() != 1 {
		t.Fatalf("the source is left alone, not %d calls", server.calls.Load())
	}
	forward(time.Minute)
	if got := links.resolve([]string{"ABC-1"})[0]; got.State != linkOK {
		t.Fatalf("and asked again after: %+v", got)
	}
}

// A refusal inside a tool reply leaves a line, so a quiet log means no call failed.
func TestLinkCacheLogsARefusedReply(t *testing.T) {
	server := newMeteredIssues(t)
	var said strings.Builder
	var mu sync.Mutex
	links, err := loadLinks(linksConfig(t, server.url, nil), func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(&said, format+"\n", args...)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(links.close)
	links.resolve([]string{"ABC-500", "ABC-404"})
	settleLinks(t, links)
	mu.Lock()
	defer mu.Unlock()
	if got := said.String(); !strings.Contains(got, "refused ABC-500") || strings.Contains(got, "ABC-404") {
		t.Fatalf("a failure is logged and a missing issue is not: %q", got)
	}
}

// Asked to wait an hour, it waits five minutes, sends one call, then doubles.
func TestLinkCacheProbesAPauseWithOneCall(t *testing.T) {
	forward := linkClock(t)
	server := newMeteredIssues(t)
	var said strings.Builder
	var mu sync.Mutex
	links, err := loadLinks(linksConfig(t, server.url, nil), func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(&said, format+"\n", args...)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(links.close)
	ask := func() []linkResult {
		got := links.resolve([]string{"ABC-1", "ABC-9", "ABC-404"})
		settleLinks(t, links)
		return got
	}
	links.resolve([]string{"ABC-9"})
	server.retryAfter = 3600
	server.limited.Store(true)
	ask()
	for _, pause := range []time.Duration{5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 15 * time.Minute} {
		before := server.requests.Load()
		forward(pause - time.Minute)
		ask()
		if more := server.requests.Load() - before; more != 0 {
			t.Fatalf("inside a %s pause: %d requests", pause, more)
		}
		forward(time.Minute + time.Second)
		ask()
		if more := server.requests.Load() - before; more != 1 {
			t.Fatalf("after a %s pause, one probe for three due refs, not %d requests", pause, more)
		}
	}
	server.limited.Store(false)
	forward(16 * time.Minute)
	ask()
	if got := ask(); got[0].State != linkOK || got[2].State != linkNotFound {
		t.Fatalf("every ref is asked once the probe is answered: %+v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, want := range []string{"turned away again", "probe after a pause: answered"} {
		if !strings.Contains(said.String(), want) {
			t.Errorf("no %q in %q", want, said.String())
		}
	}
}

func TestLinkRateLimitReadsAConnectorsWords(t *testing.T) {
	for said, want := range map[string]time.Duration{
		`{"error":"rate_limited","message":"Rate limited. Retry after 3600 seconds","retryAfter":3600}`: time.Hour,
		`Error POSTing to endpoint: {"error_description":"Linear API rate limit exceeded."}`:            0,
		`Too Many Requests`: 0,
		`RATELIMITED`:       0,
	} {
		if wait, limited := rateLimit(said); !limited || wait != want {
			t.Errorf("%q: %s %v", said, wait, limited)
		}
	}
	if _, limited := rateLimit(`{"error":"internal","status":500}`); limited {
		t.Error("an internal error is not a rate limit")
	}
}

// A slow sign-in command holds the session, so calls queued behind it run out of time.
func TestLinkCacheDoesNotBlameTheConnectorForAQueue(t *testing.T) {
	wait := linkWait
	t.Cleanup(func() { linkWait = wait })
	linkWait = 500 * time.Millisecond
	server := newMeteredIssues(t)
	links := testLinks(t, linksConfig(t, server.url, nil))
	source := links.sources[0]
	source.mu.Lock()
	links.resolve([]string{"ABC-1"})
	// The call's own wait started after the asker's, so give it time to run out too.
	time.Sleep(2 * linkWait)
	source.mu.Unlock()
	settleLinks(t, links)
	linkWait = wait
	if server.requests.Load() != 0 {
		t.Fatalf("nothing was asked, not %d requests", server.requests.Load())
	}
	if got := links.resolve([]string{"ABC-1"})[0]; got.State != linkOK {
		t.Fatalf("no pause and no backoff, so it is asked at once: %+v", got)
	}
}

func TestLinkCacheStopsAskingWhenASignInCommandFails(t *testing.T) {
	forward := linkClock(t)
	server := newMeteredIssues(t)
	runs := filepath.Join(t.TempDir(), "runs")
	links := testLinks(t, linksConfig(t, server.url, map[string]any{
		"authorization_command": []string{"sh", "-c", `echo run >> "$0"; exit 1`, runs},
	}))
	for i := range 5 {
		links.resolve([]string{"ABC-1", "ABC-" + strconv.Itoa(100+i)})
		settleLinks(t, links)
		forward(time.Second)
	}
	ran, err := os.ReadFile(runs)
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(ran), "run"); count > 2 {
		t.Fatalf("a failing command is left alone for the backoff, not run %d times", count)
	}
}

func TestLinkCacheBacksOffAFailingRef(t *testing.T) {
	forward := linkClock(t)
	server := newMeteredIssues(t)
	links := testLinks(t, linksConfig(t, server.url, nil))
	ask := func() {
		links.resolve([]string{"ABC-500"})
		settleLinks(t, links)
	}
	for _, step := range []struct {
		after time.Duration
		calls int32
	}{{0, 1}, {linkBackoff / 2, 1}, {linkBackoff, 2}, {linkBackoff, 2}, {linkBackoff, 3}} {
		forward(step.after)
		ask()
		if server.calls.Load() != step.calls {
			t.Fatalf("after %s more: %d calls, want %d", step.after, server.calls.Load(), step.calls)
		}
	}
}

func TestLinkCacheSurvivesARestart(t *testing.T) {
	server := newMeteredIssues(t)
	path, snapshot := linksConfig(t, server.url, nil), filepath.Join(t.TempDir(), "state", linkStoreFile)
	first, err := loadLinks(path, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	first.keep(snapshot)
	first.resolve([]string{"ABC-1", "ABC-404", "ABC-403"})
	first.close()
	info, err := os.Stat(snapshot)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("titles are private on disk: %v %v", info, err)
	}

	before := server.requests.Load()
	second := testLinks(t, path)
	second.keep(snapshot)
	if got := second.resolve([]string{"ABC-1", "ABC-404"}); got[0].State != linkOK || got[0].Title == "" || got[1].State != linkNotFound {
		t.Fatalf("after a restart: %+v", got)
	}
	if more := server.requests.Load() - before; more != 0 {
		t.Fatalf("a restart asks for nothing it holds, not %d requests", more)
	}

	other := testLinks(t, linksConfig(t, server.url, map[string]any{"issue_url": "https://example.test/{key}"}))
	other.keep(snapshot)
	calls := server.calls.Load()
	other.resolve([]string{"ABC-1"})
	if server.calls.Load() != calls+1 {
		t.Fatal("another connector's answers are not shown under this one")
	}
}

func TestLinkCacheDropsTheLeastRecentlyAsked(t *testing.T) {
	cache := newLinkCache()
	cache.entry("first")
	for i := range linkCacheMax {
		cache.entry(strconv.Itoa(i))
		cache.entry("first")
	}
	if cache.order.Len() != linkCacheMax || cache.held["first"] == nil || cache.held["0"] != nil {
		t.Fatalf("%d held, first %v, 0 %v", cache.order.Len(), cache.held["first"] != nil, cache.held["0"] != nil)
	}
}

// A connector that never answers the session's DELETE must not hold up the next ref.
func TestLinkCacheDoesNotWaitOnASessionItDropped(t *testing.T) {
	wait := linkWait
	t.Cleanup(func() { linkWait = wait })
	linkWait = 500 * time.Millisecond
	server := newMeteredIssues(t)
	target, err := url.Parse(server.url)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	release := make(chan struct{})
	var broken atomic.Bool
	broken.Store(true)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		switch {
		case r.Method == http.MethodDelete:
			<-release
		case broken.Load() && bytes.Contains(body, []byte(`"tools/call"`)):
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			proxy.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(front.Close)
	t.Cleanup(func() { close(release) })
	links := testLinks(t, linksConfig(t, front.URL, nil))
	links.resolve([]string{"ABC-1"})
	broken.Store(false)
	linkWait = wait
	answered := make(chan linkResult, 1)
	go func() { answered <- links.resolve([]string{"ABC-9"})[0] }()
	select {
	case got := <-answered:
		if got.State != linkOK {
			t.Fatalf("the next ref is asked on a new session: %+v", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a dropped session still holds the source")
	}
}
