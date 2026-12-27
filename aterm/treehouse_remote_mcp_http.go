package main

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// The broker's carrier for the resumable MCP stream (COI-5894): an HTTP request in,
// head, data and end messages back. See references/treehouse-broker.md.
const (
	remoteHTTPFeature = "mcp-http"
	// mcpHTTPMaxCalls bounds the requests open at once on one link, streams included.
	mcpHTTPMaxCalls = 16
	// mcpHTTPChunk is the most one data message carries.
	mcpHTTPChunk = 256 << 10
	// mcpHTTPBody bounds a request body. A tool call and its arguments are far smaller.
	mcpHTTPBody = 1 << 20
)

// mcpHTTPForwarded are the request headers the daemon reads. Authorization is not one:
// the token comes in its own field, so a header cannot carry another.
var mcpHTTPForwarded = []string{"Accept", "Content-Type", "Mcp-Session-Id", "Mcp-Protocol-Version", "Last-Event-ID"}

// mcpHTTPStart takes one relayed request from the read loop, so the duplicate and
// capacity checks are ordered, and runs it on its own goroutine.
func (s *brokerSession) mcpHTTPStart(ctx context.Context, m brokerMsg) {
	r := s.link.remote
	if r == nil || r.stream == nil {
		s.tunnelRefuse(ctx, m.Call, http.StatusServiceUnavailable, "This machine does not take remote calls.")
		return
	}
	callCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	_, dup := s.tunnels[m.Call]
	full := len(s.tunnels) >= mcpHTTPMaxCalls
	if !dup && !full {
		if s.tunnels == nil {
			s.tunnels = map[string]context.CancelFunc{}
		}
		s.tunnels[m.Call] = cancel
	}
	s.mu.Unlock()
	if dup || full {
		cancel()
		s.tunnelRefuse(ctx, m.Call, http.StatusTooManyRequests, "Too many remote calls are open on this machine.")
		return
	}
	go func() {
		defer s.link.d.guard("remote MCP stream")
		defer func() {
			s.mu.Lock()
			delete(s.tunnels, m.Call)
			s.mu.Unlock()
			cancel()
		}()
		s.mcpHTTP(callCtx, r.stream, m)
	}()
}

// mcpHTTPCancel ends a relayed request the broker no longer waits on.
func (s *brokerSession) mcpHTTPCancel(call string) {
	s.mu.Lock()
	cancel := s.tunnels[call]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *brokerSession) tunnelRefuse(ctx context.Context, call string, status int, text string) {
	w := &tunnelWriter{s: s, ctx: ctx, call: call, header: http.Header{"Content-Type": {"text/plain"}}}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(text))
	w.finish()
}

// mcpHTTP runs one relayed request through the handler.
func (s *brokerSession) mcpHTTP(ctx context.Context, h http.Handler, m brokerMsg) {
	w := &tunnelWriter{s: s, ctx: ctx, call: m.Call, header: http.Header{}}
	defer w.finish()
	method := strings.ToUpper(m.Method)
	if !slices.Contains([]string{http.MethodGet, http.MethodPost, http.MethodDelete}, method) {
		w.fail(http.StatusMethodNotAllowed, "Only GET, POST and DELETE are served.")
		return
	}
	if len(m.Data) > mcpHTTPBody {
		w.fail(http.StatusRequestEntityTooLarge, "The request is too large.")
		return
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://treehouse.invalid/mcp", strings.NewReader(m.Data))
	if err != nil {
		w.fail(http.StatusBadRequest, "The request could not be read.")
		return
	}
	for _, name := range mcpHTTPForwarded {
		for key, value := range m.Headers {
			if strings.EqualFold(key, name) {
				req.Header.Set(name, value)
			}
		}
	}
	if m.Token != "" {
		req.Header.Set("Authorization", "Bearer "+m.Token)
	}
	h.ServeHTTP(w, req)
}

// tunnelWriter is the response of one relayed request, written out as messages.
type tunnelWriter struct {
	s      *brokerSession
	ctx    context.Context
	call   string
	header http.Header

	mu      sync.Mutex
	started bool
	dead    bool
}

func (w *tunnelWriter) Header() http.Header { return w.header }

func (w *tunnelWriter) WriteHeader(status int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.head(status)
}

// head sends the status line once. The caller holds mu.
func (w *tunnelWriter) head(status int) {
	if w.started {
		return
	}
	w.started = true
	headers := make(map[string]string, len(w.header))
	for name, values := range w.header {
		headers[name] = strings.Join(values, ", ")
	}
	w.send(brokerMsg{Type: "treehouse.reg.mcp-http-head.v1", Call: w.call, Status: status, Headers: headers})
}

// send writes one message and marks the response dead when the link refuses it, so the
// handler's next write fails and it stops.
func (w *tunnelWriter) send(m brokerMsg) {
	if err := w.s.send(w.ctx, m); err != nil {
		w.dead = true
	}
}

func (w *tunnelWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.head(http.StatusOK)
	if w.dead {
		return 0, io.ErrClosedPipe
	}
	for sent := 0; sent < len(p); {
		end := min(sent+mcpHTTPChunk, len(p))
		// A cut inside a character would reach the broker as U+FFFD, since data is JSON.
		for end < len(p) && end > sent+1 && !utf8.RuneStart(p[end]) {
			end--
		}
		w.send(brokerMsg{Type: "treehouse.reg.mcp-http-data.v1", Call: w.call, Data: string(p[sent:end])})
		if w.dead {
			return sent, io.ErrClosedPipe
		}
		sent = end
	}
	return len(p), nil
}

// Flush is a no-op, since each Write is already on the link. The SDK checks for it before
// it will hold a stream open.
func (w *tunnelWriter) Flush() {}

// fail answers a request the daemon would not run.
func (w *tunnelWriter) fail(status int, text string) {
	w.header.Set("Content-Type", "text/plain")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(text))
}

// finish ends the response, sending a head first if the handler wrote nothing.
func (w *tunnelWriter) finish() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.head(http.StatusOK)
	w.send(brokerMsg{Type: "treehouse.reg.mcp-http-end.v1", Call: w.call})
}
