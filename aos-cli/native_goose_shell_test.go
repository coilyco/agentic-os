package main

import (
	"os"
	"path/filepath"
	"testing"
)

func installedLauncher(t *testing.T) (home, launcher string) {
	t.Helper()
	home = t.TempDir()
	launcher = filepath.Join(home, ".claude", "seat-shell", "bash")
	if err := os.MkdirAll(filepath.Dir(launcher), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return home, launcher
}

func TestGooseRunsItsShellThroughTheRedactingLauncher(t *testing.T) {
	home, launcher := installedLauncher(t)
	t.Setenv(gooseShellEnv, "")
	if err := applyNativeGooseShell("goose", "", t.TempDir(), home); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(gooseShellEnv); got != launcher {
		t.Fatalf("%s = %q, want %q", gooseShellEnv, got, launcher)
	}
}

func TestGooseShellIsLeftAloneWhenSetOrNotGooseOrNotInstalled(t *testing.T) {
	home, _ := installedLauncher(t)
	for name, run := range map[string]struct{ harness, set, home string }{
		"an operator's own shell": {"goose", "/usr/bin/fish", home},
		"another harness":         {"claude", "", home},
		"no launcher installed":   {"goose", "", t.TempDir()},
	} {
		t.Setenv(gooseShellEnv, run.set)
		if err := applyNativeGooseShell(run.harness, run.home); err != nil {
			t.Fatal(err)
		}
		if got := os.Getenv(gooseShellEnv); got != run.set {
			t.Fatalf("%s: %s = %q, want %q", name, gooseShellEnv, got, run.set)
		}
	}
}
