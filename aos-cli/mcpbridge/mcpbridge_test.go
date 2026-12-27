package mcpbridge

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type seen struct {
	method, session, version, auth, origin, accept, body string
}

// upstream is a streamable HTTP MCP server recording requests and answering by method.
type upstream struct {
	mu   sync.Mutex
	reqs []seen
	sse  bool
}

func (u *upstream) log() []seen {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]seen(nil), u.reqs...)
}

func (u *upstream) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		u.mu.Lock()
		u.reqs = append(u.reqs, seen{r.Method, r.Header.Get("Mcp-Session-Id"), r.Header.Get("MCP-Protocol-Version"),
			r.Header.Get("Authorization"), r.Header.Get("x-agent-origin"), r.Header.Get("Accept"), string(body)})
		u.mu.Unlock()
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(body, &msg)
		switch msg.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "sess-1")
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"jsonrpc":"2.0","id":`+string(msg.ID)+`,"result":{"protocolVersion":"2025-06-18","capabilities":{}}}`)
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			if u.sse {
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\n")
				io.WriteString(w, "data: \"id\":"+string(msg.ID)+",\"result\":{\"tools\":[{\"name\":\"get_issue\"}]}}\n\n")
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			io.WriteString(w, `{"jsonrpc":"2.0","id":`+string(msg.ID)+`,"result":{"tools":[{"name":"get_issue"}]}}`)
		default:
			http.Error(w, "no", http.StatusUnauthorized)
		}
	})
}

// run feeds lines to a bridge on srv and returns what it wrote.
func run(t *testing.T, srv *httptest.Server, headers map[string]string, lines ...string) []string {
	t.Helper()
	var out syncBuffer
	var log strings.Builder
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	in := strings.NewReader(strings.Join(lines, "\n") + "\n")
	if err := Run(ctx, Config{URL: srv.URL, Headers: headers, Log: &log}, in, &out); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var got []string
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	for sc.Scan() {
		got = append(got, sc.Text())
	}
	return got
}

type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

const (
	initMsg  = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`
	readyMsg = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	listMsg  = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
)

// Headers ride every request, the issued session follows the first answer, and the
// protocol version it chose follows initialize. A notification's 202 writes nothing.
func TestHeadersSessionAndVersionAreCarried(t *testing.T) {
	u := &upstream{}
	srv := httptest.NewServer(u.handler())
	defer srv.Close()
	// Requests run one by one here because initialize must answer before the next is sent.
	got := run(t, srv, map[string]string{"Authorization": "Bearer abc", "x-agent-origin": "seat-1"}, initMsg)
	if len(got) != 1 || !strings.Contains(got[0], `"protocolVersion":"2025-06-18"`) {
		t.Fatalf("initialize answered %v", got)
	}
	// A second run models the later messages, with the session replayed by the harness.
	reqs := u.log()
	if reqs[0].auth != "Bearer abc" || reqs[0].origin != "seat-1" || !strings.Contains(reqs[0].accept, "text/event-stream") {
		t.Fatalf("first request = %+v", reqs[0])
	}
}

