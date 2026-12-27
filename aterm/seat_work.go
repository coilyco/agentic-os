package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Work a seat holds that its state does not show. See references/seat-state.md.

// footerSegment is a numbered footer entry, `1 shell` or `1 monitor`. `← 1 agent` is not
// one: it starts with an arrow and read 1 on a seat running nothing.
var footerSegment = regexp.MustCompile(`^(\d+) [a-z][a-z ]*$`)

// backgroundCount is the tasks claude's `⏵⏵` footer counts, and false when the footer is
// not that or is cut with `…`, which a client reads as unknown.
func backgroundCount(seat string, lines []string) (int, bool) {
	if reader, ok := capability[backgroundReader](seat); ok {
		return reader.backgroundCount(lines)
	}
	return 0, false
}

// claudeBackgroundCount is backgroundCount for claude's footer.
func claudeBackgroundCount(lines []string) (int, bool) {
	footer := ""
	for index := len(lines) - 1; index >= 0; index-- {
		if strings.TrimSpace(lines[index]) != "" {
			footer = strings.TrimSpace(lines[index])
			break
		}
	}
	if !strings.HasPrefix(footer, "⏵⏵") || strings.HasSuffix(footer, "…") {
		return 0, false
	}
	total := 0
	for _, part := range strings.Split(footer, " · ")[1:] {
		if match := footerSegment.FindStringSubmatch(strings.TrimSpace(part)); match != nil {
			count, _ := strconv.Atoi(match[1])
			total += count
		}
	}
	return total, true
}

const (
	// unpushedDepth is how far below a shadow's projects directory its checkouts are
	// looked for, `<owner>/<repo>`.
	unpushedDepth = 2
	// unpushedRepos and unpushedBudget cap the work of one close.
	unpushedRepos  = 40
	unpushedBudget = 8 * time.Second
)

// checkouts are the git checkouts at or up to unpushedDepth below root.
func checkouts(root string) []string {
	found, _ := cappedCheckouts(root)
	return found
}

// cappedCheckouts is checkouts cut at unpushedRepos, and how many that left out.
func cappedCheckouts(root string) ([]string, int) {
	var found []string
	pattern := filepath.Join(root, ".git")
	for depth := 0; depth <= unpushedDepth; depth++ {
		matches, _ := filepath.Glob(pattern)
		for _, match := range matches {
			found = append(found, filepath.Dir(match))
		}
		pattern = filepath.Join(root, strings.Repeat("*/", depth+1), ".git")
	}
	if len(found) <= unpushedRepos {
		return found, 0
	}
	return found[:unpushedRepos], len(found) - unpushedRepos
}

// scratchCheckouts are the checkouts a seat made under its shadow's scratchpad, the
// worktrees and clones it works in beside the shadow's own, and how many the cap cut.
func scratchCheckouts(projects string) ([]string, int) {
	var found []string
	for _, pad := range globDirs(filepath.Join(filepath.Dir(projects), "tmp", "*", "s", "*", "scratchpad")) {
		for _, depth := range []string{"*", "*/*"} {
			matches, _ := filepath.Glob(filepath.Join(pad, depth, ".git"))
			for _, match := range matches {
				found = append(found, filepath.Dir(match))
			}
		}
	}
	if len(found) <= unpushedRepos {
		return found, 0
	}
	return found[:unpushedRepos], len(found) - unpushedRepos
}

func globDirs(pattern string) []string {
	matches, _ := filepath.Glob(pattern)
	return matches
}

// shadowProjects is the projects directory of the aos session shadow dir sits in, or ""
// when dir is in none. Its checkouts belong to that one seat.
func shadowProjects(dir string) string {
	slashed := filepath.ToSlash(dir)
	index := strings.LastIndex(slashed, nativeShadowMarker)
	if index < 0 {
		return ""
	}
	// Only <id>/projects counts: the shadow's home and tmp hold no checkout of the seat's.
	rest := strings.SplitN(slashed[index+len(nativeShadowMarker):], "/", 3)
	if len(rest) < 2 || rest[0] == "" || rest[1] != "projects" {
		return ""
	}
	return filepath.FromSlash(slashed[:index+len(nativeShadowMarker)] + rest[0] + "/projects")
}

