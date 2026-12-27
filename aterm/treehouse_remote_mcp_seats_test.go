package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const rigConversation = "00000000-0000-4000-8000-0000000000aa"

// seatRig is a daemon that opened scratch-seat to remote MCP, fronted by its own handler
// or by a broker relay. The seat's claude transcript is a file the test grows.
type seatRig struct {
	r          *brokeredRig
	stream     *seatMCP
	front      *httptest.Server
	transcript string
	ledger     string
	home       string
}

func newSeatRig(t *testing.T, viaBroker bool) *seatRig {
	t.Helper()
	was := mcpWatchEvery
	mcpWatchEvery = 40 * time.Millisecond
	t.Cleanup(func() { mcpWatchEvery = was })
	r, ws := remoteRig(t, "scratch-seat")
	g := &seatRig{r: r, stream: r.d.treehouse.Load().remote.stream, home: t.TempDir(), ledger: filepath.Join(t.TempDir(), "ledger")}
	dir := filepath.Join(g.home, "projects", "p")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	g.transcript = filepath.Join(dir, rigConversation+".jsonl")
	var front http.Handler = g.stream
	if viaBroker {
		front = newBrokerFront(r, ws)
	}
	g.front = httptest.NewServer(front)
	t.Cleanup(g.front.Close)
	return g
}

// startSeat brings scratch-seat up with a ledger record that finds its transcript, which
// holds turn 1.
func (g *seatRig) startSeat(t *testing.T) {
	t.Helper()
	g.turn(t, 1)
	entry := ledgerEntry{Name: "scratch-seat", Role: "scratch", Identity: "Scratch", Seat: "claude", Cwd: "/", Conversation: rigConversation,
		Started: time.Now().Add(-time.Minute), Dirs: map[string]string{"CLAUDE_CONFIG_DIR": g.home}}
	if err := writeLedger(g.ledger, entry); err != nil {
		t.Fatal(err)
	}
	g.r.d.mu.Lock()
	g.r.d.ledgerDir = g.ledger
	g.r.d.mu.Unlock()
	scratchSeat(t, g.r.d)
}

// turn appends one prompt and its reply, "question n" and "answer n".
func (g *seatRig) turn(t *testing.T, n int) {
	t.Helper()
	ask, answer := fmt.Sprintf("00000000-0000-4000-8000-%012d", n*2), fmt.Sprintf("00000000-0000-4000-8000-%012d", n*2+1)
	lines := []string{
		fmt.Sprintf(`{"type":"user","uuid":"%s","parentUuid":null,"timestamp":"2026-12-27T07:%02d:01.000Z","isSidechain":false,"origin":{"kind":"human"},"promptSource":"typed","message":{"role":"user","content":"question %d"}}`, ask, n, n),
		fmt.Sprintf(`{"type":"assistant","uuid":"%s","parentUuid":"%s","timestamp":"2026-12-27T07:%02d:02.000Z","isSidechain":false,"message":{"id":"msg_%d","model":"claude-sonnet-5-5","role":"assistant","stop_reason":"end_turn","content":[{"type":"text","text":"answer %d"}]}}`, answer, ask, n, n, n),
	}
	f, err := os.OpenFile(g.transcript, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
}

// noticed waits until the watcher has read the transcript as it is now, so an update
// has been sent or stored whether or not a client is connected.
func (g *seatRig) noticed(t *testing.T, uri string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		now := g.stream.fingerprint(uri)
		g.stream.mu.Lock()
		seen := g.stream.seen[uri]
		g.stream.mu.Unlock()
		if seen == now {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the watcher never read %s as it is now:\n%s", uri, g.r.logs.String())
}

// flakyLink is the client's network: it signs requests, cuts or holds the standalone
// stream, and notes each resume's Last-Event-ID.
type flakyLink struct {
	token string

	mu      sync.Mutex
	open    io.Closer
	gate    chan struct{}
	resumed []string
	ended   chan struct{}
}

func (f *flakyLink) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+f.token)
	if req.Method != http.MethodGet {
		return http.DefaultTransport.RoundTrip(req)
	}
	f.mu.Lock()
	gate := f.gate
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if id := req.Header.Get("Last-Event-ID"); id != "" {
		f.resumed = append(f.resumed, id)
	}
	f.open = resp.Body
	if f.ended != nil {
		resp.Body = &endNote{ReadCloser: resp.Body, ended: f.ended}
	}
	return resp, nil
}

