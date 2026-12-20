package main

import (
	"context"
	"os"
	"path/filepath"
)

// harnessCredential is what one harness reads from the launch environment.
// Accepting a key and forwarding it share this entry.
type harnessCredential struct {
	harness string
	// plain keys tune the provider and cross with or without --auth.
	plain []string
	// auth keys are logins, forwarded only under --auth. Any one set means no
	// credential file is projected.
	auth []string
	// project stages the host's login file for a container, nil for none.
	project func(context.Context, codexKeyringReader) (authProjection, error)
}

// harnessCredentials is ordered because forwardedEnvironment keeps this order,
// plain keys first, and a launch plan lists the forwarded names in it.
var harnessCredentials = []harnessCredential{
	{harness: "goose", plain: []string{"GOOSE_PROVIDER", "GOOSE_MODEL", "OLLAMA_HOST"}},
	{harness: "claude", auth: []string{"ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"}},
	{harness: "codex", auth: []string{"CODEX_API_KEY", "CODEX_ACCESS_TOKEN", "OPENAI_API_KEY"}},
}

// environmentAuthKeys is the login keys one harness accepts from the environment.
func environmentAuthKeys(harness string) []string {
	for _, entry := range harnessCredentials {
		if entry.harness == harness {
			return entry.auth
		}
	}
	return nil
}

// forwardedCredentialKeys is every key a launch may forward, in forwarding order.
func forwardedCredentialKeys(includeAuth bool) []string {
	var keys []string
	for _, entry := range harnessCredentials {
		keys = append(keys, entry.plain...)
	}
	if includeAuth {
		for _, entry := range harnessCredentials {
			keys = append(keys, entry.auth...)
		}
	}
	return keys
}

// Set in init because each projection reads the key lists above, and a variable
// naming them in its own initializer would be an initialization cycle.
func init() {
	for i := range harnessCredentials {
		switch harnessCredentials[i].harness {
		case "goose":
			harnessCredentials[i].project = discoverGooseAuthProjection
		case "claude":
			harnessCredentials[i].project = func(ctx context.Context, _ codexKeyringReader) (authProjection, error) {
				return discoverClaudeAuthProjection(ctx, readClaudeKeyringSecret)
			}
		case "codex":
			harnessCredentials[i].project = discoverCodexAuthProjection
		}
	}
}

func discoverGooseAuthProjection(context.Context, codexKeyringReader) (authProjection, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return authProjection{}, nil
	}
	source := filepath.Join(home, ".config", "goose", "config.yaml")
	info, err := os.Stat(source)
	if err != nil || !info.Mode().IsRegular() {
		return authProjection{}, nil
	}
	return authProjection{Mounts: []authMount{{
		HostPath: source, ContainerPath: containerAuthRoot + "/goose.yaml",
	}}}, nil
}
