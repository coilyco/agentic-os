package main

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// relayTimeout bounds one notification written to a harness, so a harness that
// stopped reading cannot stall the upstream's read loop.
const relayTimeout = 10 * time.Second

// relaySentinel names the throwaway feature that makes the harness-facing
// server send its own list-changed notification. The SDK exposes no direct send.
const relaySentinel = "aterm-relay-sentinel"

// progressRoute is the harness session and token an upstream progress token
// goes back to. ctx is the call's, so progress rides that call's stream.
type progressRoute struct {
	ctx     context.Context
	session *mcp.ServerSession
	token   any
}

// The list kinds a change can announce, replayed by name.
const (
	listTools     = "tools"
	listPrompts   = "prompts"
	listResources = "resources"
)

// relay carries one upstream's notifications to the harness-facing server. Of
// the server requests it relays only elicitation. Sampling and roots stay refused.
type relay struct {
	logf func(string, ...any)
	// toolsChanged drops the gateway's cached tool visibility.
	toolsChanged func()
	// elicits is set when the harness that started this upstream declared
	// elicitation, which the upstream is then told it may ask for.
	elicits bool

	// mu is never held across toolsChanged or an SDK call, so no handler waits
	// on a lock held during an upstream close.
	mu         sync.Mutex
	server     *mcp.Server
	upstream   *mcp.ClientSession
	routes     map[string]progressRoute
	issued     int
	subscribed map[string]bool
	// calls counts each harness session's tool calls in flight.
	calls map[*mcp.ServerSession]int
	// streams counts a session's open standalone streams, and missed holds the
	// list kinds that changed while it had none.
	streams map[string]int
	missed  map[string]map[string]bool
}

// bind connects the relay to the harness-facing server. Earlier notifications
// are dropped, since no harness has listed anything yet.
func (r *relay) bind(server *mcp.Server, upstream *mcp.ClientSession) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.server, r.upstream = server, upstream
}

func (r *relay) bound() (*mcp.Server, *mcp.ClientSession) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.server, r.upstream
}

// attach registers the handlers on the upstream client's options.
func (r *relay) attach(options *mcp.ClientOptions) {
	options.ToolListChangedHandler = func(context.Context, *mcp.ToolListChangedRequest) {
		r.toolsChanged()
		r.announce(listTools)
	}
	options.PromptListChangedHandler = func(context.Context, *mcp.PromptListChangedRequest) {
		r.announce(listPrompts)
	}
	options.ResourceListChangedHandler = func(context.Context, *mcp.ResourceListChangedRequest) {
		r.announce(listResources)
	}
	options.ResourceUpdatedHandler = func(_ context.Context, req *mcp.ResourceUpdatedNotificationRequest) {
		server, _ := r.bound()
		if server == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), relayTimeout)
		defer cancel()
		if err := server.ResourceUpdated(ctx, req.Params); err != nil {
			r.logf("gateway could not relay a resource update: %v", err)
		}
	}
	options.ProgressNotificationHandler = r.progress
	options.LoggingMessageHandler = r.logging
	if r.elicits {
		options.ElicitationHandler = r.elicit
	}
}

// fire sends every harness session one list-changed of a kind.
func (r *relay) fire(kind string) {
	server, _ := r.bound()
	if server == nil {
		return
	}
	switch kind {
	case listTools:
		server.AddTool(&mcp.Tool{Name: relaySentinel, InputSchema: map[string]any{"type": "object"}}, nil)
		server.RemoveTools(relaySentinel)
	case listPrompts:
		server.AddPrompt(&mcp.Prompt{Name: relaySentinel}, nil)
		server.RemovePrompts(relaySentinel)
	case listResources:
		server.AddResource(&mcp.Resource{Name: relaySentinel, URI: "aterm://" + relaySentinel}, nil)
		server.RemoveResources("aterm://" + relaySentinel)
	}
}

// announce fires a list change, and notes it for each session with no standalone
// stream open, since a notification sent before that stream opens is lost.
func (r *relay) announce(kind string) {
	server, _ := r.bound()
	if server == nil {
		return
	}
	var ids []string
	for session := range server.Sessions() {
		ids = append(ids, session.ID())
	}
	r.mu.Lock()
	live := map[string]bool{}
	for _, id := range ids {
		live[id] = true
		if r.streams[id] == 0 {
			if r.missed == nil {
				r.missed = map[string]map[string]bool{}
			}
			if r.missed[id] == nil {
				r.missed[id] = map[string]bool{}
			}
			r.missed[id][kind] = true
		}
	}
	for id := range r.missed {
		if !live[id] {
			delete(r.missed, id)
		}
	}
	r.mu.Unlock()
	r.fire(kind)
}