// endNote closes a channel when its stream stops, so a test sees the server end it.
type endNote struct {
	io.ReadCloser
	once  sync.Once
	ended chan struct{}
}

func (e *endNote) Read(p []byte) (int, error) {
	n, err := e.ReadCloser.Read(p)
	if err != nil {
		e.once.Do(func() { close(e.ended) })
	}
	return n, err
}

func (f *flakyLink) streaming() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.open != nil
}

// drop cuts the open stream as a dead radio would.
func (f *flakyLink) drop() {
	f.mu.Lock()
	body := f.open
	f.mu.Unlock()
	if body != nil {
		_ = body.Close()
	}
}

func (f *flakyLink) hold() {
	f.mu.Lock()
	f.gate = make(chan struct{})
	f.mu.Unlock()
}

func (f *flakyLink) release() {
	f.mu.Lock()
	close(f.gate)
	f.gate = nil
	f.mu.Unlock()
}

func (f *flakyLink) resumes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.resumed...)
}

type walkClient struct {
	cs      *mcp.ClientSession
	updates chan string
	lists   chan struct{}
	link    *flakyLink
}

// connect is the official SDK client, pinned to the protocol that resumes streams.
func (g *seatRig) connect(t *testing.T, ctx context.Context, link *flakyLink) *walkClient {
	t.Helper()
	w := &walkClient{updates: make(chan string, 32), lists: make(chan struct{}, 8), link: link}
	client := mcp.NewClient(&mcp.Implementation{Name: "walk", Version: "v0"}, &mcp.ClientOptions{
		ResourceUpdatedHandler: func(_ context.Context, req *mcp.ResourceUpdatedNotificationRequest) { w.updates <- req.Params.URI },
		ResourceListChangedHandler: func(context.Context, *mcp.ResourceListChangedRequest) {
			select {
			case w.lists <- struct{}{}:
			default:
			}
		},
	})
	cs, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: g.front.URL, HTTPClient: &http.Client{Transport: link}, MaxRetries: 5},
		&mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if err != nil {
		t.Fatalf("connect: %v\n%s", err, g.r.logs.String())
	}
	t.Cleanup(func() { _ = cs.Close() })
	w.cs = cs
	return w
}

func (g *seatRig) link(t *testing.T) *flakyLink {
	return &flakyLink{token: g.r.mcpToken(t, nil)}
}

func (w *walkClient) transcript(t *testing.T, ctx context.Context, offset string) transcriptDoc {
	t.Helper()
	uri := seatURI("scratch-seat", seatTranscriptPart)
	if offset != "" {
		uri += "?offset=" + offset
	}
	res, err := w.cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
	if err != nil || len(res.Contents) != 1 {
		t.Fatalf("read %s: %v %+v", uri, err, res)
	}
	var doc transcriptDoc
	if err := json.Unmarshal([]byte(res.Contents[0].Text), &doc); err != nil {
		t.Fatalf("transcript %q: %v", res.Contents[0].Text, err)
	}
	return doc
}

func itemTexts(items []transcriptItem) []string {
	var out []string
	for _, item := range items {
		out = append(out, item.Text)
	}
	return out
}

func awaitOn[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("no %s in 10 seconds", what)
		var zero T
		return zero
	}
}

// Acceptance (COI-5894): a client lists a seat, reads its transcript from an offset,
// subscribes, loses the stream mid-update, resumes and hears each update once.
func TestARemoteMCPClientResumesASubscriptionExactlyOnce(t *testing.T) {
	for name, viaBroker := range map[string]bool{"at the daemon": false, "through the broker link": true} {
		t.Run(name, func(t *testing.T) { resumesExactlyOnce(t, viaBroker) })
	}
}

