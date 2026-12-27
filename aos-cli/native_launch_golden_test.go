package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goldenClaudeArgv pins the whole claude argv a spec launch builds, so a change to
// another harness's adapter cannot move it. UPDATE_GOLDEN=1 rewrites the file.
func goldenClaudeArgv(t *testing.T, name string, deny []string, args ...string) {
	t.Helper()
	spec := specFixture(t, "claude")
	spec.DeniedTools = deny
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(),
		append([]string{"agent-compose", "launch", "platform", "claude"}, args...))
	if err != nil {
		t.Fatal(err)
	}
	rendered := strings.ReplaceAll(strings.Join(got, "\n"), spec.RuntimeHome, "<HOME>") + "\n"
	path := filepath.Join("testdata", "launch-identity", name+".golden")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(rendered), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if rendered != string(want) {
		t.Fatalf("claude argv moved from %s\n got:\n%s\nwant:\n%s", path, rendered, want)
	}
}

func TestClaudeIdentityArgvIsByteIdentical(t *testing.T) {
	goldenClaudeArgv(t, "claude-plain", nil, "--model", "opus")
}

func TestClaudeIdentityArgvWithDeniedToolsIsByteIdentical(t *testing.T) {
	goldenClaudeArgv(t, "claude-denied", []string{"One", "mcp__two"})
}
