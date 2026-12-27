package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/goccy/go-yaml"
)

// claude.ai connectors in a spec-mode launch. docs/native-harness-config.md

// claudeAIConnector is one connector a launch stays allowed to reach, and the tool names
// kept out of its session.
type claudeAIConnector struct {
	URL  string   `yaml:"url"`
	Deny []string `yaml:"deny"`
}

// The fleet table, one data file with one loader. Every native seat gets every row.

//go:embed claude_ai_connectors.yaml
var embeddedClaudeAIConnectors []byte

// claudeAIConnectorTable is what a Claude launch is granted. A test replaces it.
var claudeAIConnectorTable = mustLoadClaudeAIConnectors(embeddedClaudeAIConnectors)

func mustLoadClaudeAIConnectors(raw []byte) []claudeAIConnector {
	rows, err := loadClaudeAIConnectors(raw)
	if err != nil {
		panic(fmt.Sprintf("embedded claude.ai connector table: %v", err))
	}
	return rows
}

// loadClaudeAIConnectors reads the table strictly: a misspelled key or a repeated url
// would otherwise drop a grant without a sound.
func loadClaudeAIConnectors(raw []byte) ([]claudeAIConnector, error) {
	var doc struct {
		Connectors []claudeAIConnector `yaml:"connectors"`
	}
	if err := yaml.UnmarshalWithOptions(raw, &doc, yaml.Strict()); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	seen := map[string]bool{}
	for index, row := range doc.Connectors {
		parsed, err := url.Parse(row.URL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
			return nil, fmt.Errorf("connector %d: %q is not an https url", index+1, row.URL)
		}
		if seen[row.URL] {
			return nil, fmt.Errorf("connector %d: %q is listed twice", index+1, row.URL)
		}
		seen[row.URL] = true
	}
	return doc.Connectors, nil
}

// mcpScopeLaunch is what the MCP scope hands the launch. Allow and Deny stand in for
// --strict-mcp-config, which hides connectors.
type mcpScopeLaunch struct {
	Flags []string
	Allow []map[string]any
	Deny  []string
}

// connectorsApply is false when a caller's own --settings cannot merge the allowlist.
// The launch then stays strict, minus connectors, as agent-compose's does.
func connectorsApply(w io.Writer, spec nativeLaunchSpec, connectors []claudeAIConnector, args []string) bool {
	if spec.Harness != "claude" || len(connectors) == 0 {
		return false
	}
	if nativeSpecArgsCarry(args, "--settings") {
		fmt.Fprintln(w, "aos: a caller --settings cannot carry the connector allowlist, so this launch has no claude.ai connectors")
		return false
	}
	return true
}

// allowlist is the allowedMcpServers list that stands in for --strict-mcp-config:
// each selected server by URL or exact command, then each granted connector by URL.
func (selection mcpScopeSelection) allowlist(connectors []claudeAIConnector, home string) []map[string]any {
	var out []map[string]any
	for _, name := range selection.Selected {
		rendered := mcpScopeClaudeServer(selection.servers[name], home, selection.headerLookup())
		if url, ok := rendered["url"].(string); ok {
			out = append(out, map[string]any{"serverUrl": url})
			continue
		}
		command := []string{rendered["command"].(string)}
		if args, ok := rendered["args"].([]string); ok {
			command = append(command, args...)
		}
		out = append(out, map[string]any{"serverCommand": command})
	}
	for _, connector := range connectors {
		out = append(out, map[string]any{"serverUrl": connector.URL})
	}
	return out
}

func connectorDenied(connectors []claudeAIConnector) []string {
	var out []string
	for _, connector := range connectors {
		out = append(out, connector.Deny...)
	}
	return out
}

// writeConnectorSettings merges allow and deny into the settings fragment, since
// Claude takes one --settings file. Named by content, like the MCP config.
func writeConnectorSettings(dir, role, base string, allow []map[string]any, deny []string) (string, error) {
	doc := map[string]any{}
	if strings.TrimSpace(base) != "" {
		raw, err := os.ReadFile(base)
		if err != nil {
			return "", fmt.Errorf("read settings %s: %w", base, err)
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return "", fmt.Errorf("parse settings %s: %w", base, err)
		}
	}
	// A deny-only launch names no allowlist, and a null one must not be written.
	if len(allow) > 0 {
		doc["allowedMcpServers"] = allow
	}
	if len(deny) > 0 {
		permissions, _ := doc["permissions"].(map[string]any)
		if permissions == nil {
			permissions = map[string]any{}
		}
		existing, _ := permissions["deny"].([]any)
		for _, rule := range deny {
			existing = append(existing, rule)
		}
		permissions["deny"] = existing
		doc["permissions"] = permissions
	}
	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	payload = append(payload, '\n')
	sum := sha256.Sum256(payload)
	path := filepath.Join(dir, fmt.Sprintf("%s-%s-settings.json", role, hex.EncodeToString(sum[:])[:12]))
	if existing, err := os.ReadFile(path); err == nil && string(existing) == string(payload) {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.json")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	return path, os.Rename(tmp.Name(), path)
}
