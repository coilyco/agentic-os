package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestApplyNativeGitAttribution(t *testing.T) {
	home := t.TempDir()
	shimDir := filepath.Join(home, ".local", "libexec", "agent-git-attribution")
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		t.Fatal(err)
	}
	before := "/usr/bin" + string(os.PathListSeparator) + shimDir
	t.Setenv("PATH", before)
	t.Setenv(gitAttributionHarnessEnv, "")
	t.Setenv(gitAttributionCoauthorEnv, "Parent <parent@example.invalid>")

	// A shim from before launch setup is left to its hook.
	if err := applyNativeGitAttribution("goose", home); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("PATH"); got != before || os.Getenv(gitAttributionHarnessEnv) != "" {
		t.Fatalf("an undeclared shim changed the launch: PATH %q", got)
	}

	if err := os.WriteFile(filepath.Join(shimDir, "launch-env"), []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := applyNativeGitAttribution("goose", home); err != nil {
		t.Fatal(err)
	}
	want := shimDir + string(os.PathListSeparator) + "/usr/bin"
	if got := os.Getenv("PATH"); got != want {
		t.Fatalf("PATH = %q, want %q", got, want)
	}
	if got := os.Getenv(gitAttributionHarnessEnv); got != "goose" {
		t.Fatalf("harness = %q, want goose", got)
	}
	if got, set := os.LookupEnv(gitAttributionCoauthorEnv); set {
		t.Fatalf("a parent coauthor survived: %q", got)
	}
}
