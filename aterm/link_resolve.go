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
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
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
	linkCacheMax       = 1000

	linkOK          = "ok"
	linkNotFound    = "not_found"
	linkNoAccess    = "no_access"
	linkUnavailable = "unavailable"

	reasonNotConfigured = "not_configured"
	reasonTooManyRefs   = "too_many_refs"
)

// Variables so a test need not wait them out.
var (
	linkFresh = 30 * time.Second
	linkWait  = 10 * time.Second
)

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
}

// linkLookup is one issue's answer, or the call for it still in flight.
type linkLookup struct {
	done   chan struct{}
	result linkResult
	at     time.Time
}

type linkResolver struct {
	sources  []*linkSource
	patterns []linkPattern
	logf     func(string, ...any)
	slots    chan struct{}
	mu       sync.Mutex
	cache    map[string]*linkLookup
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
	resolver := &linkResolver{logf: logf, slots: make(chan struct{}, linkParallel), cache: map[string]*linkLookup{}}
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

// resolve answers every ref in order. One still out after linkWait is unavailable.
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
		lookup := r.lookup(source, key)
		waiting.Add(1)
		go func() {
			defer waiting.Done()
			result := linkResult{Source: source.config.Source, Key: key, State: linkUnavailable}
			select {
			case <-lookup.done:
				result = lookup.result
			case <-ctx.Done():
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

// lookup is one issue's cached or in-flight answer, calling again for a stale one.
func (r *linkResolver) lookup(source *linkSource, key string) *linkLookup {
	at := source.config.Source + " " + key
	r.mu.Lock()
	defer r.mu.Unlock()
	if held := r.cache[at]; held != nil && held.current() {
		return held
	}
	if len(r.cache) >= linkCacheMax {
		for name, held := range r.cache {
			if !held.current() {
				delete(r.cache, name)
			}
		}
	}
	lookup := &linkLookup{done: make(chan struct{})}
	r.cache[at] = lookup
	go r.fetch(source, key, lookup)
	return lookup
}

// current is in flight, or answered within linkFresh by a connector that did answer.
func (l *linkLookup) current() bool {
	select {
	case <-l.done:
		return l.result.State != linkUnavailable && time.Since(l.at) < linkFresh
	default:
		return true
	}
}

func (r *linkResolver) fetch(source *linkSource, key string, lookup *linkLookup) {
	ctx, cancel := context.WithTimeout(context.Background(), linkWait)
	defer cancel()
	result := linkResult{Source: source.config.Source, Key: key, State: linkUnavailable}
	select {
	case r.slots <- struct{}{}:
		result = source.linear(ctx, key, r.logf)
		<-r.slots
	case <-ctx.Done():
	}
	lookup.result, lookup.at = result, time.Now()
	close(lookup.done)
}

// linear asks Linear's MCP server for one issue, once more if a held session had died.
func (s *linkSource) linear(ctx context.Context, key string, logf func(string, ...any)) linkResult {
	result := linkResult{Source: s.config.Source, Key: key, State: linkUnavailable}
	for range 2 {
		up, held, err := s.session(ctx, logf)
		if err != nil {
			logf("links: %s did not connect: %v", s.config.Source, err)
			result.State = failedState(err.Error())
			return result
		}
		reply, err := up.session.CallTool(ctx, &mcp.CallToolParams{Name: "get_issue", Arguments: map[string]any{"id": key}})
		if err != nil {
			s.drop(up)
			if held && ctx.Err() == nil {
				continue
			}
			logf("links: %s did not answer for %s: %v", s.config.Source, key, err)
			result.State = failedState(err.Error())
			return result
		}
		return linearIssue(result, reply, logf)
	}
	return result
}

func linearIssue(result linkResult, reply *mcp.CallToolResult, logf func(string, ...any)) linkResult {
	var text strings.Builder
	for _, content := range reply.Content {
		if part, ok := content.(*mcp.TextContent); ok {
			text.WriteString(part.Text)
		}
	}
	if reply.IsError {
		result.State = failedState(text.String())
		return result
	}
	var issue struct {
		ID, Title, URL, Status, StatusType, Assignee string
	}
	if err := json.Unmarshal([]byte(text.String()), &issue); err != nil || issue.Title == "" {
		logf("links: %s answered %s in a shape this daemon does not read", result.Source, result.Key)
		return result
	}
	if linearBareKey.MatchString(issue.ID) {
		result.Key = strings.ToUpper(issue.ID)
	}
	result.State, result.URL = linkOK, httpsURL(issue.URL)
	result.Title, result.Assignee = linkText(issue.Title, 300), linkText(issue.Assignee, 100)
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
func openConnector(ctx context.Context, spec gatewaySpec, authorizationCommand []string, logf func(string, ...any)) (*upstream, error) {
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
	return openUpstream(spec, logf, &relay{logf: logf})
}

// session is the held connection, or a new one. held says it was already open.
func (s *linkSource) session(ctx context.Context, logf func(string, ...any)) (*upstream, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.up != nil && s.up.alive() {
		return s.up, true, nil
	}
	up, err := openConnector(ctx, s.config.gatewaySpec, s.config.AuthorizationCommand, logf)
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
		up.close()
	}
}

func (r *linkResolver) close() {
	if r == nil {
		return
	}
	for _, source := range r.sources {
		source.mu.Lock()
		if source.up != nil {
			source.up.close()
			source.up = nil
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
