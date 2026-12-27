package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The daemon's own MCP server for a user's remote client (COI-5894): opened seats and
// their transcripts as resources, resumable through an event store held beside the seats.
const (
	seatScheme, seatHost = "treehouse", "seats"
	seatTranscriptPart   = "transcript"
	seatMIME             = "application/json"
	// mcpSessionIdle reclaims a session no request has touched, with its stored events.
	mcpSessionIdle = 30 * time.Minute
)

// mcpWatchEvery is how often the roster and each subscribed resource are read. A test
// shortens it.
var mcpWatchEvery = time.Second

// resumableVersions are the protocol versions that resume a stream by Last-Event-ID.
// 2026-07-28 and later drop it (SEP-2575), so the server does not offer them.
func resumableVersions() []string {
	var kept []string
	for _, v := range mcp.SupportedProtocolVersions() {
		if v < "2026-07-28" {
			kept = append(kept, v)
		}
	}
	return kept
}

func seatURI(name, part string) string {
	u := url.URL{Scheme: seatScheme, Host: seatHost, Path: "/" + name}
	if part != "" {
		u.Path += "/" + part
	}
	return u.String()
}

// parseSeatURI splits treehouse://seats/<name>[/transcript][?query].
func parseSeatURI(raw string) (name, part string, query url.Values, ok bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != seatScheme || u.Host != seatHost || u.Fragment != "" {
		return "", "", nil, false
	}
	name, part, _ = strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
	if name == "" || (part != "" && part != seatTranscriptPart) {
		return "", "", nil, false
	}
	return name, part, u.Query(), true
}

// seatMCP serves the opened seats as MCP resources.
type seatMCP struct {
	r       *remoteMCP
	server  *mcp.Server
	handler *mcp.StreamableHTTPHandler

	mu sync.Mutex
	// listed are the seats whose resources the server holds now.
	listed map[string]bool
	// subs is what each live session subscribed to, and seen what each watched resource
	// read as at the last look, so a change is announced once.
	subs map[*mcp.ServerSession]map[string]bool
	seen map[string]string
}

func newSeatMCP(r *remoteMCP) *seatMCP {
	m := &seatMCP{r: r, listed: map[string]bool{}, subs: map[*mcp.ServerSession]map[string]bool{}, seen: map[string]string{}}
	m.server = mcp.NewServer(&mcp.Implementation{Name: "treehouse-daemon", Version: "v1"}, &mcp.ServerOptions{
		Instructions: "The seats this machine's owner opened to remote calls are resources: read one for its state, " +
			"read its transcript from an offset (the cursor the last read returned), and subscribe to hear when either changes. " +
			"send_message types into a seat and session_status reads it in one sentence.",
		Capabilities:              &mcp.ServerCapabilities{Resources: &mcp.ResourceCapabilities{ListChanged: true, Subscribe: true}},
		SubscribeHandler:          m.subscribe,
		UnsubscribeHandler:        m.unsubscribe,
		SupportedProtocolVersions: resumableVersions(),
	})
	m.server.AddResourceTemplate(&mcp.ResourceTemplate{
		Name:        "seat transcript",
		Description: "A seat's conversation, oldest first. offset is the cursor a previous read returned, before pages back, limit bounds the page.",
		MIMEType:    seatMIME,
		URITemplate: seatScheme + "://" + seatHost + "/{name}/" + seatTranscriptPart + "{?offset,before,limit}",
	}, m.read)
	mcp.AddTool(m.server, &mcp.Tool{
		Name:        "send_message",
		Description: "Type a message into one of the opened seats. It returns at once with queued, held or delivered.",
	}, m.sendTool)
	mcp.AddTool(m.server, &mcp.Tool{
		Name:        "session_status",
		Description: "Read one of the opened seats in one sentence: busy, idle, or waiting on a question, and what it last said.",
	}, m.statusTool)
	m.handler = mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return m.server }, &mcp.StreamableHTTPOptions{
		EventStore:     mcp.NewMemoryEventStore(nil),
		SessionTimeout: mcpSessionIdle,
	})
	return m
}

// start lists the seats that are up now and keeps the list and the subscriptions current
// until ctx ends.
func (m *seatMCP) start(ctx context.Context) {
	m.syncSeats()
	go m.watch(ctx)
}

