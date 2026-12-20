package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The dry run and the cleaner both ask these, so a promised release and a real
// one cannot differ. docs/native-shadow.md

// nativeCommitHold says which commits releasing a worktree would strand, "" when
// none. It reads every branch the session had checked out, not only its lease's.
func nativeCommitHold(artifact nativeArtifact) string {
	branches := []string{artifact.Branch}
	if _, err := os.Stat(artifact.Worktree); err == nil {
		head := reconcileNativeArtifactBranch(artifact)
		if head == "" {
			count, err := nativeUnpushedCount(artifact.Worktree, "HEAD")
			if err != nil {
				return "detached HEAD cannot be read"
			}
			if count > 0 {
				return fmt.Sprintf("detached HEAD holds %d commit(s) on no remote", count)
			}
		}
		branches = append(branches, head)
		branches = append(branches, nativeVisitedBranches(artifact.Worktree)...)
	}
	return nativeBranchesHold(artifact.Repository, branches)
}

func nativeBranchesHold(repository string, branches []string) string {
	slices.Sort(branches)
	held := []string{}
	for _, branch := range slices.Compact(branches) {
		reference := "refs/heads/" + branch
		if _, err := nativeGit(repository, "show-ref", "--verify", "--quiet", reference); err != nil {
			continue
		}
		count, err := nativeUnpushedCount(repository, reference)
		if err != nil {
			held = append(held, "branch "+branch+" cannot be read")
			continue
		}
		if count == 0 || nativeBranchLanded(repository, branch) {
			continue
		}
		reason := fmt.Sprintf("branch %s: %d commit(s) exist on no remote", branch, count)
		// Landed-only is the release rule, so a branch whose hunks main
		// rewrote waits for a person, who is told that much. #8277
		if nativeBranchSubsumed(repository, branch) {
			reason += "; main has them except hunks it rewrote, so a person decides whether to delete the branch"
		}
		held = append(held, reason)
	}
	return strings.Join(held, "; ")
}

func nativeUnpushedCount(directory, reference string) (int, error) {
	output, err := nativeGit(directory, "rev-list", "--count", reference, "--not", "--remotes=origin")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(output))
}

// nativeVisitedBranches reads the worktree's own HEAD reflog, so a branch the
// session committed to and switched away from still counts.
func nativeVisitedBranches(worktree string) []string {
	output, err := nativeGit(worktree, "reflog", "show", "--format=%gs", "HEAD")
	if err != nil {
		return nil
	}
	branches := []string{}
	for _, line := range strings.Split(output, "\n") {
		moved, found := strings.CutPrefix(line, "checkout: moving from ")
		if !found {
			continue
		}
		from, to, _ := strings.Cut(moved, " to ")
		for _, branch := range []string{from, to} {
			if branch != "main" {
				branches = append(branches, branch)
			}
		}
	}
	return branches
}

// nativeSessionRootHold finds work removing the session root would destroy: a
// clone or worktree made under it that no lease lists.
func nativeSessionRootHold(root string, listed []nativeArtifact) string {
	skip := map[string]bool{}
	for _, artifact := range listed {
		skip[filepath.Clean(artifact.Worktree)] = true
	}
	hold := ""
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() && (skip[path] || name == "node_modules" || name == "target" || name == ".venv") {
			return fs.SkipDir
		}
		if name != ".git" {
			return nil
		}
		checkout := filepath.Dir(path)
		if reason := nativeCheckoutHold(checkout, entry.IsDir()); reason != "" {
			hold = checkout + ": " + reason
			return fs.SkipAll
		}
		if entry.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return "the session root cannot be read: " + err.Error()
	}
	return hold
}

// A checkout counts once it has a network remote and has exchanged refs with it.
// Test fixtures left in a session's tmp have one of the two at most.
func nativeCheckoutHold(checkout string, clone bool) string {
	if !nativeSharesWithNetwork(filepath.Join(checkout, ".git"), clone) {
		return ""
	}
	clean, err := nativeWorktreeClean(checkout, false)
	if err != nil {
		return "the checkout cannot be read"
	}
	if !clean {
		return "uncommitted changes"
	}
	if reason := nativeCommitHold(nativeArtifact{Repository: checkout, Worktree: checkout}); reason != "" {
		return reason
	}
	if !clone {
		return ""
	}
	// A clone's branches go with it, checked out or not.
	listing, err := nativeGit(checkout, "for-each-ref", "--format=%(refname:short)", "refs/heads/")
	if err != nil {
		return "the branches cannot be read"
	}
	return nativeBranchesHold(checkout, strings.Fields(listing))
}

// nativeSharesWithNetwork answers from files, so the hundreds of fixtures a
// session's tests leave behind cost no git process.
func nativeSharesWithNetwork(dotGit string, clone bool) bool {
	common := dotGit
	if !clone {
		pointer, err := os.ReadFile(dotGit)
		if err != nil {
			return true
		}
		common = nativeGitPath(filepath.Dir(dotGit), strings.TrimPrefix(string(pointer), "gitdir:"))
		if shared, err := os.ReadFile(filepath.Join(common, "commondir")); err == nil {
			common = nativeGitPath(common, string(shared))
		}
	}
	config, err := os.ReadFile(filepath.Join(common, "config"))
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		return true
	}
	return nativeConfigNamesNetworkURL(string(config)) && nativeHasTrackingRefs(common)
}

func nativeHasTrackingRefs(common string) bool {
	if _, err := os.Stat(filepath.Join(common, "reftable")); err == nil {
		return true
	}
	if entries, err := os.ReadDir(filepath.Join(common, "refs", "remotes")); err == nil && len(entries) > 0 {
		return true
	}
	packed, err := os.ReadFile(filepath.Join(common, "packed-refs"))
	return err == nil && bytes.Contains(packed, []byte(" refs/remotes/"))
}

func nativeGitPath(base, path string) string {
	path = strings.TrimSpace(path)
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(base, path)
}

// nativeConfigNamesNetworkURL looks for a `url =` with a non-file scheme, or in
// the scp form user@host:path.
func nativeConfigNamesNetworkURL(config string) bool {
	for _, line := range strings.Split(config, "\n") {
		key, url, found := strings.Cut(line, "=")
		if !found || strings.TrimSpace(key) != "url" {
			continue
		}
		url = strings.Trim(strings.TrimSpace(url), `"`)
		if strings.Contains(url, "://") {
			if !strings.HasPrefix(url, "file://") {
				return true
			}
			continue
		}
		if host, _, found := strings.Cut(url, ":"); found && strings.Contains(host, "@") {
			return true
		}
	}
	return false
}
