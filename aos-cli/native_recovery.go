package main

// Snapshots of uncommitted work in live shadows, and what a lost one left behind.
// Design: references/dead-seats.md in tooling-aterm-client.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	nativeRecoveryFormat = "agentic-os.native-recovery.v1"
	nativeWIPRefRoot     = "refs/aos/wip"
	// nativeWIPKeep is how long a snapshot outlives its last write.
	nativeWIPKeep = 30 * 24 * time.Hour
	// nativeWIPFileLimit keeps a stray large untracked file out of the object store.
	nativeWIPFileLimit = 20 << 20
	// nativeSnapshotBound keeps one wedged checkout from stalling the rest.
	nativeSnapshotBound = 60 * time.Second
	nativeRecoveryNamed = 5
)

// nativeRecovery is what one session's checkouts held at its last snapshot. It lives
// in the state root, which a restart keeps.
type nativeRecovery struct {
	Format      string               `json:"format"`
	Key         string               `json:"key"`
	ID          string               `json:"id"`
	Harness     string               `json:"harness"`
	PID         int                  `json:"pid"`
	SessionRoot string               `json:"session_root"`
	Taken       time.Time            `json:"taken"`
	Trees       []nativeRecoveryTree `json:"trees"`
}

type nativeRecoveryTree struct {
	Relative   string `json:"relative"`
	Repository string `json:"repository,omitempty"`
	Branch     string `json:"branch,omitempty"`
	Head       string `json:"head"`
	Unpushed   int    `json:"unpushed,omitempty"`
	Dirty      int    `json:"dirty,omitempty"`
	Ref        string `json:"ref,omitempty"`
	// Clone keeps its objects inside the shadow, so its Ref lives in Bundle, not Repository.
	Clone    bool     `json:"clone,omitempty"`
	Origin   string   `json:"origin,omitempty"`
	Bundle   string   `json:"bundle,omitempty"`
	Branches []string `json:"branches,omitempty"`
	Stashes  []string `json:"stashes,omitempty"`
	Skipped  []string `json:"skipped,omitempty"`
	Failed   string   `json:"failed,omitempty"`
}

func nativeRecoveryPath(runtime nativeRuntime, key string) string {
	return nativeStatePath(runtime, "recovery", key+".json")
}

// nativeRecoveryKey tells apart two sessions that held one code, as a resume may.
func nativeRecoveryKey(lease nativeLease) string {
	return lease.ID + "-" + strconv.Itoa(lease.PID)
}

func readNativeRecoveries(runtime nativeRuntime) []nativeRecovery {
	paths, _ := filepath.Glob(nativeStatePath(runtime, "recovery", "*.json"))
	found := make([]nativeRecovery, 0, len(paths))
	for _, path := range paths {
		var record nativeRecovery
		if readNativeJSON(path, &record) == nil && record.Format == nativeRecoveryFormat {
			found = append(found, record)
		}
	}
	sort.Slice(found, func(a, b int) bool { return found[a].Taken.Before(found[b].Taken) })
	return found
}

func readNativeLeases(runtime nativeRuntime) ([]nativeLease, error) {
	paths, err := filepath.Glob(nativeStatePath(runtime, "leases", "*.json"))
	if err != nil {
		return nil, err
	}
	leases := make([]nativeLease, 0, len(paths))
	for _, path := range paths {
		var lease nativeLease
		if readNativeJSON(path, &lease) == nil {
			leases = append(leases, lease)
		}
	}
	return leases, nil
}

// snapshotNativeShadows records every live session's checkouts, saving uncommitted work
// as a commit on a local ref without touching a worktree or its index.
func snapshotNativeShadows(runtime nativeRuntime, out io.Writer) error {
	leases, err := readNativeLeases(runtime)
	if err != nil {
		return fmt.Errorf("read native leases: %w", err)
	}
	pids := make([]int, 0, len(leases))
	for _, lease := range leases {
		pids = append(pids, lease.PID)
	}
	probe := probeNativeProcesses(pids)
	live := map[string]bool{}
	sessions, saved := 0, 0
	var failures []string
	for _, lease := range leases {
		if !probe.leaseIsLive(lease) {
			continue
		}
		live[nativeRecoveryKey(lease)] = true
		record, err := snapshotNativeLease(runtime, lease, nativeRecoveryKey(lease))
		if err != nil {
			failures = append(failures, lease.ID+": "+err.Error())
			continue
		}
		sessions++
		for _, tree := range record.Trees {
			if tree.Dirty > 0 && tree.Ref != "" {
				saved++
			}
			if tree.Failed != "" {
				failures = append(failures, lease.ID+" "+tree.Relative+": "+tree.Failed)
			}
		}
	}
	expireNativeRecoveries(runtime, live)
	fmt.Fprintf(out, "snapshot: %d live session(s), %d checkout(s) with uncommitted work saved\n", sessions, saved)
	if len(failures) > 0 {
		return fmt.Errorf("snapshot missed %s", strings.Join(failures, "; "))
	}
	return nil
}

