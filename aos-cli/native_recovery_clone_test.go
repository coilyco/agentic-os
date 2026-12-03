package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func shadowClone(t *testing.T, lease nativeLease, name string, args ...string) string {
	t.Helper()
	path := filepath.Join(lease.SessionProjects, "owner", name)
	testGit(t, lease.SessionProjects, append(args, path)...)
	testGit(t, path, "config", "user.email", "test@example.com")
	testGit(t, path, "config", "user.name", "AOS Test")
	return path
}

func commitRecoveryFile(t *testing.T, checkout, name string) {
	t.Helper()
	writeRecoveryFile(t, filepath.Join(checkout, name), name+"\n")
	testGit(t, checkout, "add", name)
	testGit(t, checkout, "commit", "-m", "add "+name)
}

func recoveryTree(t *testing.T, record nativeRecovery, relative string) nativeRecoveryTree {
	t.Helper()
	for _, tree := range record.Trees {
		if tree.Relative == relative {
			return tree
		}
	}
	t.Fatalf("record has no tree %s: %+v", relative, record.Trees)
	return nativeRecoveryTree{}
}

// restartAndRecover deletes the shadow, as a restart does, and returns the report a
// resumed seat gets along with its new projects directory.
func restartAndRecover(t *testing.T, runtime nativeRuntime, lease nativeLease) (string, string) {
	t.Helper()
	if err := os.RemoveAll(lease.SessionRoot); err != nil {
		t.Fatal(err)
	}
	if err := snapshotNativeShadows(runtime, io.Discard); err != nil {
		t.Fatal(err)
	}
	successor := runtime
	successor.PID, successor.ProcessStart = 0, ""
	successor.Now = runtime.Now.Add(time.Hour)
	successor.RequestedID = "ab84"
	var report bytes.Buffer
	if err := writeNativeRecovery(successor, lease.ID, successor.RequestedID, "claude", &report); err != nil {
		t.Fatal(err)
	}
	launch, err := prepareNativeLaunch(successor, "claude")
	if err != nil {
		t.Fatal(err)
	}
	return report.String(), launch
}

// runPrintedRestore runs the report's steps for one checkout through a real shell.
func runPrintedRestore(t *testing.T, report, relative string) {
	t.Helper()
	for _, line := range strings.Split(report, "\n") {
		if !strings.HasPrefix(line, "* "+relative+":") {
			continue
		}
		_, rest, found := strings.Cut(line, "Restore: ")
		if !found {
			t.Fatalf("no restore steps in %q", line)
		}
		steps, _, _ := strings.Cut(rest, " (")
		command := exec.Command("sh", "-c", steps)
		command.Env = append(os.Environ(), "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("steps %q: %v\n%s", steps, err, output)
		}
		return
	}
	t.Fatalf("report names no %s:\n%s", relative, report)
}

func assertRecoveryFile(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Fatalf("%s = %q, %v, want %q", path, got, err, want)
	}
}

