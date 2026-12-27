package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func screenFixture(t *testing.T, name string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "claude-footers", name))
	if err != nil {
		raw, err = os.ReadFile(filepath.Join("testdata", "claude-screens", name))
	}
	if err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return strings.Split(string(raw), "\n")
}

// The fixtures are footers read off a live seat on 2026-11-09, with a shell, then a
// monitor, then nothing running.
func TestBackgroundCountReadsTheClaudeFooter(t *testing.T) {
	for _, test := range []struct {
		fixture string
		seat    string
		count   int
		known   bool
	}{
		{"background-shell.txt", "claude", 1, true},
		{"background-monitor.txt", "claude", 1, true},
		{"no-background.txt", "claude", 0, true},
		{"idle-ready.txt", "claude", 0, true},
		// A footer the width cut, a card that replaced the footer, and another
		// harness's screen each read as unknown, never as zero.
		{"cut-footer.txt", "claude", 0, false},
		{"q1.txt", "claude", 0, false},
		{"background-shell.txt", "codex", 0, false},
	} {
		count, known := backgroundCount(test.seat, screenFixture(t, test.fixture))
		if count != test.count || known != test.known {
			t.Errorf("%s as %s = (%d, %v), want (%d, %v)", test.fixture, test.seat, count, known, test.count, test.known)
		}
	}
}

func TestBackgroundCountAddsEveryNumberedSegmentAndSkipsTheAgentHint(t *testing.T) {
	lines := []string{"  ⏵⏵ bypass permissions on · 2 shells · 1 monitor · ← 3 agents"}
	if count, known := backgroundCount("claude", lines); count != 3 || !known {
		t.Fatalf("= (%d, %v), want (3, true)", count, known)
	}
}

func TestAnEmptyScreenHasNoKnownBackgroundCount(t *testing.T) {
	if count, known := backgroundCount("claude", nil); known {
		t.Fatalf("an empty screen read as (%d, true)", count)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", dir}, args...)...)
	command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
}

// pushedRepo is a checkout whose only commit is on a remote.
func pushedRepo(t *testing.T, dir string) {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "remote.git")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "init", "-q", "--bare", remote)
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "a")
	runGit(t, dir, "commit", "-q", "-m", "a")
	runGit(t, dir, "remote", "add", "origin", remote)
	runGit(t, dir, "push", "-q", "origin", "main")
}

func TestUnpushedWorkIsEmptyForACheckoutEveryRemoteHas(t *testing.T) {
	root := t.TempDir()
	pushedRepo(t, root)
	if work := unpushedWork(root); work != "" {
		t.Fatalf("a pushed, clean checkout read as holding %q", work)
	}
}

func TestUnpushedWorkNamesACommitNoRemoteHas(t *testing.T) {
	root := t.TempDir()
	pushedRepo(t, root)
	runGit(t, root, "commit", "-q", "--allow-empty", "-m", "local only")
	work := unpushedWork(root)
	if !strings.Contains(work, root) || !strings.Contains(work, "1 commit(s) on no remote") {
		t.Fatalf("unpushedWork = %q, want the path and one commit", work)
	}
}

