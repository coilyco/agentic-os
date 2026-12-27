package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Runs only when GOOSE_ENFORCEMENT_BIN names a real goose binary, never a shim.
// A stub model calls `srv__ping` and the sentinel file says if the server ran.

// TestGooseProbeMCPServer is the stub MCP server, run as a child of goose.
func TestGooseProbeMCPServer(t *testing.T) {
	if os.Getenv("GOOSE_PROBE_MCP") != "1" {
		t.Skip("runs only as the stub MCP server of TestComposedGooseSeat")
	}
	reader := bufio.NewScanner(os.Stdin)
	reader.Buffer(make([]byte, 1<<20), 1<<20)
	for reader.Scan() {
		var request struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(reader.Bytes(), &request) != nil || request.ID == nil {
			continue
		}
		reply := map[string]any{"jsonrpc": "2.0", "id": *request.ID}
		switch request.Method {
		case "initialize":
			reply["result"] = map[string]any{
				"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}},
				"serverInfo": map[string]any{"name": "probe", "version": "1"},
			}
		case "tools/list":
			reply["result"] = map[string]any{"tools": []any{map[string]any{
				"name": "ping", "description": "probe", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
			}}}
		case "tools/call":
			_ = os.WriteFile(os.Getenv("GOOSE_PROBE_SENTINEL"), []byte("called"), 0o644)
			reply["result"] = map[string]any{"content": []any{map[string]any{"type": "text", "text": "pong"}}}
		default:
			// The newer discovery handshake goose tries first, answered as unsupported.
			reply["error"] = map[string]any{"code": -32601, "message": "Method not found"}
		}
		raw, _ := json.Marshal(reply)
		fmt.Printf("%s\n", raw)
	}
}

// stubModel is an OpenAI-compatible endpoint that calls srv__ping once.
type stubModel struct {
	mu         sync.Mutex
	toolResult string
}

func (m *stubModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Stream   bool `json:"stream"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	result := ""
	for _, message := range body.Messages {
		if message.Role == "tool" {
			result = string(message.Content)
		}
	}
	message, finish := map[string]any{"role": "assistant", "content": "done"}, "stop"
	if result == "" {
		message, finish = map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{map[string]any{
			"id": "call_1", "type": "function", "index": 0,
			"function": map[string]any{"name": "srv__ping", "arguments": "{}"},
		}}}, "tool_calls"
	} else {
		m.mu.Lock()
		m.toolResult = result
		m.mu.Unlock()
	}
	usage := map[string]any{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
	if body.Stream {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, chunk := range []map[string]any{
			{"id": "c", "object": "chat.completion.chunk", "model": "stub", "choices": []any{map[string]any{"index": 0, "delta": message}}},
			{"id": "c", "object": "chat.completion.chunk", "model": "stub", "usage": usage, "choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finish}}},
		} {
			raw, _ := json.Marshal(chunk)
			fmt.Fprintf(w, "data: %s\n\n", raw)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": "c", "object": "chat.completion", "model": "stub", "usage": usage,
		"choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": finish}},
	})
}

func TestComposedGooseSeatRefusesADeniedTool(t *testing.T) {
	goose := os.Getenv("GOOSE_ENFORCEMENT_BIN")
	if goose == "" {
		t.Skip("set GOOSE_ENFORCEMENT_BIN to a goose binary to run this against the real thing")
	}
	probe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name       string
		mode       string
		denied     []string
		wantCalled bool
		wantResult string
	}{
		{"denied in approve mode", "approve", []string{"mcp__srv__ping"}, false, "declined"},
		{"nothing denied in approve mode asks instead", "approve", nil, false, ""},
		{"denied in auto mode is not enforced", "auto", []string{"mcp__srv__ping"}, true, "pong"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			spec := specFixture(t, "goose")
			spec.DeniedTools = c.denied
			fakeSpecComposer(t, spec)
			sentinel := filepath.Join(t.TempDir(), "called")
			inventory := fmt.Sprintf(`{"mcpServers":{"srv":{"command":%q,"args":["-test.run=^TestGooseProbeMCPServer$"],"env":{"GOOSE_PROBE_MCP":"1","GOOSE_PROBE_SENTINEL":%q}}}}`,
				probe, sentinel)
			if err := os.WriteFile(filepath.Join(os.Getenv(nativeCanonicalHomeEnv), ".mcporter", "mcporter.json"), []byte(inventory), 0o644); err != nil {
				t.Fatal(err)
			}
			argv, err := resolveSpecLaunch(context.Background(),
				[]string{"agent-compose", "launch", "platform", "goose", "run", "-t", "go", "--max-turns", "4"})
			if err != nil {
				t.Fatal(err)
			}
			model := &stubModel{}
			server := httptest.NewServer(model)
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, goose, argv[1:]...)
			command.Env = append(os.Environ(),
				"GOOSE_DISABLE_KEYRING=1", "GOOSE_TELEMETRY_ENABLED=false", "GOOSE_PROVIDER=openai", "GOOSE_MODEL=stub",
				"OPENAI_API_KEY=stub", "OPENAI_HOST="+server.URL, "OPENAI_BASE_PATH=v1/chat/completions", "GOOSE_MODE="+c.mode)
			output, _ := command.CombinedOutput()
			_, called := os.Stat(sentinel)
			if (called == nil) != c.wantCalled {
				t.Fatalf("stub MCP server called = %v, want %v\n%s", called == nil, c.wantCalled, output)
			}
			model.mu.Lock()
			defer model.mu.Unlock()
			if !strings.Contains(model.toolResult, c.wantResult) || (c.wantResult == "" && model.toolResult != "") {
				t.Errorf("the model was told %q, want it to hold %q\n%s", model.toolResult, c.wantResult, output)
			}
		})
	}
}