// The restart case for a clone inside the shadow: edits, a deletion, an untracked file,
// two unpushed branches and a stash all come back after the shadow is gone.
func TestRecoveryRestoresADirtyCloneAfterItsShadowIsDeleted(t *testing.T) {
	runtime, lease, repository, _ := recoverySession(t)
	origin := testGit(t, repository, "remote", "get-url", "origin")
	clone := shadowClone(t, lease, "cloned", "clone", origin)
	testGit(t, clone, "switch", "-c", "side")
	commitRecoveryFile(t, clone, "side.txt")
	testGit(t, clone, "switch", "-c", "task", "main")
	commitRecoveryFile(t, clone, "committed.txt")
	commitRecoveryFile(t, clone, "doomed.txt")
	writeRecoveryFile(t, filepath.Join(clone, "README.md"), "stashed\n")
	testGit(t, clone, "stash", "push")
	writeRecoveryFile(t, filepath.Join(clone, "committed.txt"), "edited\n")
	writeRecoveryFile(t, filepath.Join(clone, "loose.txt"), "loose\n")
	if err := os.Remove(filepath.Join(clone, "doomed.txt")); err != nil {
		t.Fatal(err)
	}
	before := testGit(t, clone, "status", "--porcelain=v2", "--untracked-files=all")
	head := testGit(t, clone, "rev-parse", "HEAD")

	tree := recoveryTree(t, snapshotRecovery(t, runtime, lease), "owner/cloned")

	if after := testGit(t, clone, "status", "--porcelain=v2", "--untracked-files=all"); after != before {
		t.Fatalf("status changed:\n%s\nwant\n%s", after, before)
	}
	if !tree.Clone || tree.Bundle == "" || pathInside(lease.SessionRoot, tree.Bundle) || tree.Origin != origin {
		t.Fatalf("clone tree = %+v, want a bundle outside the shadow and origin %s", tree, origin)
	}
	report, launch := restartAndRecover(t, runtime, lease)
	for _, want := range []string{"2 commit(s) on no remote", "3 uncommitted file(s)", "1 other branch(es) with unpushed commits: side", "1 stash(es)"} {
		if !strings.Contains(report, want) {
			t.Fatalf("report lacks %q:\n%s", want, report)
		}
	}
	runPrintedRestore(t, report, "owner/cloned")

	restored := filepath.Join(launch, "owner", "cloned-recovered")
	if got := testGit(t, restored, "rev-parse", "HEAD"); got != head {
		t.Fatalf("restored head = %s, want %s", got, head)
	}
	if got := testGit(t, restored, "branch", "--show-current"); got != "task" {
		t.Fatalf("restored branch = %q", got)
	}
	assertRecoveryFile(t, filepath.Join(restored, "committed.txt"), "edited\n")
	assertRecoveryFile(t, filepath.Join(restored, "loose.txt"), "loose\n")
	if _, err := os.Stat(filepath.Join(restored, "doomed.txt")); !os.IsNotExist(err) {
		t.Fatalf("a deleted file came back: %v", err)
	}
	if got := testGit(t, restored, "show", "side:side.txt"); got != "side.txt" {
		t.Fatalf("side branch = %q", got)
	}
	testGit(t, restored, "stash", "apply", tree.Stashes[0])
	assertRecoveryFile(t, filepath.Join(restored, "README.md"), "stashed\n")
}

func TestRecoveryRestoresACloneWithNoOriginOutsideTheShadow(t *testing.T) {
	runtime, lease, _, _ := recoverySession(t)
	first := shadowClone(t, lease, "fresh", "init", "--initial-branch=main")
	commitRecoveryFile(t, first, "only.txt")
	second := shadowClone(t, lease, "copy", "clone", first)
	writeRecoveryFile(t, filepath.Join(second, "only.txt"), "edited in the copy\n")

	record := snapshotRecovery(t, runtime, lease)

	for _, relative := range []string{"owner/fresh", "owner/copy"} {
		if tree := recoveryTree(t, record, relative); tree.Origin != "" || tree.Bundle == "" || tree.Unpushed != 1 {
			t.Fatalf("%s = %+v, want a self-contained bundle", relative, tree)
		}
	}
	report, launch := restartAndRecover(t, runtime, lease)
	runPrintedRestore(t, report, "owner/fresh")
	runPrintedRestore(t, report, "owner/copy")
	assertRecoveryFile(t, filepath.Join(launch, "owner", "fresh-recovered", "only.txt"), "only.txt\n")
	assertRecoveryFile(t, filepath.Join(launch, "owner", "copy-recovered", "only.txt"), "edited in the copy\n")
}

func TestRecoveryRestoresADetachedCommitInAClone(t *testing.T) {
	runtime, lease, repository, _ := recoverySession(t)
	clone := shadowClone(t, lease, "cloned", "clone", testGit(t, repository, "remote", "get-url", "origin"))
	testGit(t, clone, "switch", "--detach")
	commitRecoveryFile(t, clone, "loose-commit.txt")
	head := testGit(t, clone, "rev-parse", "HEAD")
	snapshotRecovery(t, runtime, lease)

	report, launch := restartAndRecover(t, runtime, lease)
	runPrintedRestore(t, report, "owner/cloned")

	if got := testGit(t, filepath.Join(launch, "owner", "cloned-recovered"), "rev-parse", "HEAD"); got != head {
		t.Fatalf("restored head = %s, want %s", got, head)
	}
}

