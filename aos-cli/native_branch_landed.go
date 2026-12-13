package main

import (
	"slices"
	"strings"
)

// nativeBranchLanded answers the case `rev-list --not --remotes=origin` cannot:
// a branch pushed, squash-merged, and then pruned upstream. See docs/native-shadow.md.
func nativeBranchLanded(repository, branch string) bool {
	// Merging it changes nothing, so main holds every line and a reap loses
	// nothing, pushed or not. A squash never pushed stayed held forever. #8277
	if nativeMergeLeavesBase(repository, branch, false) {
		return true
	}
	if !nativeBranchWasPushedAndPruned(repository, branch) {
		return false
	}
	base := nativeDefaultRemoteRef(repository)
	if base == "" {
		return false
	}
	reference := "refs/heads/" + branch
	mergeBase, err := nativeGit(repository, "merge-base", base, reference)
	if err != nil || mergeBase == "" {
		return false
	}
	listing, err := nativeGit(repository, "diff", "--name-only", mergeBase, reference)
	if err != nil {
		return false
	}
	paths := []string{}
	for _, path := range strings.Split(listing, "\n") {
		if path = strings.TrimSpace(path); path != "" {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return true
	}
	// Squashing rewrites every commit, so patch identity cannot answer this.
	// Content can: the branch is spent when it changes nothing main lacks.
	arguments := append([]string{"diff", "--quiet", base, reference, "--"}, paths...)
	_, err = nativeGit(repository, arguments...)
	return err == nil
}

// A branch that was never pushed may hold the only copy of its commits, so it
// stays out of this path however finished it looks.
func nativeBranchWasPushedAndPruned(repository, branch string) bool {
	merge, err := nativeGit(repository, "config", "--get", "branch."+branch+".merge")
	if err != nil || merge == "" {
		return false
	}
	remote, err := nativeGit(repository, "config", "--get", "branch."+branch+".remote")
	if err != nil || remote == "" {
		return false
	}
	tracked := "refs/remotes/" + remote + "/" + strings.TrimPrefix(merge, "refs/heads/")
	_, err = nativeGit(repository, "show-ref", "--verify", "--quiet", tracked)
	return err != nil
}

// nativeDefaultRemoteRef prefers the remote's own head over local main, which a
// stale checkout can leave behind the branch being judged.
func nativeDefaultRemoteRef(repository string) string {
	if head, err := nativeGit(
		repository, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD",
	); err == nil && head != "" {
		return head
	}
	if _, err := nativeGit(
		repository, "show-ref", "--verify", "--quiet", "refs/remotes/origin/main",
	); err == nil {
		return "origin/main"
	}
	return ""
}

// Wider than nativeBranchLanded, which deletes a ref rather than silencing a
// warning. Needs git 2.43 for `-X`. docs/native-shadow.md
func nativeBranchSubsumed(repository, branch string) bool {
	return nativeMergeLeavesBase(repository, branch, true)
}

// Bounds the merges, so a branch that never landed cannot stall a startup.
const nativeHistoryMerges = 3

type nativeHistoryCommit struct {
	hash, tree string
	paths      int
}

// nativeBranchHeldByHistory reports whether an earlier main commit held the whole
// branch. Several git calls, so only the dead-session warning asks. COI-4620
func nativeBranchHeldByHistory(repository, branch string) bool {
	base, reference := nativeDefaultRemoteRef(repository), "refs/heads/"+branch
	if base == "" {
		return false
	}
	mergeBase, err := nativeGit(repository, "merge-base", base, reference)
	if err != nil || mergeBase == "" {
		return false
	}
	listing, err := nativeGit(repository, "diff", "--name-only", "--no-renames", mergeBase, reference)
	if err != nil || listing == "" {
		return false
	}
	missing := map[string]bool{}
	for _, path := range strings.Split(listing, "\n") {
		missing[path] = true
	}
	arguments := []string{
		"log", "--first-parent", "--reverse", "--no-renames", "--name-only", "--format=%x00%H %T",
		mergeBase + ".." + base, "--",
	}
	history, err := nativeGit(repository, append(arguments, strings.Split(listing, "\n")...)...)
	if err != nil {
		return false
	}
	// Main cannot hold the branch before its commits have touched every path it changed.
	candidates := []nativeHistoryCommit{}
	for _, entry := range strings.Split(history, "\x00") {
		lines := strings.Split(strings.TrimSpace(entry), "\n")
		hash, tree, found := strings.Cut(lines[0], " ")
		touched := 0
		for _, path := range lines[1:] {
			if path != "" {
				delete(missing, path)
				touched++
			}
		}
		if found && len(missing) == 0 {
			candidates = append(candidates, nativeHistoryCommit{hash: hash, tree: tree, paths: touched})
		}
	}
	slices.SortStableFunc(candidates, func(a, b nativeHistoryCommit) int { return b.paths - a.paths })
	for index, candidate := range candidates {
		if index == nativeHistoryMerges {
			break
		}
		if nativeMergeLeaves(repository, candidate.hash, candidate.tree, branch, false) {
			return true
		}
	}
	return false
}

// nativeMergeLeavesBase asks nativeMergeLeaves of the remote default.
func nativeMergeLeavesBase(repository, branch string, ours bool) bool {
	base := nativeDefaultRemoteRef(repository)
	if base == "" {
		return false
	}
	tree, err := nativeGit(repository, "rev-parse", base+"^{tree}")
	return err == nil && tree != "" && nativeMergeLeaves(repository, base, tree, branch, ours)
}

// nativeMergeLeaves reports whether merging branch into commit yields tree, its own,
// taking the commit's side of each conflict when ours.
func nativeMergeLeaves(repository, commit, tree, branch string, ours bool) bool {
	arguments := []string{"merge-tree", "--write-tree"}
	if ours {
		arguments = append(arguments, "-X", "ours")
	}
	merged, err := nativeGit(repository, append(arguments, commit, "refs/heads/"+branch)...)
	if err != nil {
		return false
	}
	merged, _, _ = strings.Cut(merged, "\n")
	return merged == tree
}