// seatCheckouts are the checkouts a seat working in dir owns: every one in its shadow,
// else only the one dir is inside, never a sibling it merely sits beside.
func seatCheckouts(ctx context.Context, dir string) []string {
	if dir == "" || filepath.Clean(dir) == string(filepath.Separator) {
		return nil
	}
	if projects := shadowProjects(dir); projects != "" {
		return checkouts(projects)
	}
	if top := gitOutput(ctx, dir, "rev-parse", "--show-toplevel"); top != "" {
		return []string{top}
	}
	return nil
}

// unpushedWork names the first checkout the seat working in dir owns that holds work no
// remote has, or "". One git cannot read, or a check out of time, is named (COI-5904).
func unpushedWork(dir string) string {
	return seatUnpushedWork(0, dir)
}

// seatUnpushedWork is unpushedWork for the seat process pid working in cwd, plus the
// shadow its launcher variable names, since cwd and a path marker can both miss it.
func seatUnpushedWork(pid int, cwd string) string {
	ctx, cancel := context.WithTimeout(context.Background(), unpushedBudget)
	defer cancel()
	repos, beyond := seatCheckouts(ctx, cwd), 0
	if projects := seatShadow(pid, cwd); projects != "" {
		var shadow []string
		shadow, beyond = cappedCheckouts(projects)
		scratch, more := scratchCheckouts(projects)
		repos, beyond = append(append(shadow, repos...), scratch...), beyond+more
	}
	return firstWork(ctx, dedupe(repos), beyond)
}

// seatShadow is the projects directory of the shadow pid was launched into, where the
// seat's cwd is in it or its launcher variable names a shadow that is still there.
func seatShadow(pid int, cwd string) string {
	if projects := shadowOf(pid, cwd); projects != "" {
		return projects
	}
	projects := resolved(processEnv(pid, nativeSessionProjectsEnv))
	if !filepath.IsAbs(projects) || filepath.Base(projects) != "projects" {
		return ""
	}
	if info, err := os.Stat(projects); err != nil || !info.IsDir() {
		return ""
	}
	return projects
}

func dedupe(repos []string) []string {
	seen := map[string]bool{}
	var kept []string
	for _, repo := range repos {
		if !seen[repo] {
			seen[repo] = true
			kept = append(kept, repo)
		}
	}
	return kept
}

func firstWork(ctx context.Context, repos []string, beyond int) string {
	for _, repo := range repos {
		work, err := checkoutWork(ctx, repo)
		if err != nil {
			return fmt.Sprintf("%s (not verified: %v)", repo, err)
		}
		if work != "" {
			return fmt.Sprintf("%s (%s)", repo, work)
		}
	}
	if ctx.Err() != nil {
		return fmt.Sprintf("its checkouts (not verified: %v)", ctx.Err())
	}
	if beyond > 0 {
		return fmt.Sprintf("its shadow (not verified: %d checkouts beyond the cap)", beyond)
	}
	return ""
}

// checkoutWork is changed files plus current-branch commits no remote has and that have
// not landed. A shadow shares its other branches with every seat.
func checkoutWork(ctx context.Context, repo string) (string, error) {
	commits := 0
	// A checkout with no commit yet has none to push, and its status still counts.
	if _, err := gitRun(ctx, repo, "rev-parse", "--verify", "--quiet", "HEAD"); err == nil {
		counted, err := gitRun(ctx, repo, "rev-list", "--count", "HEAD", "--not", "--remotes")
		if err != nil {
			return "", err
		}
		if commits, err = strconv.Atoi(counted); err != nil {
			return "", err
		}
	}
	if commits > 0 && landed(ctx, repo) {
		commits = 0
	}
	status, err := gitRun(ctx, repo, "status", "--porcelain")
	if err != nil {
		return "", err
	}
	changed := 0
	if status != "" {
		changed = len(strings.Split(status, "\n"))
	}
	var parts []string
	if commits > 0 {
		parts = append(parts, fmt.Sprintf("%d commit(s) on no remote, on %s", commits, onBranch(ctx, repo)))
	}
	if changed > 0 {
		parts = append(parts, fmt.Sprintf("%d changed file(s)", changed))
	}
	return strings.Join(parts, ", "), nil
}

