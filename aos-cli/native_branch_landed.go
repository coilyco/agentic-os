package main

import (
	"slices"
	"strings"
	"sync"
)

// nativeBranchLanded answers the case `rev-list --not --remotes=origin` cannot:
// a branch pushed, squash-merged, and then pruned upstream. See docs/native-shadow.md.
func nativeBranchLanded(repository, branch string) bool {
	// Merging it changes nothing, so main holds every line and a reap loses
	// nothing, pushed or not. A squash never pushed stayed held forever. #8277
	if nativeMergeLeavesBase(repository, branch, false) {
		return true
	}
	// Main moving on defeats both content tests, the merged pull request does not.
	if nativeBranchHeadsMergedPull(repository, branch) {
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

// nativeBranchHeadsMergedPull: the tip is the head of a pull request squashed
// onto main. origin keeps it at refs/pull/N/head, so deleting loses no commit.
func nativeBranchHeadsMergedPull(repository, branch string) bool {
	base := nativeDefaultRemoteRef(repository)
	tip, err := nativeGit(repository, "rev-parse", "refs/heads/"+branch)
	if base == "" || err != nil {
		return false
	}
	numbers := nativePullHeads(repository)[tip]
	if len(numbers) == 0 {
		return false
	}
	squashed := nativeSquashedPulls(repository, base)
	return slices.ContainsFunc(numbers, func(number string) bool { return squashed[number] })
}

// nativeSquashedReadings holds one history reading per repository and base.
var nativeSquashedReadings sync.Map

// nativeSquashedPulls reads the pull request numbers base's subjects end with.
func nativeSquashedPulls(repository, base string) map[string]bool {
	reading, _ := nativeSquashedReadings.LoadOrStore(repository+"\x00"+base, sync.OnceValue(func() map[string]bool {
		numbers := map[string]bool{}
		subjects, err := nativeGit(repository, "log", base, "--format=%s")
		if err != nil {
			return numbers
		}
		for _, subject := range strings.Split(subjects, "\n") {
			if open := strings.LastIndex(subject, "(#"); open >= 0 && strings.HasSuffix(subject, ")") {
				numbers[subject[open+2:len(subject)-1]] = true
			}
		}
		return numbers
	}))
	return reading.(func() map[string]bool)()
}

// nativePullHeadReadings holds one listing per repository for this process.
var nativePullHeadReadings sync.Map

// nativePullHeads maps a commit to the pull requests it heads on origin. A failed
// listing reads as none, which holds the branch.
func nativePullHeads(repository string) map[string][]string {
	reading, _ := nativePullHeadReadings.LoadOrStore(repository, sync.OnceValue(func() map[string][]string {
		heads := map[string][]string{}
		listing, err := nativeGitBounded(repository, nativeFetchTimeout, "ls-remote", "origin", "refs/pull/*/head")
		if err != nil {
			return heads
		}
		for _, line := range strings.Split(listing, "\n") {
			commit, reference, found := strings.Cut(line, "\t")
			if parts := strings.Split(reference, "/"); found && len(parts) == 4 {
				heads[commit] = append(heads[commit], parts[2])
			}
		}
		return heads
	}))
	return reading.(func() map[string][]string)()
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
// branch. Several git calls, so only the dead-session warning asks.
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
