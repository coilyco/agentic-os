package main

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// elicitUpstream is a server whose tools ask the user for a name. `gather`
// holds two calls open until both have asked, so both are in flight at once.
func elicitUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "elicit-fake", Version: "1"}, nil)
	var arrived, tried atomic.Int32
	until := func(counter *atomic.Int32) {
		for deadline := time.Now().Add(10 * time.Second); counter.Load() < 2 && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
		}
	}
	ask := func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		text := ""
		answer, err := req.Session.Elicit(ctx, &mcp.ElicitParams{
			Message:         "Name?",
			RequestedSchema: map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}}},
		})
		if err != nil {
			text = "refused: " + err.Error()
		} else {
			text = fmt.Sprintf("answered: %v", answer.Content["name"])
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
	}
	server.AddTool(&mcp.Tool{Name: "ask", InputSchema: object}, ask)
	server.AddTool(&mcp.Tool{Name: "gather", InputSchema: object}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		arrived.Add(1)
		until(&arrived)
		result, err := ask(ctx, req)
		// Neither call returns until both have asked, or the first one's refusal
		// would end its call and leave the second the only one in flight.
		tried.Add(1)
		until(&tried)
		return result, err
	})
	httpServer := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil))
	t.Cleanup(httpServer.Close)
	return httpServer
}

// elicitHarness connects a harness that answers a form with "Kai" and records the
// message it was shown. A nil answers connects one that declares no elicitation.
func (h *appsHarness) elicitHarness(path string, asked chan<- string) *mcp.ClientSession {
	h.t.Helper()
	options := &mcp.ClientOptions{}
	if asked != nil {
		options.ElicitationHandler = func(_ context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
			asked <- req.Params.Message
			return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"name": "Kai"}}, nil
		}
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "elicit-harness", Version: "1"}, options)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: h.http.URL + path}, nil)
	if err != nil {
		h.t.Fatalf("connect %s: %v", path, err)
	}
	h.t.Cleanup(func() { _ = session.Close() })
	return session
}

func callText(session *mcp.ClientSession, tool string) string {
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool})
	if err != nil {
		return "error: " + err.Error()
	}
	return result.Content[0].(*mcp.TextContent).Text
}

func TestGatewayRoutesAnElicitationToTheOneSessionWithACallInFlight(t *testing.T) {
	upstream := elicitUpstream(t)
	h := newAppsHarness(t)
	path := h.register("fake", gatewaySpec{URL: upstream.URL}).Path
	callerAsked, bystanderAsked := make(chan string, 4), make(chan string, 4)
	caller := h.elicitHarness(path, callerAsked)
	h.elicitHarness(path, bystanderAsked)

	if got := callText(caller, "ask"); got != "answered: Kai" {
		t.Errorf("the call returned %q (the upstream was told it may elicit: %v)", got, h.d.gatewayServer(h.seat, "fake").relay.elicits)
	}
	if got := len(callerAsked); got != 1 {
		t.Errorf("the calling session was asked %d times, want 1", got)
	}
	if got := len(bystanderAsked); got != 0 {
		t.Errorf("a session with no call in flight was asked %d times", got)
	}
}

func TestGatewayRefusesAnElicitationWhenTwoSessionsHaveCallsInFlight(t *testing.T) {
	upstream := elicitUpstream(t)
	h := newAppsHarness(t)
	path := h.register("fake", gatewaySpec{URL: upstream.URL}).Path
	asked := make(chan string, 4)
	first, second := h.elicitHarness(path, asked), h.elicitHarness(path, asked)

	results := make(chan string, 2)
	for _, session := range []*mcp.ClientSession{first, second} {
		go func() { results <- callText(session, "gather") }()
	}
	for range 2 {
		select {
		case got := <-results:
			if !strings.HasPrefix(got, "refused:") || !strings.Contains(got, "more than one harness session") {
				t.Errorf("the call returned %q, want a refusal that names the ambiguity", got)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("a call never returned")
		}
	}
	if got := len(asked); got != 0 {
		t.Errorf("a session was shown a form it was never the one to answer, %d times", got)
	}
}

func TestGatewayDoesNotOfferElicitationWhenTheHarnessDeclaresNone(t *testing.T) {
	upstream := elicitUpstream(t)
	h := newAppsHarness(t)
	path := h.register("fake", gatewaySpec{URL: upstream.URL}).Path
	plain := h.elicitHarness(path, nil)

	if got := callText(plain, "ask"); !strings.HasPrefix(got, "refused:") {
		t.Errorf("the call returned %q, want the server to find elicitation unsupported", got)
	}
}

// openStream opens a harness session's standalone stream by hand and sends each
// line it reads on lines. The returned func closes it.
func openStream(t *testing.T, url, session string) (<-chan string, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Mcp-Session-Id", session)
	req.Header.Set("Mcp-Protocol-Version", gatewayProtocol)
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatalf("open the stream: %v", err)
	}
	lines := make(chan string, 64)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	return lines, func() { cancel(); _ = response.Body.Close() }
}

func sawLine(lines <-chan string, want string, within time.Duration) bool {
	timeout := time.After(within)
	for {
		select {
		case line, open := <-lines:
			if !open {
				return false
			}
			if strings.Contains(line, want) {
				return true
			}
		case <-timeout:
			return false
		}
	}
}

// noStreamHarness connects a harness that never opens its standalone stream, as
// one whose stream has not opened yet.
func (h *appsHarness) noStreamHarness(path string) *mcp.ClientSession {
	h.t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "late-stream", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: h.http.URL + path, DisableStandaloneSSE: true}, nil)
	if err != nil {
		h.t.Fatalf("connect %s: %v", path, err)
	}
	h.t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestGatewayReplaysAListChangeThatCameBeforeTheStreamOpened(t *testing.T) {
	server, upstream := relayUpstream(t)
	h := newAppsHarness(t)
	path := h.register("fake", gatewaySpec{URL: upstream.URL}).Path
	late := h.noStreamHarness(path)
	relay := h.d.gatewayServer(h.seat, "fake").relay

	// Change the list until the gateway has seen one, since the gateway's own
	// stream from the upstream may open after the first.
	for deadline := time.Now().Add(15 * time.Second); ; {
		server.AddTool(&mcp.Tool{Name: fmt.Sprint("noise-", time.Now().UnixNano()), InputSchema: object}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{}, nil
		})
		relay.mu.Lock()
		missed := relay.missed[late.ID()][listTools]
		relay.mu.Unlock()
		if missed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the gateway never noted a list change for a session with no stream")
		}
		time.Sleep(50 * time.Millisecond)
	}

	lines, closeStream := openStream(t, h.http.URL+path, late.ID())
	defer closeStream()
	if !sawLine(lines, "notifications/tools/list_changed", 10*time.Second) {
		t.Error("the stream opened and the list change it missed was never replayed")
	}
}

func TestGatewayReplaysNothingWhenTheStreamMissedNothing(t *testing.T) {
	_, upstream := relayUpstream(t)
	h := newAppsHarness(t)
	path := h.register("fake", gatewaySpec{URL: upstream.URL}).Path
	late := h.noStreamHarness(path)

	lines, closeStream := openStream(t, h.http.URL+path, late.ID())
	defer closeStream()
	if sawLine(lines, "list_changed", 500*time.Millisecond) {
		t.Error("a list change was replayed to a session that missed none")
	}
}