// ServeHTTP holds every request, a resuming GET included, to the owner's token, and ends
// it when the token does so the client resumes on a fresh one.
func (m *seatMCP) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	token, found := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	var exp time.Time
	var err error
	if found {
		exp, err = m.r.verify(req.Context(), token)
	} else {
		err = errors.New("is missing")
	}
	if err != nil {
		m.r.d.logf("refused a remote MCP %s: the token %v", req.Method, err)
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		http.Error(w, "This machine refused the call: the sign-in it carried is not valid here.", http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithDeadline(req.Context(), exp)
	defer cancel()
	m.handler.ServeHTTP(w, req.WithContext(ctx))
}

// open is a seat the owner opened that is running, nil otherwise. A seat not opened
// reads as absent, so a caller learns nothing of it.
func (m *seatMCP) open(name string) *ptySession {
	if !slices.Contains(m.r.seats, name) {
		return nil
	}
	return m.r.d.session(name)
}

type seatResource struct {
	Name         string `json:"name"`
	Role         string `json:"role"`
	Identity     string `json:"identity"`
	State        string `json:"state"`
	QuietSeconds int    `json:"quiet_seconds"`
	Summary      string `json:"summary"`
	Transcript   string `json:"transcript"`
}

type transcriptDoc struct {
	Seat   string           `json:"seat"`
	Reader string           `json:"reader,omitempty"`
	Items  []transcriptItem `json:"items"`
	// Cursor is the offset to read from next. A tool step still running is held back, so
	// it comes again, finished, under the same id.
	Cursor string `json:"cursor"`
	Older  string `json:"older,omitempty"`
	More   bool   `json:"more,omitempty"`
}

// read answers resources/read for a seat or its transcript.
func (m *seatMCP) read(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
	uri := req.Params.URI
	name, part, query, ok := parseSeatURI(uri)
	if !ok {
		return nil, mcp.ResourceNotFoundError(uri)
	}
	s := m.open(name)
	if s == nil {
		return nil, mcp.ResourceNotFoundError(uri)
	}
	var doc any
	if part == "" {
		v := s.view()
		st := s.status(defaultStatusLines)
		doc = seatResource{Name: s.name, Role: v.Role, Identity: v.Identity, State: st.State, QuietSeconds: st.QuietSeconds,
			Summary: statusSentence(st), Transcript: seatURI(s.name, seatTranscriptPart)}
	} else {
		limit, _ := strconv.Atoi(query.Get("limit"))
		reply, err := m.r.d.transcriptOfSeat(s, transcriptRequest{Limit: limit, Since: query.Get("offset"), Before: query.Get("before")})
		if err != nil {
			// The reason only: the error text can name a file on this machine.
			return nil, fmt.Errorf("the transcript of %s cannot be read: %s", s.name, firstNonEmpty(reasonFor(err), "unavailable"))
		}
		doc = transcriptDoc{Seat: s.name, Reader: reply.Reader, Items: reply.Items, Cursor: reply.Cursor, Older: reply.Older, More: reply.More}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: seatMIME, Text: string(raw)}}}, nil
}

type seatSendInput struct {
	To      string `json:"to" jsonschema:"the seat's session name, as the resource list names it"`
	Message string `json:"message" jsonschema:"what to type into the seat"`
}

type seatStatusInput struct {
	To string `json:"to" jsonschema:"the seat's session name, as the resource list names it"`
}

func (m *seatMCP) sendTool(_ context.Context, _ *mcp.CallToolRequest, in seatSendInput) (*mcp.CallToolResult, any, error) {
	ok, text := m.r.act("send_message", in.To, in.Message)
	return toolText(text, !ok), nil, nil
}

func (m *seatMCP) statusTool(_ context.Context, _ *mcp.CallToolRequest, in seatStatusInput) (*mcp.CallToolResult, any, error) {
	ok, text := m.r.act("session_status", in.To, "")
	return toolText(text, !ok), nil, nil
}

// toolText is a refusal the model reads, not a protocol error.
func toolText(text string, isError bool) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}, IsError: isError}
}

// subscribe records a subscription and takes the baseline the next change is told
// against, so the first announcement is a change and not the state at subscribe.
func (m *seatMCP) subscribe(_ context.Context, req *mcp.SubscribeRequest) error {
	uri := req.Params.URI
	name, _, _, ok := parseSeatURI(uri)
	if !ok || m.open(name) == nil {
		return mcp.ResourceNotFoundError(uri)
	}
	baseline := m.fingerprint(uri)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.subs[req.Session] == nil {
		m.subs[req.Session] = map[string]bool{}
	}
	m.subs[req.Session][uri] = true
	if _, held := m.seen[uri]; !held {
		m.seen[uri] = baseline
	}
	return nil
}

