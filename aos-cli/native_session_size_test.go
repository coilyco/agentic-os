package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// COI-4808: the guard measures a session root and names where the size sits.

func writeSized(t *testing.T, path string, kib int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	// Written out, since a truncated file takes no blocks and so no size.
	if err := os.WriteFile(path, []byte(strings.Repeat("x", kib<<10)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMeasureNativeSessionCountsDiskOnce(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeSized(t, filepath.Join(root, "tmp", "big"), 1024)
	writeSized(t, filepath.Join(outside, "host"), 4096)
	if err := os.Link(filepath.Join(root, "tmp", "big"), filepath.Join(root, "tmp", "again")); err != nil {
		t.Skipf("no hardlinks here: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "home")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	held := measureNativeSession(root).bytes
	if held < 1<<20 || held > 3<<19 {
		t.Fatalf("held %d bytes, want the one MiB file once and nothing behind the link", held)
	}
}

func TestLargestNativeDirsStopsWhereSizeSpreads(t *testing.T) {
	root := t.TempDir()
	// Thirty runs, none a twentieth of the session, and one package tree that is.
	for run := range 30 {
		writeSized(t, filepath.Join(root, "tmp", "scratch", "run", "codex-"+string(rune('a'+run)), "bin"), 256)
	}
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		writeSized(t, filepath.Join(root, "tmp", "scratch", "harness", "node_modules", name, "js"), 64)
	}
	writeSized(t, filepath.Join(root, "projects", "small"), 16)
	top := measureNativeSession(root)
	named := []string{}
	for _, dir := range largestNativeDirs(top) {
		relative, _ := filepath.Rel(top.path, dir.path)
		named = append(named, filepath.ToSlash(relative))
	}
	want := []string{"tmp/scratch/run", "tmp/scratch/harness/node_modules"}
	if !slices.Equal(named, want) {
		t.Fatalf("named %q, want %q", named, want)
	}
}

func TestSizeWatchKeepsToldUntilUnderTheMark(t *testing.T) {
	sent := []string{}
	answer, failure := "under", error(nil)
	real := runNativeSizeReport
	t.Cleanup(func() { runNativeSizeReport = real })
	runNativeSizeReport = func(args []string) ([]byte, error) {
		sent = append(sent, args[len(args)-1])
		return []byte(answer + "\n"), failure
	}
	runtime := nativeRuntime{StateRoot: t.TempDir()}
	watch, root := nativeSizeWatch{}, t.TempDir()

	t.Setenv(nativeSeatTokenEnv, "")
	watch.report(runtime, "ab12", root)
	if len(sent) != 0 {
		t.Fatalf("a session outside treehouse reported: %q", sent)
	}

	t.Setenv(nativeSeatTokenEnv, "tok")
	for _, pass := range []struct {
		answer  string
		failure error
	}{{answer: "over"}, {failure: errors.New("no daemon")}, {answer: "over"}, {answer: "under"}, {answer: "over"}} {
		answer, failure = pass.answer, pass.failure
		watch.report(runtime, "ab12", root)
	}
	want := []string{"--told=false", "--told=true", "--told=true", "--told=true", "--told=false"}
	if !slices.Equal(sent, want) {
		t.Fatalf("sent %q, want %q", sent, want)
	}
}