// onBranch names the branch HEAD is on, so a refusal tells the closer where the work is.
func onBranch(ctx context.Context, repo string) string {
	if name := gitOutput(ctx, repo, "symbolic-ref", "--short", "--quiet", "HEAD"); name != "" {
		return "branch " + name
	}
	return "a detached HEAD"
}

// defaultRefs are where a merged branch's content lands, the first one present used.
var defaultRefs = []string{"refs/remotes/origin/HEAD", "refs/remotes/origin/main", "refs/remotes/github/main", "refs/remotes/origin/master"}

// landedTries bounds the merges, so a branch that never landed cannot stall a close.
const landedTries = 3

// landed says main holds all HEAD changed, now or in an earlier commit (COI-4824), as
// aos-cli's native_branch_landed.go asks. No net change, or no default branch, is not.
func landed(ctx context.Context, repo string) bool {
	for _, ref := range defaultRefs {
		if gitOutput(ctx, repo, "rev-parse", "--verify", "--quiet", ref) == "" {
			continue
		}
		base := gitOutput(ctx, repo, "merge-base", "HEAD", ref)
		files := gitOutput(ctx, repo, "diff", "--name-only", "--no-renames", base, "HEAD")
		if base == "" || files == "" {
			return false
		}
		if addsNothing(ctx, repo, ref) {
			return true
		}
		for index, commit := range touching(ctx, repo, base+".."+ref, strings.Split(files, "\n")) {
			if index == landedTries {
				break
			}
			if addsNothing(ctx, repo, commit) {
				return true
			}
		}
		return false
	}
	return false
}

// addsNothing says a merge of HEAD into commit keeps its tree. A conflict does not.
func addsNothing(ctx context.Context, repo, commit string) bool {
	tree := gitOutput(ctx, repo, "rev-parse", commit+"^{tree}")
	merged, _, _ := strings.Cut(gitOutput(ctx, repo, "merge-tree", "--write-tree", commit, "HEAD"), "\n")
	return tree != "" && merged == tree
}

// touching lists span's commits that changed any of files, most first, then
// oldest, which puts a squash of the branch at the front.
func touching(ctx context.Context, repo, span string, files []string) []string {
	wanted := map[string]bool{}
	for _, file := range files {
		wanted[file] = true
	}
	history := gitOutput(ctx, repo, "log", "--first-parent", "--reverse", "--no-renames", "--name-only", "--format=%x00%H", span)
	var commits []string
	count := map[string]int{}
	for _, entry := range strings.Split(history, "\x00") {
		lines := strings.Split(strings.TrimSpace(entry), "\n")
		for _, path := range lines[1:] {
			if wanted[path] {
				count[lines[0]]++
			}
		}
		if count[lines[0]] > 0 {
			commits = append(commits, lines[0])
		}
	}
	slices.SortStableFunc(commits, func(a, b string) int { return count[b] - count[a] })
	return commits
}

func gitOutput(ctx context.Context, repo string, args ...string) string {
	output, _ := gitRun(ctx, repo, args...)
	return output
}

// gitRun is gitOutput that says when git failed or ran out of time, for a check that
// must not read a failure as an empty answer.
func gitRun(ctx context.Context, repo string, args ...string) (string, error) {
	output, err := exec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// knownOrigin keeps a launcher's origin only when it is one of the two values.
func knownOrigin(origin string) string {
	if origin == originWindow || origin == originHeadless {
		return origin
	}
	return ""
}