// nativeSessionCheckouts are every checkout at <projects>/<name> or <owner>/<repo>,
// which covers the linked worktrees and whatever the seat added beside them.
func nativeSessionCheckouts(projects string) []string {
	var found []string
	for _, pattern := range []string{"*/.git", "*/*/.git"} {
		matches, _ := filepath.Glob(filepath.Join(projects, pattern))
		for _, match := range matches {
			if path := filepath.Dir(match); !humanWorkdir(path) {
				found = append(found, path)
			}
		}
	}
	return found
}

func snapshotNativeLease(runtime nativeRuntime, lease nativeLease, key string) (nativeRecovery, error) {
	record := nativeRecovery{
		Format: nativeRecoveryFormat, Key: key, ID: lease.ID, Harness: lease.Harness,
		PID: lease.PID, SessionRoot: lease.SessionRoot, Taken: runtime.Now,
	}
	checkouts := nativeSessionCheckouts(lease.SessionProjects)
	// A shadow that is already gone must never overwrite what was last saved from it.
	if len(checkouts) == 0 {
		return record, nil
	}
	for _, path := range checkouts {
		ctx, cancel := context.WithTimeout(context.Background(), nativeSnapshotBound)
		record.Trees = append(record.Trees, snapshotNativeTree(ctx, runtime, lease, key, path))
		cancel()
	}
	if err := writeNativeJSON(nativeRecoveryPath(runtime, key), record); err != nil {
		return record, err
	}
	pruneNativeBundles(runtime, record)
	return record, nil
}

// nativeGitOut is git's stdout alone, since a warning on stderr would corrupt a hash.
func nativeGitOut(ctx context.Context, directory string, env []string, stdin io.Reader, args ...string) (string, error) {
	command := exec.CommandContext(ctx, "git", append([]string{"-C", directory, "--no-optional-locks"}, args...)...)
	command.Env = append(append(os.Environ(), "GIT_TERMINAL_PROMPT=0"), env...)
	command.Stdin = stdin
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimRight(stdout.String(), "\n"), nil
}

func nulList(text string) []string {
	return slices.DeleteFunc(strings.Split(text, "\x00"), func(item string) bool { return item == "" })
}

func snapshotNativeTree(ctx context.Context, runtime nativeRuntime, lease nativeLease, key, path string) nativeRecoveryTree {
	tree := nativeRecoveryTree{}
	if relative, inside := relativeWithin(lease.SessionProjects, path); inside {
		tree.Relative = filepath.ToSlash(relative)
	}
	git := func(args ...string) (string, error) { return nativeGitOut(ctx, path, nil, nil, args...) }
	fail := func(err error) nativeRecoveryTree {
		return failNativeTree(runtime, key, path, tree, err)
	}
	common, err := git("rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return fail(err)
	}
	tree.Clone = pathInside(lease.SessionRoot, common)
	if tree.Head, err = git("rev-parse", "--verify", "HEAD"); err != nil {
		return fail(err)
	}
	tree.Branch, _ = git("symbolic-ref", "--short", "-q", "HEAD")
	count, err := git("rev-list", "--count", "HEAD", "--not", "--remotes=origin")
	if err != nil {
		return fail(err)
	}
	tree.Unpushed, _ = strconv.Atoi(count)
	changed, err := git("diff", "--name-only", "--no-renames", "-z", "HEAD", "--")
	if err != nil {
		return fail(err)
	}
	untracked, err := git("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return fail(err)
	}
	files := append(nulList(changed), nulList(untracked)...)
	slices.Sort(files)
	tree.Dirty = len(slices.Compact(files))
	if tree.Clone {
		if err := bundleNativeClone(ctx, runtime, lease, key, path, &tree, nulList(untracked)); err != nil {
			return fail(err)
		}
		return tree
	}
	tree.Repository = common
	if filepath.Base(common) == ".git" {
		tree.Repository = filepath.Dir(common)
	}
	ref := nativeWIPRef(key, tree.Relative)
	switch {
	case tree.Dirty > 0:
		if tree.Skipped, err = commitNativeSnapshot(ctx, runtime, path, ref, tree.Head, nulList(untracked)); err != nil {
			return fail(err)
		}
		tree.Ref = ref
	case tree.Branch == "" && tree.Unpushed > 0:
		// Detached commits have no branch to keep them once the worktree is pruned.
		if _, err = git("update-ref", ref, tree.Head); err != nil {
			return fail(err)
		}
		tree.Ref = ref
	default:
		_, _ = git("update-ref", "-d", ref)
	}
	return tree
}

