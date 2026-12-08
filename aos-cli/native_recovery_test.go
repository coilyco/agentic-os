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

// recoverySession launches one shadow over a toy repository and returns its checkout.
func recoverySession(t *testing.T) (nativeRuntime, nativeLease, string, string) {
	t.Helper()
	root := t.TempDir()
	repository, _ := createNativeTestRepository(t, root, "owner", "one")
	runtime := nativeTestRuntime(t, root)
	writeNativeTestPlan(t, runtime.PlanFile, "one")
	writeNativeTestList(t, runtime.FleetFile, "owner")
	launch, err := prepareNativeLaunch(runtime, "claude")
	if err != nil {
		t.Fatal(err)
	}
	_, lease := onlyNativeLease(t, runtime)
	checkout := filepath.Join(launch, "owner", "one")
	testGit(t, checkout, "config", "user.email", "test@example.com")
	testGit(t, checkout, "config", "user.name", "AOS Test")
	return runtime, lease, repository, checkout
}

func writeRecoveryFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func snapshotRecovery(t *testing.T, runtime nativeRuntime, lease nativeLease) nativeRecovery {
	t.Helper()
	if err := snapshotNativeShadows(runtime, io.Discard); err != nil {
		t.Fatal(err)
	}
	var record nativeRecovery
	if err := readNativeJSON(nativeRecoveryPath(runtime, nativeRecoveryKey(lease)), &record); err != nil {
		t.Fatal(err)
	}
	return record
}

func TestSnapshotLeavesTheWorktreeAndIndexAlone(t *testing.T) {
	runtime, lease, repository, checkout := recoverySession(t)
	writeRecoveryFile(t, filepath.Join(checkout, "README.md"), "edited\n")
	writeRecoveryFile(t, filepath.Join(checkout, "staged.txt"), "staged\n")
	testGit(t, checkout, "add", "staged.txt")
	writeRecoveryFile(t, filepath.Join(checkout, "loose.txt"), "loose\n")
	before := testGit(t, checkout, "status", "--porcelain=v2", "--untracked-files=all")

	record := snapshotRecovery(t, runtime, lease)

	if after := testGit(t, checkout, "status", "--porcelain=v2", "--untracked-files=all"); after != before {
		t.Fatalf("status changed:\n%s\nwant\n%s", after, before)
	}
	if len(record.Trees) != 1 || record.Trees[0].Dirty != 3 {
		t.Fatalf("trees = %+v, want one with 3 dirty files", record.Trees)
	}
	ref := record.Trees[0].Ref
	for file, want := range map[string]string{"README.md": "edited", "staged.txt": "staged", "loose.txt": "loose"} {
		if got := testGit(t, repository, "show", ref+":"+file); got != want {
			t.Fatalf("snapshot %s = %q, want %q", file, got, want)
		}
	}
	first := testGit(t, repository, "rev-parse", ref)
	snapshotRecovery(t, runtime, lease)
	if again := testGit(t, repository, "rev-parse", ref); again != first {
		t.Fatalf("an unchanged tree made a new snapshot: %s then %s", first, again)
	}
}

func TestSnapshotDropsItsRefOnceTheWorktreeIsClean(t *testing.T) {
	runtime, lease, repository, checkout := recoverySession(t)
	writeRecoveryFile(t, filepath.Join(checkout, "loose.txt"), "loose\n")
	ref := snapshotRecovery(t, runtime, lease).Trees[0].Ref
	if err := os.Remove(filepath.Join(checkout, "loose.txt")); err != nil {
		t.Fatal(err)
	}

	snapshotRecovery(t, runtime, lease)

	if output, err := exec.Command("git", "-C", repository, "rev-parse", "-q", "--verify", ref).CombinedOutput(); err == nil {
		t.Fatalf("ref %s outlived a clean worktree at %s", ref, output)
	}
}

// The restart case end to end: the shadow vanishes, and the printed steps bring back
// both the unpushed commit and the uncommitted edit in a successor's worktree.
func TestRecoveryStepsRestoreCommitAndEditAfterTheShadowIsDeleted(t *testing.T) {
	runtime, lease, _, checkout := recoverySession(t)
	testGit(t, checkout, "switch", "-c", "task")
	writeRecoveryFile(t, filepath.Join(checkout, "committed.txt"), "committed\n")
	testGit(t, checkout, "add", "committed.txt")
	testGit(t, checkout, "commit", "-m", "unpushed")
	writeRecoveryFile(t, filepath.Join(checkout, "committed.txt"), "committed then edited\n")
	snapshotRecovery(t, runtime, lease)
	if err := os.RemoveAll(lease.SessionRoot); err != nil {
		t.Fatal(err)
	}
	// A pass after the loss keeps what the last one saved.
	if kept := snapshotRecovery(t, runtime, lease); len(kept.Trees) != 1 || kept.Trees[0].Dirty != 1 {
		t.Fatalf("a pass over the lost shadow overwrote the record: %+v", kept.Trees)
	}
	successor := runtime
	successor.PID, successor.ProcessStart = 0, ""
	successor.Now = runtime.Now.Add(time.Hour)
	successor.RequestedID = "ab84"

	// The daemon asks before the new shadow exists, so the report is written first.
	var report bytes.Buffer
	if err := writeNativeRecovery(successor, lease.ID, successor.RequestedID, "claude", &report); err != nil {
		t.Fatal(err)
	}
	launch, err := prepareNativeLaunch(successor, "claude")
	if err != nil {
		t.Fatal(err)
	}

	text := report.String()
	for _, want := range []string{"Old shadow " + lease.SessionRoot + ": gone.", "New shadow ", "branch task", "1 commit(s) on no remote", "1 uncommitted file(s)"} {
		if !strings.Contains(text, want) {
			t.Fatalf("report lacks %q:\n%s", want, text)
		}
	}
	_, steps, found := strings.Cut(text, "Restore: ")
	if !found {
		t.Fatalf("report names no restore steps:\n%s", text)
	}
	steps, _, _ = strings.Cut(steps, "\n")
	target := filepath.Join(launch, "owner", "one")
	for _, step := range strings.Split(steps, " && ") {
		words := strings.Fields(step)
		command := exec.Command(words[0], words[1:]...)
		command.Env = append(os.Environ(), "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("step %q: %v\n%s", step, err, output)
		}
	}
	if got, err := os.ReadFile(filepath.Join(target, "committed.txt")); err != nil || string(got) != "committed then edited\n" {
		t.Fatalf("restored file = %q, %v", got, err)
	}
	if subject := testGit(t, target, "log", "-1", "--format=%s"); subject != "unpushed" {
		t.Fatalf("restored head = %q, want the unpushed commit", subject)
	}
}

func TestRecoveryWithNoSnapshotSaysEditsAreLost(t *testing.T) {
	runtime, lease, _, _ := recoverySession(t)
	if err := os.RemoveAll(lease.SessionRoot); err != nil {
		t.Fatal(err)
	}
	var report bytes.Buffer
	if err := writeNativeRecovery(runtime, lease.ID, "", "claude", &report); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"gone", "No snapshot", "aos/claude/" + lease.ID} {
		if !strings.Contains(report.String(), want) {
			t.Fatalf("report lacks %q:\n%s", want, report.String())
		}
	}
}
