package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func bridgeEnv(env map[string]string) environmentLookup {
	return func(k string) (string, bool) { v, ok := env[k]; return v, ok }
}

// bridgeConfig is what the bridge process reads at start: the URL and the headers with
// their variables expanded, and a warning for a header whose variable is unset.
func TestBridgeConfigExpandsHeadersAndWarnsOnAnUnsetOne(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "inv.json")
	inventory := `{"mcpServers": {"linear": {"baseUrl": "${HOME}/mcp", "allowedTools": ["a"], "headers": {
		"Authorization": "${LINEAR_AUTH:-}", "x-agent-origin": "${SESSION:-unseated}"}}}}`
	if err := os.WriteFile(path, []byte(inventory), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, warnings, err := bridgeConfig(path, "linear", "https://h.invalid", bridgeEnv(map[string]string{"LINEAR_AUTH": "Bearer abc"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URL != "https://h.invalid/mcp" || cfg.Headers["Authorization"] != "Bearer abc" || cfg.Headers["x-agent-origin"] != "unseated" || len(warnings) != 0 {
		t.Fatalf("cfg = %+v warnings = %v", cfg, warnings)
	}
	if len(cfg.Tools) != 1 || cfg.Tools[0] != "a" {
		t.Fatalf("allowedTools did not reach the bridge: %v", cfg.Tools)
	}
	cfg, warnings, err = bridgeConfig(path, "linear", "https://h.invalid", bridgeEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, has := cfg.Headers["Authorization"]; has || len(warnings) != 1 || !strings.Contains(warnings[0], "no Authorization header, LINEAR_AUTH is unset") {
		t.Fatalf("cfg = %+v warnings = %v, want the Authorization header left out and named", cfg, warnings)
	}
	if _, _, err := bridgeConfig(path, "absent", home, bridgeEnv(nil)); err == nil {
		t.Fatal("an unknown server must be an error")
	}
}

func TestBridgeConfigRefusesAServerWithNoURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "inv.json")
	if err := os.WriteFile(path, []byte(`{"mcpServers": {"local": {"command": "npx"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := bridgeConfig(path, "local", "/h", bridgeEnv(nil)); err == nil || !strings.Contains(err.Error(), "nothing to bridge") {
		t.Fatalf("err = %v, want the stdio server refused", err)
	}
}

// Header variables read from the bridge's environment, and a header with all unset
// variables is dropped, so the server never gets a half-built credential.
func TestResolveBridgeHeadersExpandsVariablesAndDropsAnUnreadableHeader(t *testing.T) {
	headers := map[string]string{
		"Authorization":  "Bearer ${TOKEN}",
		"x-agent-origin": "${SESSION:-unseated}",
		"x-home":         "${HOME}/x",
	}
	env := map[string]string{"TOKEN": "abc"}
	got, dropped := resolveBridgeHeaders(headers, bridgeEnv(env), "/home/k")
	if got["Authorization"] != "Bearer abc" || got["x-agent-origin"] != "unseated" || got["x-home"] != "/home/k/x" || len(dropped) != 0 {
		t.Fatalf("headers = %v dropped = %v", got, dropped)
	}
	delete(env, "TOKEN")
	got, dropped = resolveBridgeHeaders(headers, bridgeEnv(env), "/home/k")
	if _, has := got["Authorization"]; has || len(dropped["Authorization"]) != 1 || dropped["Authorization"][0] != "TOKEN" {
		t.Fatalf("headers = %v dropped = %v, want Authorization dropped for TOKEN", got, dropped)
	}
	if got["x-agent-origin"] != "unseated" {
		t.Fatalf("a header with a default must survive: %v", got)
	}
}
