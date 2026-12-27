package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// flakyPages is a pages API that can be told to answer a status in place of its work, and
// whose list answer names replicas the way treehouse.pages.list.v1 does.
type flakyPages struct {
	*fakePages
	mu       sync.Mutex
	status   int
	replicas []string
	calls    int
}

func newFlakyPages(t *testing.T) *flakyPages {
	f := &flakyPages{fakePages: &fakePages{pages: map[string]map[string]string{}, titles: map[string]string{}}}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *flakyPages) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.calls++
	status, replicas := f.status, f.replicas
	f.mu.Unlock()
	if status != 0 {
		http.Error(w, `{"error":"down"}`, status)
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == "/v1/pages" {
		_ = json.NewEncoder(w).Encode(map[string]any{"pages": []pageItem{}, "replicas": replicas})
		return
	}
	f.handle(w, r)
}

func (f *flakyPages) answers(status int) {
	f.mu.Lock()
	f.status = status
	f.mu.Unlock()
}

func (f *flakyPages) called() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// failoverRig is a pages client over a first server and one replica, with a clock the test
// moves.
type failoverRig struct {
	client         *pagesClient
	first, replica *flakyPages
	state          string
	link           *brokerLink
	mu             sync.Mutex
	now            time.Time
}

func newFailoverRig(t *testing.T) *failoverRig {
	t.Helper()
	accounts := newFakeAccounts(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r := &failoverRig{first: newFlakyPages(t), replica: newFlakyPages(t), now: time.Now(), state: filepath.Join(t.TempDir(), pagesReplicasName)}
	r.link = &brokerLink{key: key, cert: accounts.daemonCert(jwkThumbprint(&key.PublicKey), time.Hour), post: accountsPoster(accounts.server.URL)}
	r.first.replicas = []string{r.replica.server.URL}
	r.replica.replicas = []string{r.replica.server.URL}
	r.client = r.clientOn(t, r.first.server.URL)
	return r
}

func (r *failoverRig) clientOn(t *testing.T, base string) *pagesClient {
	t.Helper()
	client, err := newPagesClient(base, r.link, r.state)
	if err != nil {
		t.Fatal(err)
	}
	client.replicas.now = func() time.Time {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.now
	}
	return client
}

func (r *failoverRig) advance(by time.Duration) {
	r.mu.Lock()
	r.now = r.now.Add(by)
	r.mu.Unlock()
}

func publishOne(t *testing.T, c *pagesClient, html string) (pageItem, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return c.publish(ctx, "Title", "", []pageFile{{path: "index.html", data: []byte(html)}})
}

func (r *failoverRig) learn(t *testing.T) {
	t.Helper()
	if _, err := r.client.list(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestPublishGoesToAReplicaWhileTheFirstServerAnswersAGatewayError(t *testing.T) {
	for _, status := range []int{http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout} {
		r := newFailoverRig(t)
		r.learn(t)
		r.first.answers(status)
		item, err := publishOne(t, r.client, "<h1>kept</h1>")
		if err != nil || item.Page == "" {
			t.Fatalf("publish with the first server at %d = %+v, %v", status, item, err)
		}
		if got := r.replica.pages[item.Page]["index.html"]; got != "<h1>kept</h1>" {
			t.Fatalf("the replica holds %q after a %d on the first server, want the page whole", got, status)
		}
	}
}

func TestPublishGoesToAReplicaWhenTheFirstServerIsUnreachable(t *testing.T) {
	r := newFailoverRig(t)
	r.learn(t)
	r.first.server.Close()
	item, err := publishOne(t, r.client, "<h1>over the network error</h1>")
	if err != nil || r.replica.pages[item.Page]["index.html"] != "<h1>over the network error</h1>" {
		t.Fatalf("publish with the first server closed = %+v, %v, replica %v", item, err, r.replica.pages)
	}
}

func TestAServerThatRanTheRequestIsNotRetriedElsewhere(t *testing.T) {
	r := newFailoverRig(t)
	r.learn(t)
	r.first.answers(http.StatusInternalServerError)
	before := r.replica.called()
	if _, err := publishOne(t, r.client, "<h1>x</h1>"); err == nil {
		t.Fatal("a 500 from the first server was answered by a replica, and the request had run")
	}
	if r.replica.called() != before {
		t.Fatal("the replica was asked after a 500, which is a refusal")
	}
	r.first.answers(http.StatusNotFound)
	if _, err := publishOne(t, r.client, "<h1>x</h1>"); err == nil || r.replica.called() != before {
		t.Fatalf("a 404 went on to the replica: %v", err)
	}
}

func TestTheDaemonStaysOnTheReplicaForAMinuteThenAsksTheFirstServerAgain(t *testing.T) {
	r := newFailoverRig(t)
	r.learn(t)
	r.first.answers(http.StatusServiceUnavailable)
	if _, err := publishOne(t, r.client, "<h1>one</h1>"); err != nil {
		t.Fatal(err)
	}
	r.first.answers(0)
	asked := r.first.called()
	if _, err := publishOne(t, r.client, "<h1>two</h1>"); err != nil {
		t.Fatal(err)
	}
	if r.first.called() != asked {
		t.Fatal("the first server was asked again inside the minute")
	}
	r.advance(pagesPrimaryRetry + time.Second)
	item, err := publishOne(t, r.client, "<h1>three</h1>")
	if err != nil || r.first.pages[item.Page]["index.html"] != "<h1>three</h1>" {
		t.Fatalf("after the minute the page should reach the first server again: %+v, %v", item, err)
	}
}

func TestEveryServerDownIsTheLastServersError(t *testing.T) {
	r := newFailoverRig(t)
	r.learn(t)
	r.first.answers(http.StatusBadGateway)
	r.replica.answers(http.StatusServiceUnavailable)
	_, err := publishOne(t, r.client, "<h1>x</h1>")
	if err == nil || reasonFor(err) != reasonPagesRefused {
		t.Fatalf("with every server down the publish should fail as the pages host refused: %v", err)
	}
}

func TestTheReplicaListIsKeptAcrossARestartAndFiltered(t *testing.T) {
	r := newFailoverRig(t)
	r.first.replicas = []string{
		r.replica.server.URL, r.replica.server.URL, r.first.server.URL,
		"ftp://elsewhere.example", "https://x.example/a/path", "https://user@x.example", "http://not-loopback.example", "", "https://ok.example/",
	}
	r.learn(t)
	raw, err := os.ReadFile(r.state)
	if err != nil {
		t.Fatalf("the list was not kept: %v", err)
	}
	var kept pagesReplicasFile
	if err := json.Unmarshal(raw, &kept); err != nil {
		t.Fatal(err)
	}
	if want := []string{r.replica.server.URL, "https://ok.example"}; len(kept.Replicas) != 2 || kept.Replicas[0] != want[0] || kept.Replicas[1] != want[1] {
		t.Fatalf("kept %v, want %v: the first server, a repeat, and an address of the wrong shape do not belong", kept.Replicas, want)
	}

	// A restart with the first server down still has the replica to go to.
	r.first.server.Close()
	restarted := r.clientOn(t, r.first.server.URL)
	item, err := publishOne(t, restarted, "<h1>after restart</h1>")
	if err != nil || r.replica.pages[item.Page]["index.html"] != "<h1>after restart</h1>" {
		t.Fatalf("a restarted daemon should still fail over: %+v, %v", item, err)
	}

	// A list learned from another deployment is not this one's.
	other := r.clientOn(t, r.replica.server.URL)
	if got := other.replicas.candidates(other.base); len(got) != 1 {
		t.Fatalf("candidates under another first server = %v, want that server alone", got)
	}
}

func TestAnAnswerThatNamesNoReplicasClearsTheList(t *testing.T) {
	r := newFailoverRig(t)
	r.learn(t)
	r.first.replicas = nil
	r.learn(t)
	if got := r.client.replicas.candidates(r.client.base); len(got) != 1 {
		t.Fatalf("candidates = %v after a list with no replicas", got)
	}
}
