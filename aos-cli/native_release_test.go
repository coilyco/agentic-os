package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// releasedSession is one finished session with a worktree on branch aos/claude/<id>.
func releasedSession(t *testing.T, root, id string) (nativeRuntime, string, nativeLease) {
	t.Helper()
	repository, _ := createNativeTestRepository(t, root, "owner", "one")
	runtime := nativeTestRuntime(t, root)
	sessionRoot := filepath.Join(root, "sessions", id)
	worktree := filepath.Join(sessionRoot, "projects", "owner", "one")
	branch := "aos/claude/" + id
	testGit(t, repository, "worktree", "add", "-b", branch, worktree, "main")
	released := runtime.Now
	lease := nativeLease{
		ID: id, Harness: "claude", SessionRoot: sessionRoot,
		DeadSince: &released, Released: &released,
		Artifacts: []nativeArtifact{{Repository: repository, Worktree: worktree, Branch: branch}},
	}
	leases := nativeStatePath(runtime, "leases")
	if err := os.MkdirAll(leases, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeNativeJSON(filepath.Join(leases, id+".json"), lease); err != nil {
		t.Fatal(err)
	}
	return runtime, repository, lease
}

// inspectThenClean asks the dry run and then the cleaner, which must agree.
func inspectThenClean(t *testing.T, runtime nativeRuntime, lease nativeLease) (nativeShadowSession, string) {
	t.Helper()
	report, err := inspectNativeShadows(runtime)
	if err != nil || len(report.Sessions) != 1 {
		t.Fatalf("inspect = %d session(s), %v", len(report.Sessions), err)
	}
	var log bytes.Buffer
	runtime.Stderr = &log
	if _, err := cleanDeadNativeSessions(runtime); err != nil {
		t.Fatal(err)
	}
	_, rootErr := os.Stat(lease.SessionRoot)
	if removed := os.IsNotExist(rootErr); removed != report.Sessions[0].Releasable {
		t.Fatalf("dry run said releasable=%v, cleaner removed=%v (%q)\n%s",
			report.Sessions[0].Releasable, removed, report.Sessions[0].Held, log.String())
	}
	return report.Sessions[0], log.String()
}

// The worktree's HEAD is on no remote after a squash merge. COI-4967.
func TestAReleasedSessionOnASquashMergedBranchIsCleanedAndLogged(t *testing.T) {
	root := t.TempDir()
	runtime, repository, lease := releasedSession(t, root, "aa11")
	worktree := lease.Artifacts[0].Worktree
	commitFile(t, worktree, "one.txt", "first")
	testGit(t, worktree, "push", "-u", "origin", "aos/claude/aa11")
	squashMerge(t, repository, "aos/claude/aa11")

	session, log := inspectThenClean(t, runtime, lease)
	if !session.Releasable || !strings.Contains(log, "released session aa11") {
		t.Fatalf("releasable = %v (%q), log = %q", session.Releasable, session.Held, log)
	}
}

// Main rewriting the same lines defeats every content test, so the merged pull
// request is what says the branch landed. An unmerged one says nothing.
func TestABranchHeadingAMergedPullRequestIsReleased(t *testing.T) {
	for name, merged := range map[string]bool{"merged": true, "closed unmerged": false} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			runtime, repository, lease := releasedSession(t, root, "dd44")
			worktree := lease.Artifacts[0].Worktree
			commitFile(t, worktree, "one.txt", "first")
			testGit(t, worktree, "push", "origin", "HEAD:refs/pull/7/head")
			if merged {
				testGit(t, repository, "merge", "--squash", "aos/claude/dd44")
				testGit(t, repository, "commit", "-m", "land it (#7)")
			}
			commitFile(t, repository, "one.txt", "rewritten")
			testGit(t, repository, "push", "origin", "main")

			session, log := inspectThenClean(t, runtime, lease)
			if session.Releasable != merged {
				t.Fatalf("releasable = %v, held = %q, log = %q", session.Releasable, session.Held, log)
			}
		})
	}
}

// A branch the session named itself holds it, checked out or not. COI-5567.
func TestAnUnpushedBranchBesideTheLeaseBranchHoldsTheSession(t *testing.T) {
	for name, switchBack := range map[string]bool{"checked out": false, "switched away": true} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			runtime, _, lease := releasedSession(t, root, "bb22")
			worktree := lease.Artifacts[0].Worktree
			testGit(t, worktree, "switch", "-c", "aos/claude/own-name")
			commitFile(t, worktree, "kept.txt", "kept")
			if switchBack {
				testGit(t, worktree, "switch", "aos/claude/bb22")
			}

			session, log := inspectThenClean(t, runtime, lease)
			for _, text := range []string{session.Held, log} {
				if !strings.Contains(text, "branch aos/claude/own-name: 1 commit(s)") {
					t.Fatalf("the branch is not named: held = %q, log = %q", session.Held, log)
				}
			}
		})
	}
}

