package main

// Resolves a transcript ref to its live title and status with the user's own sign-in
// (COI-4760). The frame: tooling-aterm-client/references/link-resolve.md.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	linkResolveFeature = "link-resolve"
	linkConfigEnv      = "ATERM_LINKS_CONFIG"
	linkSourceLinear   = "linear"
	linkBatch          = 20
	linkParallel       = 4

	linkOK          = "ok"
	linkNotFound    = "not_found"
	linkNoAccess    = "no_access"
	linkUnavailable = "unavailable"

	reasonNotConfigured = "not_configured"
	reasonTooManyRefs   = "too_many_refs"
)

// A variable so a test need not wait it out.
var linkWait = 10 * time.Second

// linkCloseWait is how long a stopping daemon gives a connector to end its session.
const linkCloseWait = 2 * time.Second

var (
	linearURLKey  = regexp.MustCompile(`/issue/([A-Za-z][A-Za-z0-9_]*-[0-9]+)(?:[/?#]|$)`)
	linearBareKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*-[0-9]+$`)
	// What Go's RE2 reads differently from JavaScript, or JavaScript not at all.
	unportablePattern = regexp.MustCompile(`\(\?[^:]|\[\[:|\\[^bBdDwWsSnrt\W_]`)
)

type linkPattern struct {
	Source  string `json:"source"`
	Pattern string `json:"pattern"`
}

type linkStatus struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type linkResult struct {
	Ref      string      `json:"ref"`
	Source   string      `json:"source"`
	Key      string      `json:"key,omitempty"`
	State    string      `json:"state"`
	URL      string      `json:"url,omitempty"`
	Title    string      `json:"title,omitempty"`
	Status   *linkStatus `json:"status,omitempty"`
	Assignee string      `json:"assignee,omitempty"`
}

// linkSourceConfig is one connector in the user's file, reached as a gateway server is.
type linkSourceConfig struct {
	Source string `json:"source"`
	gatewaySpec
	// AuthorizationCommand prints the Authorization header, so no file holds it.
	AuthorizationCommand []string `json:"authorization_command,omitempty"`
	Patterns             []string `json:"patterns"`
	// IssueURL builds a link for a ref the connector gave none for, with {key} in it.
	IssueURL string `json:"issue_url,omitempty"`
}

type linkSource struct {
	config linkSourceConfig
	whole  []*regexp.Regexp
	mu     sync.Mutex
	up     *upstream
	// The Retry-After of a 429 the transport saw, plus one.
	throttled atomic.Int64
	// These are under the resolver's mu.
	pausedUntil time.Time
	pausedSays  string
	strikes     int
	probing     bool // the one call that tests a pause is out
}

type linkResolver struct {
	sources  []*linkSource
	patterns []linkPattern
	logf     func(string, ...any)
	slots    chan struct{}

	mu                     sync.Mutex
	cache                  *linkCache
	path                   string // the snapshot, empty for none
	saving                 *time.Timer
	saveMu                 sync.Mutex
	reported               time.Time
	asked, called, refused int
}

// linksFile is the flag, else links.json beside daemon.env. The word off gives none.
func linksFile(flag string) string { return connectorFile(flag, "links.json") }

// connectorFile is the flag, else name in the aterm config directory, none for off.
func connectorFile(flag, name string) string {
	value := strings.TrimSpace(flag)
	if value == "off" {
		return ""
	}
	if value != "" {
		return value
	}
	config := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if config == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, "aterm", name)
}

// loadLinks reads the user's connectors. A missing file is nil, so the feature is off.
func loadLinks(path string, logf func(string, ...any)) (*linkResolver, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var file struct {
		Sources []linkSourceConfig `json:"sources"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	resolver := &linkResolver{logf: logf, slots: make(chan struct{}, linkParallel), cache: newLinkCache(), reported: linkNow()}
	for _, config := range file.Sources {
		if config.Source != linkSourceLinear {
			return nil, fmt.Errorf("%s: source %q is not one this daemon reads, only %q", path, config.Source, linkSourceLinear)
		}
		if err := config.validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		source := &linkSource{config: config}
		for _, pattern := range config.Patterns {
			whole, err := wholePattern(pattern)
			if err != nil {
				logf("links: %s pattern %q is left out: %v", config.Source, pattern, err)
				continue
			}
			source.whole = append(source.whole, whole)
			resolver.patterns = append(resolver.patterns, linkPattern{Source: config.Source, Pattern: pattern})
		}
		if len(source.whole) > 0 {
			resolver.sources = append(resolver.sources, source)
		}
	}
	if len(resolver.sources) == 0 {
		return nil, fmt.Errorf("%s: no source has a pattern this daemon can use", path)
	}
	return resolver, nil
}

// wholePattern compiles a pattern anchored, so only a whole ref reaches a connector.
func wholePattern(pattern string) (*regexp.Regexp, error) {
	if unportablePattern.MatchString(pattern) {
		return nil, errors.New("it uses syntax Go and JavaScript do not read the same way")
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return nil, err
	}
	whole, err := regexp.Compile("^(?:" + pattern + ")$")
	if err != nil {
		return nil, err
	}
	if whole.MatchString("") {
		return nil, errors.New("it matches nothing at all")
	}
	return whole, nil
}

// match is the source whose whole pattern takes the ref, and the issue it names.
func (r *linkResolver) match(ref string) (*linkSource, string, bool) {
	for _, source := range r.sources {
		for _, whole := range source.whole {
			if !whole.MatchString(ref) {
				continue
			}
			if found := linearURLKey.FindStringSubmatch(ref); found != nil {
				return source, strings.ToUpper(found[1]), true
			}
			if linearBareKey.MatchString(ref) {
				return source, strings.ToUpper(ref), true
			}
		}
	}
	return nil, "", false
}

// resolve answers every ref in order. A held answer is given at once, stale or not. A
// ref with none waits on its call, and is unavailable past linkWait.
func (r *linkResolver) resolve(refs []string) []linkResult {
	ctx, cancel := context.WithTimeout(context.Background(), linkWait)
	defer cancel()
	results := make([]linkResult, len(refs))
	var waiting sync.WaitGroup
	for i, ref := range refs {
		source, key, ok := r.match(ref)
		if !ok {
			results[i] = linkResult{Ref: ref, State: linkNotFound}
			continue
		}
		result, flight, entry := r.lookup(source, key)
		waiting.Add(1)
		go func() {
			defer waiting.Done()
			if flight != nil {
				select {
				case <-flight:
					result = r.held(source, key, entry)
				case <-ctx.Done():
				}
			}
			result.Ref = ref
			if result.URL == "" {
				result.URL = source.urlFor(ref, result.Key)
			}
			results[i] = result
		}()
	}
	waiting.Wait()
	return results
}

// lookup is the answer to give now, starting a call when the entry is due one and none
// is out. The channel is set when there is nothing to show until that call ends.
func (r *linkResolver) lookup(source *linkSource, key string) (linkResult, chan struct{}, *linkEntry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked++
	r.report()
	entry := r.cache.entry(source.config.Source + " " + key)
	now := linkNow()
	paused := now.Before(source.pausedUntil)
	if entry.flight == nil && !paused && !source.probing && !now.Before(entry.next) {
		entry.flight = make(chan struct{})
		go r.fetch(source, key, entry, entry.flight)
	}
	if held, ok := entry.answer(now); ok {
		return held, nil, entry
	}
	none := linkResult{Source: source.config.Source, Key: key, State: linkUnavailable}
	if paused {
		none.State = source.pausedSays
	}
	return none, entry.flight, entry
}

// held is an entry's answer once its call has ended.
func (r *linkResolver) held(source *linkSource, key string, entry *linkEntry) linkResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	if held, ok := entry.answer(linkNow()); ok {
		return held
	}
	none := linkResult{Source: source.config.Source, Key: key, State: linkUnavailable}
	if linkNow().Before(source.pausedUntil) {
		none.State = source.pausedSays
	}
	return none
}

// fetch makes one call and files its outcome. A failure never replaces a good answer.
func (r *linkResolver) fetch(source *linkSource, key string, entry *linkEntry, flight chan struct{}) {
	defer func() {
		r.mu.Lock()
		entry.flight = nil
		r.mu.Unlock()
		close(flight)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), linkWait)
	defer cancel()
	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	case <-ctx.Done():
		return
	}
	r.mu.Lock()
	// A call queued ahead of this one may have been turned away since.
	held := linkNow().Before(source.pausedUntil) || source.probing
	// Paused and not answered since, a source gets one call, not all that are due.
	probe := !held && source.strikes > 0
	if !held {
		r.called++
		source.probing = probe
	}
	r.mu.Unlock()
	if held {
		return
	}
	source.throttled.Store(0)
	result, miss := source.linear(ctx, key, r.logf)
	asked, limited := rateLimit(miss.said)
	if seen := source.throttled.Swap(0); seen > 0 && result.State == linkUnavailable {
		asked, limited = max(asked, time.Duration(seen-1)*time.Second), true
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if probe {
		source.probing = false
		logf := r.logf
		switch {
		case miss.unasked:
		case limited:
			logf("links: %s probe after a pause: turned away again", source.config.Source)
		case miss.down || result.State == linkUnavailable:
			logf("links: %s probe after a pause: failed", source.config.Source)
		default:
			logf("links: %s probe after a pause: answered", source.config.Source)
		}
	}
	if limited {
		r.refused++
	}
	switch {
	case miss.unasked:
	case limited:
		r.pause(source, asked, linkUnavailable)
	case miss.down:
		r.pause(source, 0, result.State)
	case result.State == linkUnavailable:
		entry.failures++
		entry.next = linkNow().Add(backoff(entry.failures))
	case result.State == linkNoAccess:
		// Shown in place of a title the sign-in may no longer see, and backed off.
		entry.failures++
		entry.result, entry.answered = result, linkNow()
		entry.next = linkNow().Add(backoff(entry.failures))
		source.answeredAgain()
		r.dirty()
	default:
		entry.result, entry.answered, entry.failures = result, linkNow(), 0
		entry.next = linkNow().Add(linkFresh)
		source.answeredAgain()
		r.dirty()
	}
}

// answeredAgain forgets a source's strikes, unless a call out beside this one has since
// paused it. mu is held.
func (s *linkSource) answeredAgain() {
	if !linkNow().Before(s.pausedUntil) {
		s.strikes = 0
	}
}

// linkMiss is what a failed call said, whether the connector never opened, and whether
// nothing was asked at all.
type linkMiss struct {
	said          string
	down, unasked bool
}

// errLinkQueued is a call whose time ran out waiting behind another for the session.
var errLinkQueued = errors.New("the time ran out before the connector was asked")

// linear asks Linear's MCP server for one issue, once more if a held session had died.
// A call turned away for volume is not repeated, since each try is charged.
func (s *linkSource) linear(ctx context.Context, key string, logf func(string, ...any)) (linkResult, linkMiss) {
	result := linkResult{Source: s.config.Source, Key: key, State: linkUnavailable}
	for range 2 {
		up, held, err := s.session(ctx, logf)
		if errors.Is(err, errLinkQueued) {
			return result, linkMiss{unasked: true}
		}
		if err != nil {
			logf("links: %s did not connect: %v", s.config.Source, err)
			result.State = failedState(err.Error())
			return result, linkMiss{said: err.Error(), down: true}
		}
		reply, err := up.session.CallTool(ctx, &mcp.CallToolParams{Name: "RetrieveEntities", Arguments: linearRetrieve(key)})
		if err != nil {
			// A session turned away for volume is kept: closing and reopening are charged too.
			if _, limited := rateLimit(err.Error()); !limited && s.throttled.Load() == 0 {
				s.drop(up)
				if held && ctx.Err() == nil {
					continue
				}
			}
			logf("links: %s did not answer for %s: %v", s.config.Source, key, err)
			result.State = failedState(err.Error())
			return result, linkMiss{said: err.Error()}
		}
		answer := linearIssue(result, reply, logf)
		if reply.IsError {
			said := replyText(reply)
			if answer.State != linkNotFound {
				logf("links: %s refused %s: %s", s.config.Source, key, linkText(said, 200))
			}
			return answer, linkMiss{said: said}
		}
		return answer, linkMiss{}
	}
	return result, linkMiss{}
}

// replyData is the JSON a reply carries: Linear's gateway puts it only in
// structuredContent and renders the text block as prose (COI-6168).
func replyData(reply *mcp.CallToolResult) string {
	if reply.StructuredContent != nil {
		if encoded, err := json.Marshal(reply.StructuredContent); err == nil {
			return string(encoded)
		}
	}
	return replyText(reply)
}

func replyText(reply *mcp.CallToolResult) string {
	var text strings.Builder
	for _, content := range reply.Content {
		if part, ok := content.(*mcp.TextContent); ok {
			text.WriteString(part.Text)
		}
	}
	return text.String()
}

// linearRetrieve asks for one issue by identifier, selecting only what a link shows.
// The gateway serves RetrieveEntities and not get_issue.
func linearRetrieve(key string) map[string]any {
	return map[string]any{
		"entities": []any{map[string]any{"type": "Issue", "id": key}},
		"selectByType": map[string]any{"Issue": map[string]any{
			"identifier": true, "title": true, "url": true,
			"status": true, "statusType": true, "assignee": true,
		}},
	}
}

func linearIssue(result linkResult, reply *mcp.CallToolResult, logf func(string, ...any)) linkResult {
	text := replyText(reply)
	if reply.IsError {
		result.State = failedState(text)
		return result
	}
	text = replyData(reply)
	var answer struct {
		Entities []struct {
			Identifier, Title, URL, Status, StatusType string
			Assignee                                   *struct{ Name string }
		}
	}
	if err := json.Unmarshal([]byte(text), &answer); err != nil || answer.Entities == nil {
		logf("links: %s answered %s in a shape this daemon does not read", result.Source, result.Key)
		return result
	}
	// An issue the sign-in cannot find is left out of the list rather than refused.
	if len(answer.Entities) == 0 {
		result.State = linkNotFound
		return result
	}
	issue := answer.Entities[0]
	if issue.Title == "" {
		logf("links: %s answered %s in a shape this daemon does not read", result.Source, result.Key)
		return result
	}
	if linearBareKey.MatchString(issue.Identifier) {
		result.Key = strings.ToUpper(issue.Identifier)
	}
	result.State, result.URL = linkOK, httpsURL(issue.URL)
	result.Title = linkText(issue.Title, 300)
	if issue.Assignee != nil {
		result.Assignee = linkText(issue.Assignee.Name, 100)
	}
	if name := linkText(issue.Status, 60); name != "" {
		result.Status = &linkStatus{Name: name, Type: linkText(issue.StatusType, 60)}
	}
	return result
}

// failedState reads a refusal out of a connector's words. Linear's own for a missing
// issue is "Could not find referenced Issue."
func failedState(said string) string {
	lower := strings.ToLower(said)
	for _, refused := range []string{"unauthorized", "forbidden", `"status":401`, `"status":403`, "authentication"} {
		if strings.Contains(lower, refused) {
			return linkNoAccess
		}
	}
	for _, missing := range []string{"could not find", "not found", `"status":404`} {
		if strings.Contains(lower, missing) {
			return linkNotFound
		}
	}
	return linkUnavailable
}

// openConnector opens a connector from one of the user's files, its headers expanded
// from the environment and its Authorization printed by authorizationCommand.
func openConnector(ctx context.Context, spec gatewaySpec, authorizationCommand []string, logf func(string, ...any), wrap ...func(http.RoundTripper) http.RoundTripper) (*upstream, error) {
	headers := map[string]string{}
	for name, value := range spec.Headers {
		headers[name] = os.ExpandEnv(value)
	}
	if command := authorizationCommand; len(command) > 0 {
		// Its output is the credential, so neither it nor stderr reaches the log.
		run := exec.CommandContext(ctx, command[0], command[1:]...)
		run.WaitDelay = time.Second
		printed, err := run.Output()
		if err != nil {
			return nil, fmt.Errorf("authorization_command %s failed: %w", command[0], err)
		}
		headers["Authorization"] = strings.TrimSpace(string(printed))
	}
	spec.Headers = headers
	return openUpstream(spec, logf, &relay{logf: logf}, wrap...)
}

// session is the held connection, or a new one. held says it was already open.
func (s *linkSource) session(ctx context.Context, logf func(string, ...any)) (*upstream, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return nil, false, errLinkQueued
	}
	if s.up != nil && s.up.alive() {
		return s.up, true, nil
	}
	up, err := openConnector(ctx, s.config.gatewaySpec, s.config.AuthorizationCommand, logf, func(next http.RoundTripper) http.RoundTripper {
		return throttleTransport{next: next, seen: &s.throttled}
	})
	if err != nil {
		return nil, false, err
	}
	s.up = up
	return up, false, nil
}

