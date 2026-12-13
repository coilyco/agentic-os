package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const cargoTag = "Signature: 8a477f597d28d172789f06886806bc55\n" +
	"# This file is a cache directory tag created by cargo.\n"

// writeBuildDir makes a tagged directory of the given size, last written at `written`.
func writeBuildDir(t *testing.T, path, tag string, size int, written time.Time) {
	t.Helper()
	files := map[string][]byte{
		"CACHEDIR.TAG":    []byte(tag),
		"debug/deps/blob": make([]byte, size),
	}
	for name, data := range files {
		full := filepath.Join(path, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	err := filepath.WalkDir(path, func(entry string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(entry, written, written)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func present(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func TestTrimRemovesIdleCargoTargetsAndNothingElse(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	now := time.Now()
	old := now.Add(-2 * time.Hour)
	idleTemp := filepath.Join(root, "tmp", "coi1-target")
	idleWorktree := filepath.Join(root, "projects", "owner", "one", "target")
	fresh := filepath.Join(root, "tmp", "coi2-target")
	pytest := filepath.Join(root, "tmp", "pytest-cache")
	linked := filepath.Join(outside, "target")
	writeBuildDir(t, idleTemp, cargoTag, 10, old)
	writeBuildDir(t, idleWorktree, cargoTag, 10, old)
	writeBuildDir(t, fresh, cargoTag, 10, now.Add(-time.Minute))
	writeBuildDir(t, pytest, "# created by pytest.\n", 10, old)
	writeBuildDir(t, linked, cargoTag, 10, old)
	if err := os.Symlink(outside, filepath.Join(root, "tmp", "elsewhere")); err != nil {
		t.Fatal(err)
	}

	removed, err := trimNativeBuildDirs(root, nativeBuildLimits{idle: time.Hour}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 || present(idleTemp) || present(idleWorktree) {
		t.Fatalf("both idle targets go: removed %+v", removed)
	}
	for _, kept := range []string{fresh, pytest, linked} {
		if !present(kept) {
			t.Fatalf("%s must survive", kept)
		}
	}
	left, err := os.ReadDir(filepath.Join(root, "tmp"))
	if err != nil || len(left) != 3 {
		t.Fatalf("no half-removed directory stays behind: %v %v", left, err)
	}
}

func TestTrimBudgetTakesTheOldestAndSparesABusyTarget(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	oldest := filepath.Join(root, "tmp", "a-target")
	middle := filepath.Join(root, "tmp", "b-target")
	busy := filepath.Join(root, "tmp", "c-target")
	writeBuildDir(t, oldest, cargoTag, 4000, now.Add(-40*time.Minute))
	writeBuildDir(t, middle, cargoTag, 4000, now.Add(-20*time.Minute))
	writeBuildDir(t, busy, cargoTag, 4000, now.Add(-time.Minute))

	if _, err := trimNativeBuildDirs(root, nativeBuildLimits{budget: 9000}, now); err != nil {
		t.Fatal(err)
	}
	if present(oldest) || !present(middle) || !present(busy) {
		t.Fatal("over budget, the oldest goes and no more than it takes to fit")
	}
	if _, err := trimNativeBuildDirs(root, nativeBuildLimits{budget: 1}, now); err != nil {
		t.Fatal(err)
	}
	if present(middle) || !present(busy) {
		t.Fatal("a target written a minute ago stays, whatever the budget says")
	}
}

func TestBuildLimitsReadTheOperatorSettings(t *testing.T) {
	settings := map[string]string{}
	env := func(name string) string { return settings[name] }
	defaults := nativeBuildLimits{idle: time.Hour, budget: 5 << 30}
	if got := nativeBuildLimitsFrom(env); got != defaults {
		t.Fatalf("defaults = %+v", got)
	}
	settings[nativeBuildIdleEnv], settings[nativeBuildBudgetEnv] = "0", "12"
	if got := nativeBuildLimitsFrom(env); got != (nativeBuildLimits{budget: 12 << 30}) {
		t.Fatalf("operator settings = %+v", got)
	}
	settings[nativeBuildIdleEnv], settings[nativeBuildBudgetEnv] = "soon", "-1"
	if got := nativeBuildLimitsFrom(env); got != defaults {
		t.Fatalf("unreadable settings keep the defaults, got %+v", got)
	}
}

// The guard works while the lease's process lives and returns once it does not.
func TestBuildGuardTrimsALiveSessionAndEndsWithIt(t *testing.T) {
	runtime := nativeTestRuntime(t, t.TempDir())
	session := t.TempDir()
	idle := filepath.Join(session, "tmp", "target")
	writeBuildDir(t, idle, cargoTag, 10, time.Now().Add(-2*time.Hour))
	path := nativeStatePath(runtime, "leases", "zz99.json")
	lease := nativeLease{
		ID: "zz99", PID: os.Getpid(), ProcessStart: runtime.ProcessStart, SessionRoot: session,
	}
	if err := writeNativeJSON(path, lease); err != nil {
		t.Fatal(err)
	}
	every := nativeBuildGuardEvery
	nativeBuildGuardEvery = 10 * time.Millisecond
	t.Cleanup(func() { nativeBuildGuardEvery = every })

	done := make(chan error, 1)
	go func() { done <- runNativeBuildGuard(runtime, "zz99") }()
	for deadline := time.Now().Add(5 * time.Second); present(idle); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the guard never trimmed a live session")
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the guard outlived its session")
	}
	record, err := os.ReadFile(nativeStatePath(runtime, "build-trim.log"))
	if err != nil || len(record) == 0 {
		t.Fatalf("a removal is logged: %v", err)
	}
}
