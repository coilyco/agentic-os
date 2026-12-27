package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeBundleStub(t *testing.T, dir, name, identifier string) {
	t.Helper()
	contents := filepath.Join(dir, name+".app", "Contents")
	if err := os.MkdirAll(contents, 0o755); err != nil {
		t.Fatal(err)
	}
	plist := "<dict><key>CFBundleIdentifier</key>\n<string>" + identifier + "</string></dict>"
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
}

// focusFixture installs two role bundles, runs one, and records every run call.
func focusFixture(t *testing.T) (commandDeps, string, *[][]string) {
	t.Helper()
	dir := t.TempDir()
	writeBundleStub(t, dir, "Platform Engineer", bundleIdentifierPrefix+".eng-platform")
	writeBundleStub(t, dir, "Game Developer", bundleIdentifierPrefix+".game-dev")
	writeBundleStub(t, dir, "Safari", "com.apple.Safari")
	var calls [][]string
	deps := commandDeps{
		output: func(context.Context, string, ...string) ([]byte, error) {
			return []byte(`1) "kitty" ASN:0x0-0x1001:
    bundleID="` + bundleIdentifierPrefix + `.eng-platform"
2) "Finder" ASN:0x0-0x1002:
    bundleID="com.apple.finder"`), nil
		},
		run: func(_ context.Context, name string, args ...string) error {
			calls = append(calls, append([]string{name}, args...))
			return nil
		},
	}
	return deps, dir, &calls
}

func TestFocusOpensARunningBundleByIdentifier(t *testing.T) {
	deps, dir, calls := focusFixture(t)
	var out bytes.Buffer
	if err := runFocus(context.Background(), deps, &out, "darwin", []string{dir}, "eng-platform"); err != nil {
		t.Fatal(err)
	}
	want := "open -b " + bundleIdentifierPrefix + ".eng-platform"
	if len(*calls) != 1 || strings.Join((*calls)[0], " ") != want {
		t.Fatalf("calls %v, want one %q", *calls, want)
	}
}

func TestFocusRefusesAnInstalledBundleThatIsNotRunning(t *testing.T) {
	deps, dir, calls := focusFixture(t)
	err := runFocus(context.Background(), deps, &bytes.Buffer{}, "darwin", []string{dir}, "game-dev")
	if err == nil || exitCodeFor(err) != exitFailure {
		t.Fatalf("want an exitFailure refusal, got %v", err)
	}
	if len(*calls) != 0 {
		t.Fatalf("focus launched a bundle that was not running: %v", *calls)
	}
	if !strings.Contains(err.Error(), "running: eng-platform") {
		t.Fatalf("refusal does not name the running set: %v", err)
	}
}

func TestFocusNamesBothSetsForAnUnknownRole(t *testing.T) {
	deps, dir, calls := focusFixture(t)
	err := runFocus(context.Background(), deps, &bytes.Buffer{}, "darwin", []string{dir}, "scientist")
	if err == nil || exitCodeFor(err) != exitUsage {
		t.Fatalf("want an exitUsage refusal, got %v", err)
	}
	for _, want := range []string{"installed: eng-platform, game-dev", "running: eng-platform"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q lacks %q", err, want)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("an unknown role ran %v", *calls)
	}
}

func TestFocusRefusesOffMacOS(t *testing.T) {
	deps, dir, _ := focusFixture(t)
	err := runFocus(context.Background(), deps, &bytes.Buffer{}, "linux", []string{dir}, "eng-platform")
	if err == nil || exitCodeFor(err) != exitUsage {
		t.Fatalf("want an exitUsage refusal off macOS, got %v", err)
	}
}
