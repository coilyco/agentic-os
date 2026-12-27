package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func nativeFleetPassFixture(t *testing.T) (nativeRuntime, string) {
	t.Helper()
	root := t.TempDir()
	repository, _ := createNativeTestRepository(t, root, "owner", "one")
	fixture := nativeTestRuntime(t, root)
	writeNativeTestPlan(t, fixture.PlanFile, "one")
	writeNativeTestList(t, fixture.FleetFile, "owner")
	return fixture, repository
}

func TestNativeLaunchLeavesTheFleetPassToTheDetachedRun(t *testing.T) {
	fixture, _ := nativeFleetPassFixture(t)

	workspace, err := prepareNativeLaunchWorkspaceWithOptions(fixture, "codex", nativeLaunchOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if !workspace.FleetPassDue {
		t.Fatal("a launch with no recorded pass did not ask for one")
	}
	if _, err := os.Stat(nativeStatePath(fixture, "sweep.json")); !os.IsNotExist(err) {
		t.Fatalf("the launch ran the pass itself: %v", err)
	}
	if err := runNativeFleetPass(fixture); err != nil {
		t.Fatal(err)
	}
	var state nativeSweepState
	if err := readNativeJSON(nativeStatePath(fixture, "sweep.json"), &state); err != nil {
		t.Fatalf("the detached pass recorded nothing: %v", err)
	}
	if !state.LastSweep.Equal(fixture.Now) {
		t.Fatalf("pass recorded %s, want %s", state.LastSweep, fixture.Now)
	}
	if _, lease := onlyNativeLease(t, fixture); len(lease.Artifacts) != 1 {
		t.Fatalf("the pass disturbed the session lease: %d artifacts", len(lease.Artifacts))
	}
	if again, _ := nativeSweepDue(fixture); again {
		t.Fatal("the pass left itself due")
	}
}

func TestNativeLaunchSkipsTheFleetPassBetweenPasses(t *testing.T) {
	fixture, _ := nativeFleetPassFixture(t)
	if err := writeNativeJSON(nativeStatePath(fixture, "sweep.json"), nativeSweepState{
		Format: "agentic-os.native-sweep.v1", LastSweep: fixture.Now,
		Candidates: map[string]nativeCandidate{},
	}); err != nil {
		t.Fatal(err)
	}

	workspace, err := prepareNativeLaunchWorkspaceWithOptions(fixture, "codex", nativeLaunchOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if workspace.FleetPassDue {
		t.Fatal("a launch inside the interval asked for a pass")
	}
}

// A second launch must not queue behind a pass that is still fetching.
func TestNativeLaunchDoesNotWaitOnARunningFleetPass(t *testing.T) {
	fixture, _ := nativeFleetPassFixture(t)
	passLock := filepath.Join(fixture.StateRoot, nativeFleetPassLock+".lock")
	if err := os.MkdirAll(passLock, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeNativeJSON(nativeLockOwnerPath(passLock), nativeLockOwner{
		PID: fixture.PID, ProcessStart: fixture.ProcessStart, Acquired: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	began := time.Now()
	if _, err := prepareNativeLaunchWorkspaceWithOptions(fixture, "codex", nativeLaunchOptions{}); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(began); waited > 10*time.Second {
		t.Fatalf("launch took %s behind a running pass", waited)
	}
	if err := runNativeFleetPass(fixture); err != nil {
		t.Fatalf("a second pass was not turned away quietly: %v", err)
	}
	if _, err := os.Stat(nativeStatePath(fixture, "sweep.json")); !os.IsNotExist(err) {
		t.Fatalf("a second pass ran beside the first: %v", err)
	}
}

// The pass reads leases to learn what is held, so the claim has to exist before
// the add that creates the branch.
func TestNativeLeaseIsWrittenBeforeTheWorktreeIsAdded(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the probe is a shell hook")
	}
	fixture, repository := nativeFleetPassFixture(t)
	seen := filepath.Join(t.TempDir(), "leases-at-branch-creation")
	hook := "#!/bin/sh\n[ \"$1\" = prepared ] || exit 0\n" +
		"while read old new ref; do case \"$ref\" in refs/heads/aos/*) " +
		"ls '" + filepath.Join(fixture.StateRoot, "leases") + "' > '" + seen + "' 2>/dev/null ;; esac; done\n"
	hookPath := filepath.Join(repository, ".git", "hooks", "reference-transaction")
	if err := os.MkdirAll(filepath.Dir(hookPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hookPath, []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := prepareNativeLaunchWorkspaceWithOptions(fixture, "codex", nativeLaunchOptions{}); err != nil {
		t.Fatal(err)
	}

	listed, err := os.ReadFile(seen)
	if err != nil {
		t.Fatalf("the branch was created and the hook never saw it: %v", err)
	}
	if !strings.HasSuffix(strings.TrimSpace(string(listed)), ".json") {
		t.Fatalf("no lease existed when the branch was created: %q", listed)
	}
}

// A session that claims a branch after the pass took its snapshot still keeps it.
func TestNativeFleetPassKeepsABranchClaimedAfterTheSnapshot(t *testing.T) {
	cases := []struct {
		name    string
		claimed bool
	}{
		{"claimed by a lease", true},
		{"unclaimed", false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture, repository := nativeFleetPassFixture(t)
			branch := "aos/codex/zz99"
			testGit(t, repository, "branch", branch)
			if testCase.claimed {
				if err := writeNativeJSON(nativeStatePath(fixture, "leases", "zz99.json"), nativeLease{
					Format: "agentic-os.native-lease.v1", ID: "zz99", Harness: "codex",
					PID: fixture.PID, ProcessStart: fixture.ProcessStart,
					Artifacts: []nativeArtifact{{Repository: repository, Branch: branch}},
				}); err != nil {
					t.Fatal(err)
				}
			}
			projection, err := resolveExpectedRepositories(fixture)
			if err != nil {
				t.Fatal(err)
			}

			if err := runNativeWorkspaceSweep(
				fixture, projection.Resident, projection.Expected, nativeLiveWorktrees{},
				nativeSweepState{Format: "agentic-os.native-sweep.v1", Candidates: map[string]nativeCandidate{}},
			); err != nil {
				t.Fatal(err)
			}

			kept := testGit(t, repository, "branch", "--list", branch) != ""
			if kept != testCase.claimed {
				t.Fatalf("branch kept = %v, want %v", kept, testCase.claimed)
			}
		})
	}
}