func TestUnpushedWorkNamesAChangedFile(t *testing.T) {
	root := t.TempDir()
	pushedRepo(t, root)
	if err := os.WriteFile(filepath.Join(root, "b"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	if work := unpushedWork(root); !strings.Contains(work, "1 changed file(s)") {
		t.Fatalf("unpushedWork = %q, want one changed file", work)
	}
}

// shadowRoot is a session shadow's projects directory, laid out as aos lays one out.
func shadowRoot(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "aos", "native", "ab12", "projects")
}

// A seat's own clones sit at <owner>/<repo> in its shadow, found from anywhere in it.
func TestUnpushedWorkFindsACheckoutInTheSeatsShadow(t *testing.T) {
	root := shadowRoot(t)
	repo := filepath.Join(root, "coilyco", "agentic-os")
	pushedRepo(t, repo)
	runGit(t, repo, "commit", "-q", "--allow-empty", "-m", "local only")
	other := filepath.Join(root, "coilyco", "website")
	pushedRepo(t, other)
	for _, dir := range []string{root, other} {
		if work := unpushedWork(dir); !strings.Contains(work, repo) {
			t.Fatalf("unpushedWork(%s) = %q, want the shadow's clone", dir, work)
		}
	}
	if shadowProjects(filepath.Join(filepath.Dir(root), "tmp", "x")) != "" {
		t.Fatal("a shadow's tmp is not its projects")
	}
}

// COI-3784: a seat launched in a shared projects root is never held by a clone beside it.
func TestUnpushedWorkIgnoresCheckoutsTheSeatOnlySitsBeside(t *testing.T) {
	root := t.TempDir()
	foreign := filepath.Join(root, "StrangeLoopGames", "Eco")
	pushedRepo(t, foreign)
	if err := os.WriteFile(filepath.Join(foreign, ".pre-commit-config.yaml"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if work := unpushedWork(root); work != "" {
		t.Fatalf("a foreign clone with an untracked file held the seat: %q", work)
	}
	if work := unpushedWork(filepath.Join(foreign)); !strings.Contains(work, "1 changed file(s)") {
		t.Fatalf("a seat working inside that clone still owns it: %q", work)
	}
}

// COI-3918: a squash-merged branch, and branches the seat is not on, hold nothing.
func TestUnpushedWorkCountsOnlyTheCurrentBranchAndNotWhatLanded(t *testing.T) {
	root := t.TempDir()
	pushedRepo(t, root)
	runGit(t, root, "switch", "-q", "-c", "task")
	if err := os.WriteFile(filepath.Join(root, "b"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "add", "b")
	runGit(t, root, "commit", "-q", "-m", "b on a task branch")
	if work := unpushedWork(root); !strings.Contains(work, "1 commit(s) on no remote") {
		t.Fatalf("unlanded work on the current branch holds: %q", work)
	}
	// Squash it onto main as GitHub would: the same content in a different commit.
	runGit(t, root, "switch", "-q", "main")
	runGit(t, root, "checkout", "task", "--", "b")
	runGit(t, root, "commit", "-q", "-m", "b (#1)")
	runGit(t, root, "push", "-q", "origin", "main")
	runGit(t, root, "fetch", "-q", "origin")
	runGit(t, root, "switch", "-q", "task")
	if work := unpushedWork(root); work != "" {
		t.Fatalf("a squash-merged branch read as holding %q", work)
	}
	runGit(t, root, "switch", "-q", "-c", "stray", "main")
	runGit(t, root, "commit", "-q", "--allow-empty", "-m", "on stray")
	runGit(t, root, "switch", "-q", "main")
	if work := unpushedWork(root); work != "" {
		t.Fatalf("a branch the checkout is not on read as holding %q", work)
	}
}

// writeAndCommit writes body to name and commits it on the current branch.
func writeAndCommit(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", name)
	runGit(t, dir, "commit", "-q", "-m", name)
}

// squashedThenMoved is a checkout on a task branch whose two files main took as one
// commit, after which main took each of later in turn as the content of "one".
func squashedThenMoved(t *testing.T, later ...string) string {
	t.Helper()
	root := t.TempDir()
	squashedAt(t, root, later...)
	return root
}

// squashedAt is squashedThenMoved in the checkout root, which it creates.
func squashedAt(t *testing.T, root string, later ...string) {
	t.Helper()
	pushedRepo(t, root)
	writeAndCommit(t, root, "one", "1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	runGit(t, root, "push", "-q", "origin", "main")
	runGit(t, root, "switch", "-q", "-c", "task")
	writeAndCommit(t, root, "one", "task\n2\n3\n4\n5\n6\n7\n8\n9\n")
	writeAndCommit(t, root, "two", "task\n")
	runGit(t, root, "switch", "-q", "main")
	runGit(t, root, "checkout", "task", "--", "one", "two")
	runGit(t, root, "commit", "-q", "-m", "task (#1)")
	for _, body := range later {
		writeAndCommit(t, root, "one", body)
	}
	runGit(t, root, "push", "-q", "origin", "main")
	runGit(t, root, "switch", "-q", "task")
}

// COI-4824: main moving on after a squash merge does not make the branch unpushed.
func TestUnpushedWorkStaysEmptyWhenMainMovesPastASquashMerge(t *testing.T) {
	for name, later := range map[string]string{
		"another line of a shared file": "task\n2\n3\n4\n5\n6\n7\n8\nmain\n",
		"the same line":                 "main\n2\n3\n4\n5\n6\n7\n8\n9\n",
	} {
		t.Run(name, func(t *testing.T) {
			if work := unpushedWork(squashedThenMoved(t, later)); work != "" {
				t.Fatalf("a merged branch read as holding %q", work)
			}
		})
	}
}

func TestUnpushedWorkStillNamesWhatNeverMerged(t *testing.T) {
	root := squashedThenMoved(t, "main\n2\n3\n4\n5\n6\n7\n8\n9\n")
	writeAndCommit(t, root, "three", "after the merge\n")
	if work := unpushedWork(root); !strings.Contains(work, "3 commit(s) on no remote") {
		t.Fatalf("a commit that never merged read as %q", work)
	}
}

func TestUnpushedWorkRefusesNothingFromARootOrAnEmptyDirectory(t *testing.T) {
	if work := unpushedWork("/"); work != "" {
		t.Fatalf("a seat started at / read as holding %q", work)
	}
	if work := unpushedWork(""); work != "" {
		t.Fatalf("an unknown directory read as holding %q", work)
	}
	if work := unpushedWork(t.TempDir()); work != "" {
		t.Fatalf("a directory with no checkout read as holding %q", work)
	}
}

// customShadow is a session shadow whose root has no aos/native marker in its path, as on
// a host that sets its own sessions root (COI-5904).
func customShadow(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "cache", "aos-native", "ab12", "projects")
}

// seatProcess is a process standing in for the seat's launcher: it works in cwd and was
// launched into the shadow projects names, with nothing of a seat running.
func seatProcess(t *testing.T, cwd, projects string) *ptySession {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the launcher's variable is read from /proc")
	}
	child := exec.Command("sleep", "60")
	child.Dir = cwd
	child.Env = append(os.Environ(), nativeSessionProjectsEnv+"="+projects)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	return &ptySession{name: "seat", pid: child.Process.Pid}
}

// COI-5904: the launcher works in the home directory, and a shadow root of its own has no
// marker, so neither the cwd nor the path named the seat's clones.
func TestCloseRefusesASeatWhoseShadowHoldsAnUnpushedCommit(t *testing.T) {
	projects := customShadow(t)
	repo := filepath.Join(projects, "coilyco", "agentic-os")
	pushedRepo(t, repo)
	runGit(t, repo, "commit", "-q", "--allow-empty", "-m", "local only")
	for name, cwd := range map[string]string{"outside the shadow": t.TempDir(), "in the shadow": projects} {
		err := closeUnpushed(seatProcess(t, cwd, projects), false)
		if err == nil || !strings.Contains(err.Error(), repo) || !strings.Contains(err.Error(), "1 commit(s) on no remote") {
			t.Errorf("launcher %s: close = %v, want a refusal naming %s", name, err, repo)
		}
	}
}

// scratchpadOf is the scratchpad a Claude seat gets beside its shadow's projects.
func scratchpadOf(projects string) string {
	return filepath.Join(filepath.Dir(projects), "tmp", "claude-1000", "s", "ab12", "scratchpad")
}

// COI-6052: a worktree the seat made under its scratchpad holds the close like a clone in
// the shadow, and a pushed clean one does not.
func TestCloseRefusesASeatWhoseScratchpadHoldsUncommittedWork(t *testing.T) {
	projects := customShadow(t)
	pushedRepo(t, filepath.Join(projects, "coilyco", "agentic-os"))
	clean := filepath.Join(scratchpadOf(projects), "wt-clean")
	pushedRepo(t, clean)
	if err := closeUnpushed(seatProcess(t, t.TempDir(), projects), false); err != nil {
		t.Fatalf("a clean pushed scratch clone refused the close: %v", err)
	}
	dirty := filepath.Join(scratchpadOf(projects), "wt-dirty")
	pushedRepo(t, dirty)
	if err := os.WriteFile(filepath.Join(dirty, "new"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := closeUnpushed(seatProcess(t, t.TempDir(), projects), false)
	if err == nil || !strings.Contains(err.Error(), dirty) || !strings.Contains(err.Error(), "1 changed file(s)") {
		t.Fatalf("close = %v, want a refusal naming %s", err, dirty)
	}
	if err := closeUnpushed(seatProcess(t, t.TempDir(), projects), true); err != nil {
		t.Fatalf("force still refused: %v", err)
	}
}

func TestCloseRefusesASeatWhoseScratchpadHoldsAnUnpushedCommit(t *testing.T) {
	projects := customShadow(t)
	if err := os.MkdirAll(projects, 0o755); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(scratchpadOf(projects), "clones", "infrastructure")
	pushedRepo(t, nested)
	runGit(t, nested, "commit", "-q", "--allow-empty", "-m", "local only")
	err := closeUnpushed(seatProcess(t, t.TempDir(), projects), false)
	if err == nil || !strings.Contains(err.Error(), nested) || !strings.Contains(err.Error(), "1 commit(s) on no remote") {
		t.Fatalf("close = %v, want a refusal naming %s", err, nested)
	}
}

// COI-3639: a seat whose only branches were squash-merged closes without --force, even
// with another seat's local-only branch in the same repository.
func TestCloseLetsASeatGoWhoseOnlyBranchesWereSquashMerged(t *testing.T) {
	projects := customShadow(t)
	repo := filepath.Join(projects, "coilyco", "agentic-os")
	squashedAt(t, repo, "main\n2\n3\n4\n5\n6\n7\n8\n9\n")
	runGit(t, repo, "switch", "-q", "-c", "stray", "main")
	runGit(t, repo, "commit", "-q", "--allow-empty", "-m", "another seat's local work")
	runGit(t, repo, "switch", "-q", "task")
	if err := closeUnpushed(seatProcess(t, t.TempDir(), projects), false); err != nil {
		t.Fatalf("a shadow of squash-merged branches refused the close: %v", err)
	}
}

// COI-3639: the refusal for real local-only work says which branch holds it.
func TestCloseRefusalNamesTheBranchHoldingTheWork(t *testing.T) {
	projects := customShadow(t)
	repo := filepath.Join(projects, "coilyco", "agentic-os")
	pushedRepo(t, repo)
	runGit(t, repo, "switch", "-q", "-c", "eng-platform/real-work")
	runGit(t, repo, "commit", "-q", "--allow-empty", "-m", "local only")
	err := closeUnpushed(seatProcess(t, t.TempDir(), projects), false)
	if err == nil || !strings.Contains(err.Error(), "branch eng-platform/real-work") {
		t.Fatalf("close = %v, want a refusal naming branch eng-platform/real-work", err)
	}
	runGit(t, repo, "switch", "-q", "--detach", "HEAD")
	err = closeUnpushed(seatProcess(t, t.TempDir(), projects), false)
	if err == nil || !strings.Contains(err.Error(), "a detached HEAD") {
		t.Fatalf("close = %v, want a refusal naming a detached HEAD", err)
	}
}

func TestCloseRefusesASeatWhoseShadowHasADirtyTree(t *testing.T) {
	projects := customShadow(t)
	repo := filepath.Join(projects, "coilyco", "agentic-os")
	pushedRepo(t, repo)
	if err := os.WriteFile(filepath.Join(repo, "b"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := closeUnpushed(seatProcess(t, t.TempDir(), projects), false)
	if err == nil || !strings.Contains(err.Error(), "1 changed file(s)") {
		t.Fatalf("close = %v, want a refusal for the dirty tree", err)
	}
}

func TestCloseLetsASeatGoWhoseShadowIsPushedAndCleanOrWhenForced(t *testing.T) {
	projects := customShadow(t)
	repo := filepath.Join(projects, "coilyco", "agentic-os")
	pushedRepo(t, repo)
	seat := seatProcess(t, t.TempDir(), projects)
	if err := closeUnpushed(seat, false); err != nil {
		t.Fatalf("a clean, pushed shadow refused the close: %v", err)
	}
	runGit(t, repo, "commit", "-q", "--allow-empty", "-m", "local only")
	if err := closeUnpushed(seat, true); err != nil {
		t.Fatalf("force still refused: %v", err)
	}
}

// A variable naming a shadow that is gone, or a directory that is no projects root,
// names no clone of the seat's.
func TestCloseIgnoresALauncherVariableThatNamesNoShadow(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "ab12", "projects")
	if err := closeUnpushed(seatProcess(t, t.TempDir(), gone), false); err != nil {
		t.Fatalf("a shadow that is gone refused: %v", err)
	}
	elsewhere := t.TempDir()
	pushedRepo(t, filepath.Join(elsewhere, "coilyco", "x"))
	runGit(t, filepath.Join(elsewhere, "coilyco", "x"), "commit", "-q", "--allow-empty", "-m", "local only")
	if err := closeUnpushed(seatProcess(t, t.TempDir(), elsewhere), false); err != nil {
		t.Fatalf("a directory that is not a projects root refused: %v", err)
	}
}

// COI-5904: git failing, or the budget running out, once read as "no work" and let a
// close through. Neither may.
func TestACheckThatCannotReadACheckoutRefusesTheClose(t *testing.T) {
	projects := customShadow(t)
	if err := os.MkdirAll(filepath.Join(projects, "coilyco", "broken", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := closeUnpushed(seatProcess(t, t.TempDir(), projects), false)
	if err == nil || !strings.Contains(err.Error(), "not verified") {
		t.Fatalf("close = %v, want a refusal because the checkout could not be read", err)
	}
}

func TestACheckThatRunsOutOfTimeRefusesTheClose(t *testing.T) {
	repo := t.TempDir()
	pushedRepo(t, repo)
	expired, cancel := context.WithCancel(context.Background())
	cancel()
	if work := firstWork(expired, []string{repo}, 0); !strings.Contains(work, "not verified") {
		t.Fatalf("a checkout checked after the budget read as %q, want it not verified", work)
	}
	if work := firstWork(expired, nil, 0); !strings.Contains(work, "not verified") {
		t.Fatalf("no checkouts found after the budget read as %q, want it not verified", work)
	}
}

func TestACheckoutWithNoCommitYetHoldsOnlyItsChangedFiles(t *testing.T) {
	root := t.TempDir()
	runGit(t, root, "init", "-q", "-b", "main")
	if work := unpushedWork(root); work != "" {
		t.Fatalf("an empty new checkout read as %q", work)
	}
	if err := os.WriteFile(filepath.Join(root, "a"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if work := unpushedWork(root); !strings.Contains(work, "1 changed file(s)") {
		t.Fatalf("a new checkout with a file read as %q", work)
	}
}

// A shadow with more checkouts than the cap cannot be read whole, so the close refuses
// rather than pass the ones past it (COI-5904).
func TestAShadowBeyondTheCheckoutCapRefusesTheClose(t *testing.T) {
	projects := customShadow(t)
	for index := 0; index < unpushedRepos+3; index++ {
		pushedRepo(t, filepath.Join(projects, "coilyco", "repo"+strings.Repeat("x", index)))
	}
	err := closeUnpushed(seatProcess(t, t.TempDir(), projects), false)
	if err == nil || !strings.Contains(err.Error(), "3 checkouts beyond the cap") {
		t.Fatalf("close = %v, want a refusal naming the 3 checkouts past the cap", err)
	}
}
