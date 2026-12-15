package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunnableAtSurvivesAnUpgrade(t *testing.T) {
	prefix := t.TempDir()
	install := func(version string) string {
		bin := filepath.Join(prefix, "Cellar", "aos", version, "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(bin, "treehouse")
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	offPath := func(string) (string, error) { return "", errors.New("not found") }
	onPath := func(name string) (string, error) { return "/elsewhere/" + name, nil }
	check := func(self string, lookPath func(string) (string, error), want string) {
		t.Helper()
		got, err := runnableAt(self, lookPath)
		if err != nil || got != want {
			t.Fatalf("runnableAt = %q, %v, want %q", got, err, want)
		}
	}

	old := install("1")
	check(old, onPath, old)

	install("2")
	if err := os.RemoveAll(filepath.Join(prefix, "Cellar", "aos", "1")); err != nil {
		t.Fatal(err)
	}
	// An unlinked formula has no opt path, so PATH is what is left.
	check(old, onPath, "/elsewhere/treehouse")
	if _, err := runnableAt(old, offPath); err == nil || !strings.Contains(err.Error(), "relaunch this seat") {
		t.Fatalf("with nothing installed, err = %v, want it to say to relaunch", err)
	}

	if err := os.MkdirAll(filepath.Join(prefix, "opt"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "Cellar", "aos", "2"), filepath.Join(prefix, "opt", "aos")); err != nil {
		t.Fatal(err)
	}
	check(old, offPath, filepath.Join(prefix, "opt", "aos", "bin", "treehouse"))
}
