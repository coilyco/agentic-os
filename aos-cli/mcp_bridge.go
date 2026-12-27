package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/coilyco/agentic-os/aos-cli/mcpbridge"
	"github.com/urfave/cli/v3"
)

// bridgeServer is the part of an mcporter inventory entry the bridge reads.
type bridgeServer struct {
	URL     string            `json:"url"`
	BaseURL string            `json:"baseUrl"`
	Headers map[string]string `json:"headers"`
	// AllowedTools narrows what a bridged goose seat is offered. Empty offers every tool.
	AllowedTools []string `json:"allowedTools"`
}

// mcpBridgeHome is the home the host projection expands ${HOME} against, so a bridged
// server resolves exactly as the host registry would resolve it.
func mcpBridgeHome() (string, error) {
	if home := strings.TrimSpace(os.Getenv(nativeCanonicalHomeEnv)); home != "" {
		return home, nil
	}
	return os.UserHomeDir()
}

// loadBridgeServer reads one named server from an mcporter inventory. It does not check
// role tags, which belong to a launch's selection, made before a bridge runs.
func loadBridgeServer(path, name string) (bridgeServer, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return bridgeServer{}, fmt.Errorf("mcp-bridge: read %s: %w", path, err)
	}
	var top struct {
		Servers map[string]bridgeServer `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &top); err != nil {
		return bridgeServer{}, fmt.Errorf("mcp-bridge: parse %s: %w", path, err)
	}
	server, ok := top.Servers[name]
	if !ok {
		return bridgeServer{}, fmt.Errorf("mcp-bridge: %s has no server %q", path, name)
	}
	return server, nil
}

// resolveBridgeHeaders expands ${VAR}, ${VAR:-default} from lookup and ${HOME} from home.
// A header left all-unset with no default is named in dropped. Values stay out of argv.
func resolveBridgeHeaders(headers map[string]string, lookup environmentLookup, home string) (resolved map[string]string, dropped map[string][]string) {
	// ${HOME} is the launcher's home, not an environment lookup, so it goes first.
	expanded := expandNativeMap(headers, home)
	dropped = unreadableHeaders(expanded, lookup)
	resolved = make(map[string]string, len(expanded))
	for name, value := range expanded {
		if _, skip := dropped[name]; skip {
			continue
		}
		resolved[name] = mcpScopeEnvRef.ReplaceAllStringFunc(value, func(ref string) string {
			parts := mcpScopeEnvRef.FindStringSubmatch(ref)
			if current, _ := lookup(parts[1]); strings.TrimSpace(current) != "" {
				return current
			}
			return parts[2]
		})
	}
	return resolved, dropped
}

// bridgeConfig reads one inventory server and resolves its headers from lookup. warnings
// name each header left out for an unset variable, never a value.
func bridgeConfig(path, name, home string, lookup environmentLookup) (mcpbridge.Config, []string, error) {
	server, err := loadBridgeServer(path, name)
	if err != nil {
		return mcpbridge.Config{}, nil, err
	}
	endpoint := strings.TrimSpace(server.URL)
	if endpoint == "" {
		endpoint = strings.TrimSpace(server.BaseURL)
	}
	endpoint = expandNativeHome(endpoint, home)
	if endpoint == "" {
		return mcpbridge.Config{}, nil, fmt.Errorf("MCP server %q has no url, so there is nothing to bridge", name)
	}
	headers, dropped := resolveBridgeHeaders(server.Headers, lookup, home)
	names := make([]string, 0, len(dropped))
	for header := range dropped {
		names = append(names, header)
	}
	sort.Strings(names)
	var warnings []string
	for _, header := range names {
		warnings = append(warnings, fmt.Sprintf("aos: MCP %s: no %s header, %s is unset or empty. The server starts unauthenticated",
			name, header, strings.Join(dropped[header], ", ")))
	}
	return mcpbridge.Config{URL: endpoint, Headers: headers, Tools: server.AllowedTools}, warnings, nil
}

// runMCPBridge serves one inventory server over stdio, sending its headers. Goose starts
// it, so stdout carries protocol alone and every message to a person goes to stderr.
func runMCPBridge(ctx context.Context, cmd *cli.Command) error {
	home, err := mcpBridgeHome()
	if err != nil {
		return fmt.Errorf("resolve MCP inventory home: %w", err)
	}
	path := cmd.String("inventory")
	if path == "" {
		path = filepath.Join(home, ".mcporter", "mcporter.json")
	}
	cfg, warnings, err := bridgeConfig(path, strings.TrimSpace(cmd.String("server")), home, os.LookupEnv)
	if err != nil {
		return err
	}
	for _, line := range warnings {
		fmt.Fprintln(os.Stderr, line)
	}
	cfg.Log = os.Stderr
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = mcpbridge.Run(ctx, cfg, os.Stdin, os.Stdout)
	if ctx.Err() != nil {
		return nil
	}
	return err
}