// pathInside compares resolved paths, since git reports /private/tmp for /tmp.
func pathInside(root, path string) bool {
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	_, inside := relativeWithin(root, path)
	return inside
}

var nativeRefUnsafe = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

func nativeWIPRef(key, relative string) string {
	parts := strings.Split(relative, "/")
	for index, part := range parts {
		parts[index] = nativeRefUnsafe.ReplaceAllString(part, "-")
	}
	return nativeWIPRefRoot + "/" + key + "/" + strings.Join(parts, "/")
}

// commitNativeSnapshot builds the worktree's tree in a copy of its index and points ref
// at a commit of it over head. It names the untracked files too large to take.
func commitNativeSnapshot(ctx context.Context, runtime nativeRuntime, path, ref, head string, untracked []string) ([]string, error) {
	index, err := nativeGitOut(ctx, path, nil, nil, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp("", "aos-wip-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	copied := filepath.Join(scratch, "index")
	if err := copyNativeIndex(index, copied); err != nil {
		return nil, err
	}
	env := []string{"GIT_INDEX_FILE=" + copied, "GIT_LITERAL_PATHSPECS=1"}
	if _, err := nativeGitOut(ctx, path, env, nil, "add", "-u"); err != nil {
		return nil, err
	}
	var take bytes.Buffer
	var skipped []string
	for _, file := range untracked {
		info, err := os.Lstat(filepath.Join(path, file))
		switch {
		case err != nil || info.IsDir():
		case info.Size() > nativeWIPFileLimit:
			skipped = append(skipped, file)
		default:
			take.WriteString(file)
			take.WriteByte(0)
		}
	}
	if take.Len() > 0 {
		if _, err := nativeGitOut(ctx, path, env, &take, "add", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
			return nil, err
		}
	}
	written, err := nativeGitOut(ctx, path, env, nil, "write-tree")
	if err != nil {
		return nil, err
	}
	// An unchanged snapshot keeps its commit, so an idle seat writes no new objects.
	if held, err := nativeGitOut(ctx, path, nil, nil, "log", "-1", "--format=%T %P", ref, "--"); err == nil && held == written+" "+head {
		return skipped, nil
	}
	identity := []string{
		"GIT_AUTHOR_NAME=aos snapshot", "GIT_AUTHOR_EMAIL=aos@localhost",
		"GIT_COMMITTER_NAME=aos snapshot", "GIT_COMMITTER_EMAIL=aos@localhost",
	}
	commit, err := nativeGitOut(ctx, path, identity, nil, "commit-tree", "--no-gpg-sign", written, "-p", head, "-m", "aos snapshot of uncommitted work")
	if err != nil {
		return nil, err
	}
	_, err = nativeGitOut(ctx, path, nil, nil, "update-ref", "--create-reflog", "-m", "aos snapshot", ref, commit)
	return skipped, err
}

// copyNativeIndex keeps the index's mtime, which git's racy-clean check reads.
func copyNativeIndex(source, target string) error {
	info, err := os.Stat(source)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		return err
	}
	return os.Chtimes(target, info.ModTime(), info.ModTime())
}

func expireNativeRecoveries(runtime nativeRuntime, live map[string]bool) {
	for _, record := range readNativeRecoveries(runtime) {
		if live[record.Key] || runtime.Now.Sub(record.Taken) < nativeWIPKeep {
			continue
		}
		for _, tree := range record.Trees {
			if tree.Ref != "" && tree.Repository != "" {
				_, _ = nativeGit(tree.Repository, "update-ref", "-d", tree.Ref)
			}
		}
		removeNativeBundles(runtime, record.Key)
		_ = os.Remove(nativeRecoveryPath(runtime, record.Key))
	}
}

// writeNativeRecovery says what session old left behind, to the seat now in successor.
func writeNativeRecovery(runtime nativeRuntime, old, successor, harness string, out io.Writer) error {
	if !nativeValidSessionID(old) || (successor != "" && !nativeValidSessionID(successor)) {
		return fmt.Errorf("--recovery needs session ids, got %q and %q", old, successor)
	}
	leases, err := readNativeLeases(runtime)
	if err != nil {
		return fmt.Errorf("read native leases: %w", err)
	}
	lease := nativeLease{
		ID: old, Harness: harness, SessionRoot: filepath.Join(runtime.SessionsRoot, old),
		SessionProjects: filepath.Join(runtime.SessionsRoot, old, "projects"),
	}
	successorPID := -1
	for _, held := range leases {
		if held.ID == successor {
			successorPID = held.PID
		}
		// A resume that reused the code holds the lease now, so it is not the old one's.
		if held.ID == old && old != successor {
			lease = held
		}
	}
	var record *nativeRecovery
	for _, candidate := range readNativeRecoveries(runtime) {
		if candidate.ID == old && !(old == successor && candidate.PID == successorPID) {
			record = &candidate
		}
	}
	present := old != successor && len(nativeSessionCheckouts(lease.SessionProjects)) > 0
	if present {
		key := nativeRecoveryKey(lease)
		if record != nil {
			key = record.Key
		}
		fresh, err := snapshotNativeLease(runtime, lease, key)
		if err != nil {
			return err
		}
		record = &fresh
	}
	switch {
	case present:
		fmt.Fprintf(out, "Old shadow %s: still on disk, and your session is no longer in it.\n", lease.SessionRoot)
	case old == successor:
		fmt.Fprintf(out, "Your shadow %s was rebuilt under the same code, so earlier files there are gone.\n", lease.SessionRoot)
	default:
		fmt.Fprintf(out, "Old shadow %s: gone.\n", lease.SessionRoot)
	}
	newProjects := ""
	if successor != "" {
		newProjects = filepath.Join(runtime.SessionsRoot, successor, "projects")
		if old != successor {
			fmt.Fprintf(out, "New shadow %s, checkouts under %s.\n", filepath.Join(runtime.SessionsRoot, successor), newProjects)
		}
	}
	if record == nil {
		fmt.Fprintf(out, "No snapshot of the old shadow exists. Commits survive on their branches in the canonical checkouts, "+
			"starting with aos/%s/%s. Uncommitted edits cannot be recovered.\n", harness, old)
		return nil
	}
	if !present {
		fmt.Fprintf(out, "Last snapshot %s. Anything written after it and not committed is lost.\n", record.Taken.Format(time.RFC3339))
	}
	quiet := 0
	for _, tree := range record.Trees {
		if tree.Dirty == 0 && tree.Unpushed == 0 && tree.Failed == "" && tree.Bundle == "" {
			quiet++
			continue
		}
		fmt.Fprintln(out, "* "+describeNativeTree(runtime.ProjectsRoot, *record, tree, newProjects, present))
	}
	if quiet > 0 {
		fmt.Fprintf(out, "%d other checkout(s) held no uncommitted or unpushed work.\n", quiet)
	}
	if !present {
		fmt.Fprintln(out, "Also gone: the old scratchpad, files git ignores, and anything in the old shadow outside a checkout.")
	}
	return nil
}

func describeNativeTree(projects string, record nativeRecovery, tree nativeRecoveryTree, newProjects string, present bool) string {
	branch := "branch " + tree.Branch
	if tree.Branch == "" {
		branch = "detached"
	}
	text := fmt.Sprintf("%s: %s at %s, %d commit(s) on no remote, %d uncommitted file(s).",
		tree.Relative, branch, shortHead(tree.Head), tree.Unpushed, tree.Dirty)
	switch {
	case tree.Failed != "":
		failed := fmt.Sprintf("%s: could not be snapshotted: %s", tree.Relative, tree.Failed)
		switch {
		case tree.Clone && tree.Bundle != "":
			failed += " It is a clone inside the shadow, and only an earlier bundle holds any of it: " + tree.Bundle
		case tree.Clone:
			failed += " UNPROTECTED: it is a clone inside the shadow and nothing of it is saved."
		}
		return failed
	case present:
		return text + " It is all still at " + filepath.Join(record.SessionRoot, "projects", tree.Relative) + "."
	case tree.Clone && tree.Bundle == "":
		return text + " UNPROTECTED: it was a clone inside the old shadow with no saved copy, so its commits and edits are gone."
	case tree.Clone:
		return describeNativeClone(text, tree, newProjects) + skippedNote(tree)
	}
	target := filepath.Join(newProjects, tree.Relative)
	// The new shadow may not exist yet, and will link a resident checkout where it was.
	if newProjects == "" || !pathInside(filepath.Join(projects, tree.Relative), tree.Repository) {
		target = "<a new worktree of " + tree.Repository + ">"
	}
	steps := []string{"git -C " + tree.Repository + " worktree prune"}
	own := "aos/" + record.Harness + "/" + record.ID
	switch {
	case tree.Branch != "" && (tree.Branch != own || tree.Unpushed > 0):
		steps = append(steps, "git -C "+target+" switch "+tree.Branch)
	case tree.Branch == "" && tree.Unpushed > 0:
		steps = append(steps, "git -C "+target+" switch --detach "+tree.Head)
	}
	if tree.Dirty > 0 {
		steps = append(steps, "git -C "+target+" cherry-pick --no-commit "+tree.Ref)
	}
	return text + " Restore: " + strings.Join(steps, " && ") + skippedNote(tree)
}

func shortHead(head string) string { return head[:min(len(head), 9)] }