// A clone made under the session root goes with it, so its work holds the
// session. A test fixture does not, having no network remote or no fetched ref.
func TestWorkNestedUnderTheSessionRootHoldsIt(t *testing.T) {
	for name, tc := range map[string]struct {
		remote  string
		fetched bool
	}{
		"a real clone":                  {"https://example.invalid/owner/two.git", true},
		"a fixture with no remote":      {"", false},
		"a fixture that never fetched":  {"https://example.invalid/owner/two.git", false},
		"a fixture with a local remote": {"file:///nowhere/two.git", true},
	} {
		held := name == "a real clone"
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			runtime, _, lease := releasedSession(t, root, "cc33")
			clone := filepath.Join(lease.SessionRoot, "tmp", "two")
			testGit(t, root, "init", "--initial-branch=main", clone)
			testGit(t, clone, "config", "user.email", "test@example.com")
			testGit(t, clone, "config", "user.name", "AOS Test")
			commitFile(t, clone, "a.txt", "a")
			if tc.remote != "" {
				testGit(t, clone, "remote", "add", "origin", tc.remote)
				if tc.fetched {
					testGit(t, clone, "update-ref", "refs/remotes/origin/main", "HEAD")
				}
				testGit(t, clone, "switch", "-c", "side")
				commitFile(t, clone, "b.txt", "b")
				testGit(t, clone, "switch", "main")
			}

			session, log := inspectThenClean(t, runtime, lease)
			if session.Releasable == held {
				t.Fatalf("releasable = %v, held = %q", session.Releasable, session.Held)
			}
			if held && !strings.Contains(log, "branch side: 1 commit(s)") {
				t.Fatalf("log = %q", log)
			}
		})
	}
}

// Roots are read side by side and acted on in lease order, so the same roots
// stay and go at any pool size. COI-6196
func TestSessionRootsReadSideBySideKeepTheHeldOneAndReleaseTheRest(t *testing.T) {
	for _, limit := range []string{"1", "8"} {
		t.Run("pool "+limit, func(t *testing.T) {
			t.Setenv(nativeParallelEnv, limit)
			root := t.TempDir()
			runtime, repository, held := releasedSession(t, root, "aa11")
			makeClone := func(sessionRoot string, remote bool) {
				clone := filepath.Join(sessionRoot, "tmp", "two")
				testGit(t, root, "init", "--initial-branch=main", clone)
				testGit(t, clone, "config", "user.email", "test@example.com")
				testGit(t, clone, "config", "user.name", "AOS Test")
				commitFile(t, clone, "a.txt", "a")
				if remote {
					testGit(t, clone, "remote", "add", "origin", "https://example.invalid/owner/two.git")
					testGit(t, clone, "update-ref", "refs/remotes/origin/main", "HEAD")
					testGit(t, clone, "switch", "-c", "side")
					commitFile(t, clone, "b.txt", "b")
					testGit(t, clone, "switch", "main")
				}
			}
			makeClone(held.SessionRoot, true)
			others := []nativeLease{}
			for _, id := range []string{"bb22", "cc33"} {
				sessionRoot := filepath.Join(root, "sessions", id)
				worktree := filepath.Join(sessionRoot, "projects", "owner", "one")
				branch := "aos/claude/" + id
				testGit(t, repository, "worktree", "add", "-b", branch, worktree, "main")
				released := runtime.Now
				lease := nativeLease{
					ID: id, Harness: "claude", SessionRoot: sessionRoot,
					DeadSince: &released, Released: &released,
					Artifacts: []nativeArtifact{{Repository: repository, Worktree: worktree, Branch: branch}},
				}
				if err := writeNativeJSON(nativeStatePath(runtime, "leases", id+".json"), lease); err != nil {
					t.Fatal(err)
				}
				makeClone(sessionRoot, false)
				others = append(others, lease)
			}

			var log bytes.Buffer
			runtime.Stderr = &log
			if _, err := cleanDeadNativeSessions(runtime); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(held.SessionRoot); err != nil {
				t.Fatalf("the session holding a real clone's work was removed: %v\n%s", err, log.String())
			}
			if !strings.Contains(log.String(), "preserving session aa11") ||
				!strings.Contains(log.String(), "branch side: 1 commit(s)") {
				t.Fatalf("the held session is not named: %q", log.String())
			}
			for _, lease := range others {
				if _, err := os.Stat(lease.SessionRoot); !os.IsNotExist(err) {
					t.Fatalf("session %s was not released: %v\n%s", lease.ID, err, log.String())
				}
				if !strings.Contains(log.String(), "released session "+lease.ID) {
					t.Fatalf("session %s is not logged as released: %q", lease.ID, log.String())
				}
			}
		})
	}
}