func (s *linkSource) drop(up *upstream) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.up == up {
		s.up = nil
		// Closing asks the connector to end the session and waits for it, with no limit.
		go up.close()
	}
}

func (r *linkResolver) close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.saving != nil {
		r.saving.Stop()
	}
	r.mu.Unlock()
	r.save()
	for _, source := range r.sources {
		source.mu.Lock()
		if up := source.up; up != nil {
			source.up = nil
			closed := make(chan struct{})
			go func() { up.close(); close(closed) }()
			select {
			case <-closed:
			case <-time.After(linkCloseWait):
			}
		}
		source.mu.Unlock()
	}
}

// urlFor is the ref's own address when it is one, else one built from issue_url.
func (s *linkSource) urlFor(ref, key string) string {
	if own := httpsURL(ref); own != "" {
		return own
	}
	if s.config.IssueURL == "" {
		return ""
	}
	return httpsURL(strings.ReplaceAll(s.config.IssueURL, "{key}", key))
}

func httpsURL(address string) string {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return ""
	}
	return address
}

// linkText is a connector's words cut to size, with no control characters.
func linkText(value string, most int) string {
	spaced := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
	runes := []rune(strings.Join(strings.Fields(spaced), " "))
	if len(runes) > most {
		return string(runes[:most-1]) + "…"
	}
	return string(runes)
}

// resolveLinks answers link_resolve off the read loop, so replies may pass each other.
func (d *daemon) resolveLinks(cl *client, message frame) error {
	switch {
	case d.links == nil:
		return withReason(reasonNotConfigured, withExit(exitUsage, errors.New("this host has no link connector configured")))
	case len(message.Refs) == 0:
		return withExit(exitUsage, errors.New("link_resolve names no refs"))
	case len(message.Refs) > linkBatch:
		return withReason(reasonTooManyRefs, withExit(exitUsage, fmt.Errorf("link_resolve takes %d refs at most", linkBatch)))
	}
	go func() {
		_ = cl.c.write(frame{Type: "link_resolve", ID: message.ID, Links: d.links.resolve(message.Refs)})
	}()
	return nil
}
