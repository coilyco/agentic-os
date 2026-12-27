package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The words a widget's `error` holds. Never a fetched body or an address.
const (
	widgetErrorOff        = "off"
	widgetErrorRefused    = "refused"
	widgetErrorFailed     = "failed"
	widgetErrorTooLarge   = "too_large"
	widgetErrorNotAllowed = "not_allowed"
)

const (
	widgetURLWait = 10 * time.Second
	widgetMCPWait = 30 * time.Second
	widgetAgent   = "Mozilla/5.0 (compatible; TreehouseWidget/1.0)"
	// beaverTool is the tool every mcp-beaver server has, which is how one is told apart.
	beaverTool = "mcp_beaver_info"
)

// checkWidgetURL is what an address must be before anything is looked up.
func checkWidgetURL(web *previewer, address string) (*url.URL, string) {
	if web == nil {
		return nil, widgetErrorOff
	}
	target, err := url.Parse(address)
	if err != nil || !web.allowed(target) {
		return nil, widgetErrorRefused
	}
	return target, ""
}

// fetchWidgetURL reads one public https address, with the link preview's address checks.
// No cookie and no Authorization is ever sent.
func fetchWidgetURL(ctx context.Context, web *previewer, address string) (json.RawMessage, string) {
	target, word := checkWidgetURL(web, address)
	if word != "" {
		return nil, word
	}
	ctx, cancel := context.WithTimeout(ctx, widgetURLWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, widgetErrorFailed
	}
	request.Header.Set("User-Agent", widgetAgent)
	request.Header.Set("Accept", "application/json")
	response, err := web.client.Do(request)
	if err != nil {
		if errors.Is(err, errPreviewRefused) {
			return nil, widgetErrorRefused
		}
		return nil, widgetErrorFailed
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, widgetErrorFailed
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, widgetDataMax+1))
	if err != nil {
		return nil, widgetErrorFailed
	}
	return widgetData(body)
}

// widgetData is a fetched body as a widget's data.
func widgetData(body []byte) (json.RawMessage, string) {
	if len(body) > widgetDataMax {
		return nil, widgetErrorTooLarge
	}
	_, encoded, err := canonicalObject(body, widgetDataMax)
	if err != nil {
		return nil, widgetErrorFailed
	}
	return encoded, ""
}

// mcporterServer is what the daemon reads of one mcporter.json server.
type mcporterServer struct {
	Command string            `json:"command"`
	URL     string            `json:"url"`
	BaseURL string            `json:"baseUrl"`
	Headers map[string]string `json:"headers"`
	AOS     struct {
		SeatProfile string   `json:"seat_profile"`
		Harnesses   []string `json:"harnesses"`
	} `json:"x-aos"`
}

// mcpRead names one read-only tool call.
type mcpRead struct {
	Server    string
	Tool      string
	Arguments map[string]any
}

// loadMCPServer is one server of the user's inventory, read on every call so an edit
// takes effect without a restart.
func loadMCPServer(inventory, name string) (mcporterServer, string) {
	if inventory == "" {
		return mcporterServer{}, widgetErrorOff
	}
	raw, err := os.ReadFile(inventory)
	if err != nil {
		return mcporterServer{}, widgetErrorFailed
	}
	var file struct {
		Servers map[string]mcporterServer `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return mcporterServer{}, widgetErrorFailed
	}
	server, known := file.Servers[name]
	if !known {
		return mcporterServer{}, widgetErrorNotAllowed
	}
	return server, ""
}

// noRedirect keeps a configured header from following a server somewhere else.
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// runMCPRead is the daemon's one MCP call path, read-only tools only. may is the
// caller's rule on who reaches the server, and call false checks without calling.
func runMCPRead(ctx context.Context, inventory string, read mcpRead, may func(mcporterServer) bool, call bool) (json.RawMessage, string) {
	server, word := loadMCPServer(inventory, read.Server)
	if word != "" {
		return nil, word
	}
	endpoint := server.URL
	if endpoint == "" {
		endpoint = server.BaseURL
	}
	if !may(server) || server.Command != "" || endpoint == "" {
		return nil, widgetErrorNotAllowed
	}
	// The daemon's environment is not the seat's, so a ${VAR} header is never expanded.
	for _, value := range server.Headers {
		if strings.Contains(value, "${") {
			return nil, widgetErrorFailed
		}
	}
	ctx, cancel := context.WithTimeout(ctx, widgetMCPWait)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "treehouse-widgets", Version: version}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		HTTPClient:           &http.Client{Transport: headerTransport{headers: server.Headers}, CheckRedirect: noRedirect},
		DisableStandaloneSSE: true,
	}, &mcp.ClientSessionOptions{ProtocolVersion: gatewayProtocol})
	if err != nil {
		return nil, widgetErrorFailed
	}
	defer func() { _ = session.Close() }()
	beaver, readOnly := false, false
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, widgetErrorFailed
		}
		beaver = beaver || tool.Name == beaverTool
		if tool.Name == read.Tool {
			readOnly = tool.Annotations != nil && tool.Annotations.ReadOnlyHint
		}
	}
	if !beaver || !readOnly {
		return nil, widgetErrorNotAllowed
	}
	if !call {
		return nil, ""
	}
	arguments := read.Arguments
	if arguments == nil {
		arguments = map[string]any{}
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: read.Tool, Arguments: arguments})
	if err != nil || result.IsError {
		return nil, widgetErrorFailed
	}
	if result.StructuredContent != nil {
		encoded, err := json.Marshal(result.StructuredContent)
		if err != nil {
			return nil, widgetErrorFailed
		}
		return widgetData(encoded)
	}
	if len(result.Content) == 1 {
		if text, ok := result.Content[0].(*mcp.TextContent); ok {
			return widgetData([]byte(text.Text))
		}
	}
	return nil, widgetErrorFailed
}
