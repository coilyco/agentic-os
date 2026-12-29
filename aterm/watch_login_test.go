package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A seat logged in through gh's hosts.yml has no GH_TOKEN in its environment.
func TestASeatLoggedInThroughGhHoldsATokenWithNoEnvironmentVariable(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\n[ \"$1 $2\" = \"auth token\" ] && echo \"hosts-login\"\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	if got := seatGithubToken(); got != "hosts-login" {
		t.Fatalf("seatGithubToken() = %q, want the gh login", got)
	}
	t.Setenv("GH_TOKEN", "from-env")
	if got := seatGithubToken(); got != "from-env" {
		t.Fatalf("seatGithubToken() = %q, want the environment token first", got)
	}
}

func TestASeatWithNoLoginAnywhereHoldsNoToken(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	if got := seatGithubToken(); got != "" {
		t.Fatalf("seatGithubToken() = %q, want none", got)
	}
}
