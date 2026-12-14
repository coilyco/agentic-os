package main

import (
	"os"
	"path/filepath"
	"testing"
)

// COI-2006: the same rule as agent-compose nativeui, so both launch paths agree.
func TestClaudeUIGivesOnlyLiveBackendOwnersTheHostCredential(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".kube", "aosguard-read")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"b.yaml", "a.yaml", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("kind: Config\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := claudeUISnapshot{Boundaries: map[string]claudeUIBoundary{
		"modify-live-backend": {Owner: "owner", CoOwners: []string{"co-owner"}},
	}}
	for _, role := range []string{"owner", "co-owner"} {
		if env := claudeUIEnv(snapshot, role, home); env != nil {
			t.Errorf("%s is restricted: %v", role, env)
		}
	}
	want := filepath.Join(dir, "a.yaml") + string(os.PathListSeparator) + filepath.Join(dir, "b.yaml")
	if got := claudeUIEnv(snapshot, "builder", home)["KUBECONFIG"]; got != want {
		t.Errorf("builder KUBECONFIG = %q, want %q", got, want)
	}
	for name, empty := range map[string]string{"no read files": t.TempDir(), "no home": ""} {
		if got := claudeUIEnv(snapshot, "builder", empty)["KUBECONFIG"]; got != os.DevNull {
			t.Errorf("%s: KUBECONFIG = %q, want %q", name, got, os.DevNull)
		}
	}
	if got := claudeUIEnv(claudeUISnapshot{}, "owner", "")["KUBECONFIG"]; got != os.DevNull {
		t.Errorf("a roster without the boundary left the host credential: %q", got)
	}
}