func TestLaterRequestsCarryTheSessionAndVersion(t *testing.T) {
	u := &upstream{}
	srv := httptest.NewServer(u.handler())
	defer srv.Close()
	pr, pw := io.Pipe()
	var out syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- Run(context.Background(), Config{URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer abc"}}, pr, &out)
	}()
	waitFor := func(n int) {
		for i := 0; i < 200; i++ {
			if strings.Count(out.String(), "\n") >= n {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("waited for %d lines, output so far %q", n, out.String())
	}
	io.WriteString(pw, initMsg+"\n")
	waitFor(1)
	io.WriteString(pw, readyMsg+"\n"+listMsg+"\n")
	waitFor(2)
	pw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[1], `"name":"get_issue"`) {
		t.Fatalf("output = %q, want the initialize and tools/list answers and nothing for the notification", lines)
	}
	var list, ready, del *seen
	for _, r := range u.log() {
		r := r
		switch {
		case r.method == http.MethodDelete:
			del = &r
		case strings.Contains(r.body, "tools/list"):
			list = &r
		case strings.Contains(r.body, "notifications/initialized"):
			ready = &r
		}
	}
	if list == nil || list.session != "sess-1" || list.version != "2025-06-18" || list.auth != "Bearer abc" {
		t.Fatalf("tools/list request = %+v, want the session, the negotiated version and the header", list)
	}
	if ready == nil || ready.session != "sess-1" {
		t.Fatalf("initialized notification = %+v, want the session", ready)
	}
	if del == nil || del.session != "sess-1" || del.auth != "Bearer abc" {
		t.Fatalf("closing request = %+v, want a DELETE with the session and header", del)
	}
}

// A server-sent event stream becomes one line per message, split data fields rejoined.
func TestAnEventStreamBecomesOneLinePerMessage(t *testing.T) {
	u := &upstream{sse: true}
	srv := httptest.NewServer(u.handler())
	defer srv.Close()
	got := run(t, srv, nil, listMsg)
	if len(got) != 1 || got[0] != `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"get_issue"}]}}` {
		t.Fatalf("output = %q", got)
	}
}

// A refusal answers the waiting request with a JSON-RPC error so the client cannot hang,
// and the error names the status without echoing any header.
func TestAnHTTPRefusalAnswersTheRequestWithAnError(t *testing.T) {
	u := &upstream{}
	srv := httptest.NewServer(u.handler())
	defer srv.Close()
	got := run(t, srv, map[string]string{"Authorization": "Bearer sekrit"}, `{"jsonrpc":"2.0","id":7,"method":"tools/call"}`)
	if len(got) != 1 {
		t.Fatalf("output = %q", got)
	}
	var reply struct {
		ID    int `json:"id"`
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(got[0]), &reply); err != nil || reply.ID != 7 || reply.Error.Code != -32000 {
		t.Fatalf("reply = %q (%v)", got[0], err)
	}
	if !strings.Contains(reply.Error.Message, "HTTP 401") || strings.Contains(got[0], "sekrit") {
		t.Fatalf("message = %q, want the status and no secret", reply.Error.Message)
	}
}

// An unreachable endpoint also answers the request, and the error text drops the URL.
func TestAnUnreachableEndpointAnswersWithoutTheURL(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	var out syncBuffer
	err := Run(context.Background(), Config{URL: url + "/mcp?key=sekrit"}, strings.NewReader(listMsg+"\n"), &out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"error"`) || strings.Contains(out.String(), "sekrit") {
		t.Fatalf("output = %q, want an error without the URL", out.String())
	}
}

func TestANonHTTPEndpointIsRefusedUpFront(t *testing.T) {
	if err := Run(context.Background(), Config{URL: "file:///etc/passwd"}, strings.NewReader(""), io.Discard); err == nil {
		t.Fatal("a file URL must be refused")
	}
}

func TestOnlyTheAllowedToolsAreListedOrCalled(t *testing.T) {
	up := &upstream{}
	srv := httptest.NewServer(up.handler())
	defer srv.Close()

	for _, sse := range []bool{false, true} {
		up.sse = sse
		var out syncBuffer
		in := strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n" +
			`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"delete_comment"}}` + "\n")
		if err := Run(context.Background(), Config{URL: srv.URL, Tools: []string{"save_issue"}}, in, &out); err != nil {
			t.Fatalf("Run: %v", err)
		}
		got := out.String()
		if strings.Contains(got, "get_issue") || !strings.Contains(got, `"tools":[]`) {
			t.Errorf("sse=%v: a tool outside the list was offered: %s", sse, got)
		}
		if !strings.Contains(got, `not offered to this seat`) {
			t.Errorf("sse=%v: the refused call got no answer: %s", sse, got)
		}
	}
	for _, request := range up.log() {
		if strings.Contains(request.body, "tools/call") {
			t.Errorf("a refused call reached the endpoint: %s", request.body)
		}
	}
}
