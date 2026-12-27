package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeAosBrew lays out a Homebrew prefix: the Cellar binary plus the opt/ and bin/ links
// an upgrade repoints. It returns the prefix and the Cellar path os.Executable reports.
func fakeAosBrew(t *testing.T) (prefix, cellar string) {
	t.Helper()
	prefix = t.TempDir()
	dir := filepath.Join(prefix, "Cellar", "aos", "0.1095.0", "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cellar = filepath.Join(dir, "aos")
	if err := os.WriteFile(cellar, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"opt", "bin"} {
		if err := os.MkdirAll(filepath.Join(prefix, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		filepath.Join(prefix, "opt", "aos"): filepath.Join("..", "Cellar", "aos", "0.1095.0"),
		filepath.Join(prefix, "bin", "aos"): filepath.Join("..", "Cellar", "aos", "0.1095.0", "bin", "aos"),
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	return prefix, cellar
}

func noEnv(string) (string, bool) { return "", false }

// removeLinks leaves the versioned binary with nothing stable pointing at it.
func removeLinks(t *testing.T, prefix string) {
	t.Helper()
	for _, link := range []string{filepath.Join(prefix, "opt"), filepath.Join(prefix, "bin")} {
		if err := os.RemoveAll(link); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStableExecutableLeavesTheCellarForTheOptLink(t *testing.T) {
	prefix, cellar := fakeAosBrew(t)
	t.Setenv("PATH", "")
	got := stableExecutable(cellar, "aos", noEnv)
	if want := filepath.Join(prefix, "opt", "aos", "bin", "aos"); got != want {
		t.Fatalf("stableExecutable = %q, want the opt link %q", got, want)
	}
}

func TestStableExecutableKeepsAGivenAgentComposeBinAsGiven(t *testing.T) {
	prefix, cellar := fakeAosBrew(t)
	t.Setenv("PATH", "")
	given := filepath.Join(prefix, "bin", "aos")
	got := stableExecutable(cellar, "aos", func(name string) (string, bool) { return given, name == "AOS_BIN" })
	if got != given {
		t.Fatalf("stableExecutable = %q, want AOS_BIN as given, %q", got, given)
	}
}

func TestStableExecutableIgnoresAnAgentComposeBinThatIsAnotherBinary(t *testing.T) {
	prefix, cellar := fakeAosBrew(t)
	t.Setenv("PATH", "")
	other := filepath.Join(t.TempDir(), "aos")
	if err := os.WriteFile(other, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := stableExecutable(cellar, "aos", func(string) (string, bool) { return other, true })
	if want := filepath.Join(prefix, "opt", "aos", "bin", "aos"); got != want {
		t.Fatalf("stableExecutable = %q, want %q since the given path is not this binary", got, want)
	}
}

func TestStableExecutableUsesHowItWasInvoked(t *testing.T) {
	prefix, cellar := fakeAosBrew(t)
	invoked := filepath.Join(prefix, "bin", "aos")
	if got := stableExecutable(cellar, invoked, noEnv); got != invoked {
		t.Fatalf("stableExecutable = %q, want the path it was invoked by, %q", got, invoked)
	}
}

func TestStableExecutableFindsItThroughPath(t *testing.T) {
	prefix, cellar := fakeAosBrew(t)
	t.Setenv("PATH", filepath.Join(prefix, "bin"))
	want := filepath.Join(prefix, "bin", "aos")
	if got := stableExecutable(cellar, "aos", noEnv); got != want {
		t.Fatalf("stableExecutable = %q, want the PATH entry %q", got, want)
	}
}

func TestStableExecutableKeepsTheResolvedPathWhenNothingStableExists(t *testing.T) {
	prefix, cellar := fakeAosBrew(t)
	removeLinks(t, prefix)
	t.Setenv("PATH", "")
	if got := stableExecutable(cellar, "aos", noEnv); got != cellar {
		t.Fatalf("stableExecutable = %q, want the resolved path %q when no link exists", got, cellar)
	}
}

func TestCellarLinksNameTheOptAndBinLinks(t *testing.T) {
	got := cellarLinks("/opt/homebrew/Cellar/aos/0.1095.0/bin/aos")
	want := []string{"/opt/homebrew/opt/aos/bin/aos", "/opt/homebrew/bin/aos"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("cellarLinks = %v, want %v", got, want)
	}
	if got := cellarLinks("/usr/local/bin/aos"); got != nil {
		t.Fatalf("a path outside a Cellar has no links, got %v", got)
	}
}

// A live seat keeps the rendered goose argv, so it must not name a version a brew
// upgrade removes (COI-3588). The check is the /Cellar/ segment, not the temp dir name.
func TestGooseBridgeArgvNamesAStablePath(t *testing.T) {
	prefix, cellar := fakeAosBrew(t)
	t.Setenv("PATH", "")
	t.Setenv("AOS_BIN", "")
	selection := bridgedSelection(t, `{"authed_linear": {"baseUrl": "https://x.invalid/mcp", "headers": {"Authorization": "${LINEAR_TEST_AUTH:-}"}}}`)
	earlier := bridgeSelf
	t.Cleanup(func() { bridgeSelf = earlier })
	bridgeSelf = func() (string, string, error) { return cellar, "aos", nil }

	render := func() string {
		got, err := selection.gooseArgs(nil, "/home/k", mcpBridgeFor("/home/k/.mcporter/mcporter.json"))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(got, " ")
	}
	joined := render()
	if strings.Contains(joined, "/Cellar/") {
		t.Fatalf("goose argv names a Cellar path: %s", joined)
	}
	want := filepath.Join(prefix, "opt", "aos", "bin", "aos") + " mcp-bridge --server authed_linear"
	if !strings.Contains(joined, want) {
		t.Fatalf("goose argv = %s, want the opt link bridge %q", joined, want)
	}
	// With no stable link the argv still names the Cellar, so the check above can fail.
	removeLinks(t, prefix)
	if !strings.Contains(render(), "/Cellar/") {
		t.Fatal("with no opt or bin link the argv should name the Cellar, the control for this test")
	}
}

func bridgedSelection(t *testing.T, servers string) mcpScopeSelection {
	t.Helper()
	var parsed map[string]mcpScopeServer
	if err := json.Unmarshal([]byte(servers), &parsed); err != nil {
		t.Fatal(err)
	}
	return selectMCPScope(parsed, "eng-platform", "goose")
}

const bridgedFixture = `{
  "authed": {"baseUrl": "https://x.invalid/mcp", "headers": {"Authorization": "Bearer ${T}"}},
  "big": {"url": "https://y.invalid/mcp", "allowedTools": ["one"]},
  "plain": {"url": "https://z.invalid/mcp"}
}`

// With a bridge a headered server mounts as a stdio extension that runs it. Its URL and
// header never reach goose's argv, since the bridge reads both from the inventory itself.
func TestGooseMountsAServerThatNeedsHeadersThroughTheBridge(t *testing.T) {
	selection := bridgedSelection(t, bridgedFixture)
	bridge := mcpBridge{Exe: "/opt/aos", Inventory: "/home/k/.mcporter/mcporter.json"}
	args, err := selection.gooseArgs(nil, "/home/k", bridge)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(args, "|")
	for _, want := range []string{
		"--with-extension|authed:/opt/aos mcp-bridge --server authed --inventory /home/k/.mcporter/mcporter.json",
		"--with-extension|big:/opt/aos mcp-bridge --server big --inventory /home/k/.mcporter/mcporter.json",
		"--with-streamable-http-extension|https://z.invalid/mcp",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("args = %s, want %q", got, want)
		}
	}
	if strings.Contains(got, "x.invalid") || strings.Contains(got, "Bearer") {
		t.Errorf("the headered server's URL and header must stay out of argv: %s", got)
	}
	if omitted := selection.gooseOmitted(bridge); len(omitted) != 0 {
		t.Errorf("omitted = %v, want none once a bridge exists", omitted)
	}
}

// With no bridge a headered server is left out and named, never mounted headerless.
// allowedTools alone still mounts by URL.
func TestGooseLeavesOutAHeaderedServerWhenNoBridgeExists(t *testing.T) {
	selection := bridgedSelection(t, bridgedFixture)
	args, err := selection.gooseArgs(nil, "/home/k", mcpBridge{})
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(args, "|")
	if strings.Contains(got, "authed") || strings.Contains(got, "x.invalid") {
		t.Errorf("a headered server mounts only through a bridge: %s", got)
	}
	for _, want := range []string{"https://y.invalid/mcp", "https://z.invalid/mcp"} {
		if !strings.Contains(got, want) {
			t.Errorf("args = %s, want %q mounted by URL", got, want)
		}
	}
	if omitted := selection.gooseOmitted(mcpBridge{}); len(omitted) != 1 || omitted[0] != "authed" {
		t.Errorf("omitted = %v, want [authed]", omitted)
	}
}