// streamOpened replays the kinds that changed while a session had no stream. It sends
// from a goroutine, since the stream's own write holds the lock the send needs.
func (r *relay) streamOpened(id string) {
	r.mu.Lock()
	if r.streams == nil {
		r.streams = map[string]int{}
	}
	r.streams[id]++
	kinds := r.missed[id]
	delete(r.missed, id)
	r.mu.Unlock()
	if len(kinds) == 0 {
		return
	}
	go func() {
		for kind := range kinds {
			r.fire(kind)
		}
	}()
}

func (r *relay) streamClosed(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.streams[id]--; r.streams[id] <= 0 {
		delete(r.streams, id)
	}
}

// watchStream wraps a harness's GET so the relay learns when its standalone
// stream is open, which is when the SDK first writes the response.
func (r *relay) watchStream(w http.ResponseWriter, session string) (watched http.ResponseWriter, done func()) {
	watch := &streamWatch{ResponseWriter: w, status: http.StatusOK, opened: func() { r.streamOpened(session) }}
	return watch, func() {
		if watch.counted {
			r.streamClosed(session)
		}
	}
}

// streamWatch calls opened on the first byte of a successful response.
type streamWatch struct {
	http.ResponseWriter
	status  int
	counted bool
	opened  func()
}

func (w *streamWatch) mark() {
	if !w.counted && w.status < http.StatusMultipleChoices {
		w.counted = true
		w.opened()
	}
}

func (w *streamWatch) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *streamWatch) Write(data []byte) (int, error) {
	n, err := w.ResponseWriter.Write(data)
	w.mark()
	return n, err
}

func (w *streamWatch) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
	w.mark()
}

func (w *streamWatch) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// enter counts a tool call in flight for its harness session until release.
func (r *relay) enter(session *mcp.ServerSession) (release func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.calls == nil {
		r.calls = map[*mcp.ServerSession]int{}
	}
	r.calls[session]++
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.calls[session]--; r.calls[session] <= 0 {
			delete(r.calls, session)
		}
	}
}

// elicit asks the one harness session with a call in flight. A request names no session,
// so none or two in flight is refused, since a form shown to the wrong seat is worse.
func (r *relay) elicit(ctx context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
	r.mu.Lock()
	var target *mcp.ServerSession
	ambiguous := false
	for session := range r.calls {
		ambiguous = ambiguous || target != nil
		target = session
	}
	r.mu.Unlock()
	switch {
	case ambiguous:
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidRequest, Message: "gateway: more than one harness session has a call in flight, so it cannot tell whom to ask"}
	case target == nil:
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidRequest, Message: "gateway: no harness tool call is in flight, so there is no one to ask"}
	}
	result, err := target.Elicit(ctx, req.Params)
	if err != nil {
		return nil, fmt.Errorf("gateway: the harness session could not be asked: %w", err)
	}
	return result, nil
}

// routeProgress swaps a harness call's token for an upstream one, since two
// sessions can both send 1. The release func ends the route with the call.
func (r *relay) routeProgress(ctx context.Context, session *mcp.ServerSession, token any) (string, func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.routes == nil {
		r.routes = map[string]progressRoute{}
	}
	r.issued++
	key := fmt.Sprintf("aterm-%d", r.issued)
	r.routes[key] = progressRoute{ctx: ctx, session: session, token: token}
	return key, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.routes, key)
	}
}

func (r *relay) progress(_ context.Context, req *mcp.ProgressNotificationClientRequest) {
	key, _ := req.Params.ProgressToken.(string)
	r.mu.Lock()
	route, ok := r.routes[key]
	r.mu.Unlock()
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(route.ctx, relayTimeout)
	defer cancel()
	err := route.session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
		ProgressToken: route.token, Progress: req.Params.Progress, Total: req.Params.Total, Message: req.Params.Message,
	})
	if err != nil {
		r.logf("gateway could not relay progress: %v", err)
	}
}

// logging sends a server's log message to every harness session. A session that
// never set a level gets none, which the SDK's Log applies.
func (r *relay) logging(_ context.Context, req *mcp.LoggingMessageRequest) {
	server, _ := r.bound()
	if server == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), relayTimeout)
	defer cancel()
	for session := range server.Sessions() {
		_ = session.Log(ctx, req.Params)
	}
}

// subscribe asks the upstream for a resource once, on the first harness
// subscribe, and keeps it until the upstream closes.
func (r *relay) subscribe(ctx context.Context, req *mcp.SubscribeRequest) error {
	_, upstream := r.bound()
	if upstream == nil {
		return fmt.Errorf("the upstream is not connected")
	}
	r.mu.Lock()
	if r.subscribed[req.Params.URI] {
		r.mu.Unlock()
		return nil
	}
	r.mu.Unlock()
	if err := upstream.Subscribe(ctx, &mcp.SubscribeParams{URI: req.Params.URI}); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.subscribed == nil {
		r.subscribed = map[string]bool{}
	}
	r.subscribed[req.Params.URI] = true
	return nil
}
