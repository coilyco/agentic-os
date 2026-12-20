package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var updateProjectionGolden = flag.Bool(
	"update-projection-golden", false, "rewrite testdata/harness-credentials/projection.golden",
)

// Which credential file each layout projects, from a home holding every harness's
// login. The golden was recorded before the dispatch moved behind the registry.
func TestHarnessCredentialProjectionHoldsItsGolden(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	var login []string
	for _, entry := range harnessCredentials {
		login = append(login, entry.auth...)
	}
	for _, key := range login {
		t.Setenv(key, "")
	}
	files := map[string]string{
		".config/goose/config.yaml": "GOOSE_PROVIDER: x\n",
		".claude/.credentials.json": `{"claudeAiOauth":{"accessToken":"x"}}`,
		".codex/auth.json":          `{"tokens":{"access_token":"x"}}`,
	}
	for name, body := range files {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	notFound := func(context.Context, string, string) ([]byte, error) { return nil, errCodexKeyringNotFound }

	var layouts []string
	for _, entry := range harnessCredentials {
		layouts = append(layouts, entry.harness)
	}
	layouts = append(layouts, "opencode", "")
	var out strings.Builder
	for _, layout := range layouts {
		projection, err := discoverAuthProjection(context.Background(), layout, notFound)
		var mounts []string
		for _, mount := range projection.Mounts {
			mounts = append(mounts, strings.ReplaceAll(mount.HostPath, home, "~")+" -> "+mount.ContainerPath)
		}
		fmt.Fprintf(&out, "layout=%q files: mounts=%v err=%v\n", layout, mounts, err)
		_ = projection.Close()
	}
	for _, key := range login {
		t.Setenv(key, "x")
	}
	for _, layout := range layouts {
		projection, err := discoverAuthProjection(context.Background(), layout, notFound)
		fmt.Fprintf(&out, "layout=%q env: mounts=%d err=%v\n", layout, len(projection.Mounts), err)
		_ = projection.Close()
	}

	const path = "testdata/harness-credentials/projection.golden"
	if *updateProjectionGolden {
		if err := os.WriteFile(path, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != string(want) {
		t.Errorf("credential projection drifted from its golden.\ngot:\n%swant:\n%s", got, want)
	}
}