func TestCloneBundleFollowsTheWorkItHolds(t *testing.T) {
	runtime, lease, repository, _ := recoverySession(t)
	clone := shadowClone(t, lease, "cloned", "clone", testGit(t, repository, "remote", "get-url", "origin"))
	take := func() nativeRecoveryTree {
		return recoveryTree(t, snapshotRecovery(t, runtime, lease), "owner/cloned")
	}
	directory := nativeBundleDir(runtime, nativeRecoveryKey(lease), "owner/cloned")
	if tree := take(); tree.Bundle != "" || len(nativeBundles(directory)) != 0 {
		t.Fatalf("an untouched clone was bundled: %+v", tree)
	}
	writeRecoveryFile(t, filepath.Join(clone, "loose.txt"), "one\n")
	first := take().Bundle
	if again := take().Bundle; again != first {
		t.Fatalf("an unchanged clone made a new bundle: %s then %s", first, again)
	}
	writeRecoveryFile(t, filepath.Join(clone, "loose.txt"), "two\n")
	second := take().Bundle
	if held := nativeBundles(directory); second == first || len(held) != 1 || held[0] != second {
		t.Fatalf("bundles = %v, want only %s", held, second)
	}

	// A pass that cannot read the clone keeps the last good copy.
	if err := os.Rename(filepath.Join(clone, ".git", "HEAD"), filepath.Join(clone, ".git", "HEAD.away")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := snapshotNativeShadows(runtime, &out); err == nil {
		t.Fatal("an unreadable clone passed")
	}
	var report bytes.Buffer
	if err := writeNativeRecovery(runtime, lease.ID, "", "claude", &report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report.String(), "only an earlier bundle holds any of it: "+second) {
		t.Fatalf("report loses the earlier bundle:\n%s", report.String())
	}
	if err := os.Rename(filepath.Join(clone, ".git", "HEAD.away"), filepath.Join(clone, ".git", "HEAD")); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(filepath.Join(clone, "loose.txt")); err != nil {
		t.Fatal(err)
	}
	if tree := take(); tree.Bundle != "" || len(nativeBundles(directory)) != 0 {
		t.Fatalf("a bundle outlived its work: %+v %v", tree, nativeBundles(directory))
	}
}

func TestRecoveryNamesACloneItCouldNotSaveAsUnprotected(t *testing.T) {
	runtime, lease, _, _ := recoverySession(t)
	clone := shadowClone(t, lease, "unborn", "init", "--initial-branch=main")
	writeRecoveryFile(t, filepath.Join(clone, "loose.txt"), "loose\n")
	if err := snapshotNativeShadows(runtime, io.Discard); err == nil {
		t.Fatal("a clone with no commit passed")
	}

	report, _ := restartAndRecover(t, runtime, lease)

	if !strings.Contains(report, "owner/unborn: could not be snapshotted") || !strings.Contains(report, "UNPROTECTED") {
		t.Fatalf("report does not name the clone as unprotected:\n%s", report)
	}
}

func TestExpiryRemovesACloneBundle(t *testing.T) {
	runtime, lease, _, _ := recoverySession(t)
	clone := shadowClone(t, lease, "fresh", "init", "--initial-branch=main")
	commitRecoveryFile(t, clone, "only.txt")
	bundle := recoveryTree(t, snapshotRecovery(t, runtime, lease), "owner/fresh").Bundle
	later := runtime
	later.Now = runtime.Now.Add(nativeWIPKeep + time.Hour)

	expireNativeRecoveries(later, map[string]bool{})

	if _, err := os.Stat(bundle); !os.IsNotExist(err) {
		t.Fatalf("bundle outlived its record: %v", err)
	}
}

func TestDurableOriginDropsCredentialsAndShadowPaths(t *testing.T) {
	runtime, lease, _, checkout := recoverySession(t)
	clone := shadowClone(t, lease, "fresh", "init", "--initial-branch=main")
	for remote, want := range map[string]string{
		"https://user:secret@example.com/owner/one.git": "https://example.com/owner/one.git",   // trufflehog:ignore (fake credential under test)
		"ssh://git:secret@example.com/owner/one.git":    "ssh://git@example.com/owner/one.git", // trufflehog:ignore (fake credential under test)
		"git@example.com:owner/one.git":                 "git@example.com:owner/one.git",
		checkout:                                        "",
		"../unborn-and-missing":                         "",
	} {
		_, _ = nativeGit(clone, "remote", "remove", "origin")
		testGit(t, clone, "remote", "add", "origin", remote)
		if got := nativeDurableOrigin(t.Context(), runtime, lease, clone); got != want {
			t.Fatalf("origin %s = %q, want %q", remote, got, want)
		}
	}
}