func (m *seatMCP) unsubscribe(_ context.Context, req *mcp.UnsubscribeRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.subs[req.Session], req.Params.URI)
	if len(m.subs[req.Session]) == 0 {
		delete(m.subs, req.Session)
	}
	m.forgetUnwatched()
	return nil
}

// forgetUnwatched drops the baseline of a resource nobody subscribes to, so a later
// subscriber starts from its state then. The caller holds mu.
func (m *seatMCP) forgetUnwatched() {
	watched := map[string]bool{}
	for _, uris := range m.subs {
		for uri := range uris {
			watched[uri] = true
		}
	}
	for uri := range m.seen {
		if !watched[uri] {
			delete(m.seen, uri)
		}
	}
}

// fingerprint is what a resource reads as, equal while it has not changed. Quiet seconds
// never count, so a seat is its state and a transcript its newest cursor and file time.
func (m *seatMCP) fingerprint(uri string) string {
	name, part, _, ok := parseSeatURI(uri)
	if !ok {
		return "gone"
	}
	s := m.open(name)
	if s == nil {
		return "gone"
	}
	if part == "" {
		v := s.view()
		return v.State + "/" + v.TUI
	}
	reply, err := m.r.d.transcriptOfSeat(s, transcriptRequest{Limit: 1})
	if err != nil {
		return "unreadable/" + reasonFor(err)
	}
	return reply.Cursor + "@" + reply.UpdatedAt.UTC().Format(time.RFC3339Nano)
}

// watch keeps the roster and the subscribed resources current until ctx ends.
func (m *seatMCP) watch(ctx context.Context) {
	defer m.r.d.guard("remote MCP watcher")
	ticker := time.NewTicker(mcpWatchEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.syncSeats()
			m.announce(ctx)
		}
	}
}

// syncSeats makes the server's resources the opened seats that are running. The SDK
// sends one list_changed for a burst of adds and removes.
func (m *seatMCP) syncSeats() {
	live := map[string]bool{}
	for _, name := range m.r.seats {
		if m.r.d.session(name) != nil {
			live[name] = true
		}
	}
	var add, drop []string
	m.mu.Lock()
	for name := range live {
		if !m.listed[name] {
			add = append(add, name)
			m.listed[name] = true
		}
	}
	for name := range m.listed {
		if !live[name] {
			drop = append(drop, name)
			delete(m.listed, name)
		}
	}
	m.mu.Unlock()
	sort.Strings(add)
	sort.Strings(drop)
	for _, name := range drop {
		m.server.RemoveResources(seatURI(name, ""), seatURI(name, seatTranscriptPart))
	}
	for _, name := range add {
		m.server.AddResource(&mcp.Resource{
			Name: name, Description: "One opened seat: its role, state and last words.", MIMEType: seatMIME, URI: seatURI(name, ""),
		}, m.read)
		m.server.AddResource(&mcp.Resource{
			Name: name + " transcript", Description: "The seat's conversation, oldest first. Read it from an offset.", MIMEType: seatMIME, URI: seatURI(name, seatTranscriptPart),
		}, m.read)
	}
}

// announce sends resources/updated for each subscribed resource that changed since the
// last look, once per change, to every session that subscribed.
func (m *seatMCP) announce(ctx context.Context) {
	live := map[*mcp.ServerSession]bool{}
	for ss := range m.server.Sessions() {
		live[ss] = true
	}
	m.mu.Lock()
	for ss := range m.subs {
		if !live[ss] {
			delete(m.subs, ss)
		}
	}
	m.forgetUnwatched()
	var uris []string
	for uri := range m.seen {
		uris = append(uris, uri)
	}
	m.mu.Unlock()
	sort.Strings(uris)
	for _, uri := range uris {
		now := m.fingerprint(uri)
		m.mu.Lock()
		before, held := m.seen[uri]
		if held {
			m.seen[uri] = now
		}
		m.mu.Unlock()
		if held && before != now {
			if err := m.server.ResourceUpdated(ctx, &mcp.ResourceUpdatedNotificationParams{URI: uri}); err != nil {
				m.r.d.logf("could not announce a remote MCP resource update: %v", err)
			}
		}
	}
}
