package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const harnessInventory = `{"imports": [], "mcpServers": {
  "shared": {"command": "true"},
  "browser_signin": {"baseUrl": "https://a.invalid/mcp", "x-aos": {"harnesses": ["claude"]}}
}}`

func writeHarnessInventory(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mcporter.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScopeHonorsHarnessLimit(t *testing.T) {
	servers, err := loadMCPScopeInventory(writeHarnessInventory(t, harnessInventory), nil)
	if err != nil {
		t.Fatal(err)
	}
	for harness, want := range map[string]string{"claude": "browser_signin,shared", "goose": "shared"} {
		got := strings.Join(selectMCPScope(servers, "eng-platform", harness).Selected, ",")
		if got != want {
			t.Errorf("%s selected %s, want %s", harness, got, want)
		}
	}
}

func TestProjectionHonorsHarnessLimit(t *testing.T) {
	inventory, err := loadNativeMCPInventory(writeHarnessInventory(t, harnessInventory))
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	claude, _, err := renderNativeClaude(filepath.Join(home, ".claude.json"), inventory.Servers, home, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(claude), "browser_signin") {
		t.Errorf("Claude registry lost its own server: %s", claude)
	}
	codex := nativeCodexBlock(inventory.Servers, home)
	if strings.Contains(codex, "browser_signin") || !strings.Contains(codex, "shared") {
		t.Errorf("Codex block = %s", codex)
	}
}

func TestUnknownHarnessIsRefused(t *testing.T) {
	path := writeHarnessInventory(t, `{"mcpServers": {"x": {"command": "true", "x-aos": {"harnesses": ["cluade"]}}}}`)
	if _, err := loadNativeMCPInventory(path); err == nil || !strings.Contains(err.Error(), `"cluade"`) {
		t.Errorf("projection err = %v", err)
	}
	if _, err := loadMCPScopeInventory(path, nil); err == nil || !strings.Contains(err.Error(), `"cluade"`) {
		t.Errorf("scope err = %v", err)
	}
}