func resumesExactlyOnce(t *testing.T, viaBroker bool) {
	g := newSeatRig(t, viaBroker)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	link := g.link(t)
	w := g.connect(t, ctx, link)

	// The seat is not up, so nothing is listed. It comes up once the client holds a stream.
	if res, err := w.cs.ListResources(ctx, nil); err != nil || len(res.Resources) != 0 {
		t.Fatalf("before the seat: %v %+v", err, res)
	}
	for deadline := time.Now().Add(5 * time.Second); !link.streaming() && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
	}
	g.startSeat(t)
	awaitOn(t, w.lists, "list_changed for the seat coming up")
	res, err := w.cs.ListResources(ctx, nil)
	if err != nil || len(res.Resources) != 2 {
		t.Fatalf("listed: %v %+v", err, res)
	}
	uri := seatURI("scratch-seat", seatTranscriptPart)

	first := w.transcript(t, ctx, "")
	if got := strings.Join(itemTexts(first.Items), "|"); got != "question 1|answer 1" || first.Cursor == "" {
		t.Fatalf("the first read: %q cursor %q", got, first.Cursor)
	}
	if err := w.cs.Subscribe(ctx, &mcp.SubscribeParams{URI: uri}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	g.turn(t, 2)
	if got := awaitOn(t, w.updates, "the first update"); got != uri {
		t.Fatalf("update for %s", got)
	}

	// The stream drops, and the transcript moves while no stream is open.
	link.hold()
	link.drop()
	g.turn(t, 3)
	g.noticed(t, uri)
	time.Sleep(150 * time.Millisecond)
	link.release()
	if got := awaitOn(t, w.updates, "the update sent while the stream was down"); got != uri {
		t.Fatalf("update for %s", got)
	}
	if ids := link.resumes(); len(ids) == 0 {
		t.Fatal("the client never resumed with a Last-Event-ID")
	}

	g.turn(t, 4)
	awaitOn(t, w.updates, "the update after the resume")
	time.Sleep(500 * time.Millisecond)
	select {
	case extra := <-w.updates:
		t.Fatalf("an update came twice or unasked: %s\n%s", extra, g.r.logs.String())
	default:
	}

	// Reading from the offset the first read returned gives each later item once.
	later := w.transcript(t, ctx, first.Cursor)
	if got := strings.Join(itemTexts(later.Items), "|"); got != "question 2|answer 2|question 3|answer 3|question 4|answer 4" {
		t.Fatalf("from the offset: %q", got)
	}
	if again := w.transcript(t, ctx, later.Cursor); len(again.Items) != 0 {
		t.Fatalf("a read from the new offset repeated %q", itemTexts(again.Items))
	}
}

// The daemon holds every request to the owner's token, a stream's included, and a seat
// the owner did not open is not there to read or call.
func TestTheRemoteMCPStreamHoldsTheOwnersGrant(t *testing.T) {
	g := newSeatRig(t, false)
	g.startSeat(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"walk","version":"v0"}}}`
	for name, token := range map[string]string{
		"no token":      "",
		"another owner": g.r.mcpToken(t, func(c map[string]any) { c["sub"] = "acct_01HZX3K9Q7ZZ" }),
		"no passkey":    g.r.mcpToken(t, func(c map[string]any) { c["acr"] = "basic" }),
		"an app token":  g.r.mcpToken(t, func(c map[string]any) { c["use"] = "access" }),
	} {
		req, _ := http.NewRequest(http.MethodPost, g.front.URL, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s: status %d", name, resp.StatusCode)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	w := g.connect(t, ctx, g.link(t))
	if _, err := w.cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: seatURI("prod-director", "")}); err == nil {
		t.Fatal("a seat the owner did not open could be read")
	}
	called, err := w.cs.CallTool(ctx, &mcp.CallToolParams{Name: "session_status", Arguments: map[string]any{"to": "prod-director"}})
	if err != nil || !called.IsError {
		t.Fatalf("a seat not opened: %v %+v", err, called)
	}
	called, err = w.cs.CallTool(ctx, &mcp.CallToolParams{Name: "session_status", Arguments: map[string]any{"to": "scratch-seat"}})
	if err != nil || called.IsError || !strings.HasPrefix(called.Content[0].(*mcp.TextContent).Text, "scratch-seat is ") {
		t.Fatalf("an opened seat: %v %+v", err, called)
	}
}

// A stream ends when its token does, so the client resumes on a fresh one.
func TestTheRemoteMCPStreamEndsWithItsToken(t *testing.T) {
	g := newSeatRig(t, false)
	g.startSeat(t)
	link := &flakyLink{token: g.r.mcpToken(t, func(c map[string]any) { c["exp"] = time.Now().Add(2 * time.Second).Unix() }), ended: make(chan struct{})}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	g.connect(t, ctx, link)
	select {
	case <-link.ended:
	case <-time.After(8 * time.Second):
		t.Fatalf("the stream outlived its token:\n%s", g.r.logs.String())
	}
}
