// Package mcpbridge carries one MCP server's streamable HTTP endpoint over stdio, adding
// the headers it needs. Goose's --with-streamable-http-extension takes a URL and
// no header, so a headered server mounts as a stdio extension that runs this instead.
// The `aos mcp-bridge` verb runs it.
package mcpbridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Config is one endpoint and the headers every request to it carries.
type Config struct {
	URL     string
	Headers map[string]string
	// Tools, when set, are the only ones listed or called. It trims a small model's
	// context (COI-4653) and is not a permission.
	Tools []string
	// Client defaults to one with no overall timeout, since a tool call may stream for long.
	Client *http.Client
	// Log gets one line per refusal. It never receives a header value.
	Log io.Writer
}

type bridge struct {
	cfg Config
	out io.Writer

	writeMu sync.Mutex
	mu      sync.Mutex // guards session, version, initID
	session string
	version string
	initID  string
}

// Run pipes newline-delimited JSON-RPC from in through the endpoint to out. Returns when
// in ends and sent requests answer, or ctx is done. The GET stream is not carried.
func Run(ctx context.Context, cfg Config, in io.Reader, out io.Writer) error {
	if !strings.HasPrefix(cfg.URL, "https://") && !strings.HasPrefix(cfg.URL, "http://") {
		return fmt.Errorf("mcpbridge: %q is not an http or https endpoint", cfg.URL)
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ResponseHeaderTimeout: 60 * time.Second,
		}}
	}
	if cfg.Log == nil {
		cfg.Log = io.Discard
	}
	b := &bridge{cfg: cfg, out: out}

	var wg sync.WaitGroup
	reader := bufio.NewReader(in)
	for ctx.Err() == nil {
		line, err := reader.ReadBytes('\n')
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
			msg := append([]byte(nil), trimmed...)
			wg.Add(1)
			go func() {
				defer wg.Done()
				b.send(ctx, msg)
			}()
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				wg.Wait()
				return fmt.Errorf("mcpbridge: read stdin: %w", err)
			}
			break
		}
	}
	wg.Wait()
	b.close()
	return ctx.Err()
}

// envelope is the part of a JSON-RPC message the bridge reads.
type envelope struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		Name string `json:"name"`
	} `json:"params"`
	Result struct {
		ProtocolVersion string `json:"protocolVersion"`
	} `json:"result"`
}

func (b *bridge) send(ctx context.Context, msg []byte) {
	var env envelope
	_ = json.Unmarshal(msg, &env) // a batch or a bad line still goes upstream as it came
	isRequest := len(env.ID) > 0 && env.Method != ""
	if isRequest && env.Method == "initialize" {
		b.mu.Lock()
		b.initID = string(env.ID)
		b.mu.Unlock()
	}

	if env.Method == "tools/call" && !b.offers(env.Params.Name) {
		b.fail(env, isRequest, fmt.Sprintf("tool %q is not offered to this seat", env.Params.Name))
		return
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.cfg.URL, bytes.NewReader(msg))
	if err != nil {
		b.fail(env, isRequest, err.Error())
		return
	}
	b.decorate(req)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := b.cfg.Client.Do(req)
	if err != nil {
		b.fail(env, isRequest, "the MCP endpoint could not be reached: "+scrub(err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusAccepted {
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		hint := ""
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			hint = ", so check the credential behind the server's headers"
		}
		b.fail(env, isRequest, fmt.Sprintf("the MCP endpoint answered HTTP %d%s", resp.StatusCode, hint))
		return
	}
	if id := resp.Header.Get("Mcp-Session-Id"); id != "" {
		b.mu.Lock()
		b.session = id
		b.mu.Unlock()
	}

	mediaType := strings.TrimSpace(strings.SplitN(resp.Header.Get("Content-Type"), ";", 2)[0])
	switch mediaType {
	case "text/event-stream":
		b.readEvents(resp.Body)
	default:
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			b.fail(env, isRequest, "reading the MCP response failed: "+scrub(err))
			return
		}
		if len(bytes.TrimSpace(body)) > 0 {
			b.emit(body)
		}
	}
}

// decorate adds the configured headers and the session the endpoint issued.
func (b *bridge) decorate(req *http.Request) {
	for name, value := range b.cfg.Headers {
		req.Header.Set(name, value)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.session != "" {
		req.Header.Set("Mcp-Session-Id", b.session)
	}
	if b.version != "" {
		req.Header.Set("MCP-Protocol-Version", b.version)
	}
}

// readEvents writes the data of each server-sent event. A data line holds one message.
func (b *bridge) readEvents(r io.Reader) {
	reader := bufio.NewReader(r)
	var data []string
	flush := func() {
		if len(data) > 0 {
			b.emit([]byte(strings.Join(data, "\n")))
			data = nil
		}
	}
	for {
		line, err := reader.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "":
			flush()
		case strings.HasPrefix(line, "data:"):
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
		if err != nil {
			flush()
			return
		}
	}
}

// emit writes one message as one line and learns the protocol version from initialize.
func (b *bridge) emit(raw []byte) {
	var compact bytes.Buffer
	if err := json.Compact(&compact, bytes.TrimSpace(raw)); err != nil {
		fmt.Fprintf(b.cfg.Log, "mcpbridge: dropped a message that is not JSON: %v\n", err)
		return
	}
	var env envelope
	if json.Unmarshal(compact.Bytes(), &env) == nil && env.Result.ProtocolVersion != "" {
		b.mu.Lock()
		if string(env.ID) == b.initID {
			b.version = env.Result.ProtocolVersion
		}
		b.mu.Unlock()
	}
	line := b.narrow(compact.Bytes())
	line = append(line[:len(line):len(line)], '\n')
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	_, _ = b.out.Write(line)
}

func (b *bridge) offers(tool string) bool {
	return len(b.cfg.Tools) == 0 || slices.Contains(b.cfg.Tools, tool)
}

// narrow drops the tools this seat is not offered from a tools/list answer, and returns
// any other message as it came.
func (b *bridge) narrow(raw []byte) []byte {
	if len(b.cfg.Tools) == 0 {
		return raw
	}
	var msg, result map[string]json.RawMessage
	var tools []json.RawMessage
	if json.Unmarshal(raw, &msg) != nil || json.Unmarshal(msg["result"], &result) != nil ||
		json.Unmarshal(result["tools"], &tools) != nil {
		return raw
	}
	kept := []json.RawMessage{}
	for _, tool := range tools {
		var named struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(tool, &named) == nil && b.offers(named.Name) {
			kept = append(kept, tool)
		}
	}
	// Raw JSON that already parsed marshals back.
	result["tools"], _ = json.Marshal(kept)
	msg["result"], _ = json.Marshal(result)
	out, _ := json.Marshal(msg)
	return out
}

// fail answers a request the endpoint never answered, so the client does not wait on it.
func (b *bridge) fail(env envelope, isRequest bool, message string) {
	fmt.Fprintf(b.cfg.Log, "mcpbridge: %s\n", message)
	if !isRequest {
		return
	}
	reply, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      env.ID,
		"error":   map[string]any{"code": -32000, "message": message},
	})
	b.emit(reply)
}

// close ends the session the endpoint issued, as a client that is done should.
func (b *bridge) close() {
	b.mu.Lock()
	session := b.session
	b.mu.Unlock()
	if session == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, b.cfg.URL, nil)
	if err != nil {
		return
	}
	b.decorate(req)
	if resp, err := b.cfg.Client.Do(req); err == nil {
		resp.Body.Close()
	}
}

// scrub drops the URL net/http puts in a transport error, which can carry a token.
func scrub(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err.Error()
	}
	return err.Error()
}
