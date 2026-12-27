package main

import (
	"context"
	"fmt"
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
	var found []string
	pattern := filepath.Join(root, ".git")
	for depth := 0; depth <= unpushedDepth && len(found) < unpushedRepos; depth++ {
		matches, _ := filepath.Glob(pattern)
		for _, match := range matches {
			found = append(found, filepath.Dir(match))
		}
		pattern = filepath.Join(root, strings.Repeat("*/", depth+1), ".git")
	}
	if len(found) > unpushedRepos {
		found = found[:unpushedRepos]
	}
	return found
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
// remote has, or "". A checkout git cannot read counts as holding nothing.
func unpushedWork(dir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), unpushedBudget)
	defer cancel()
	for _, repo := range seatCheckouts(ctx, dir) {
		if work := checkoutWork(ctx, repo); work != "" {
			return fmt.Sprintf("%s (%s)", repo, work)
		}
	}
	return ""
}

// checkoutWork is changed files plus current-branch commits no remote has and that have
// not landed. A shadow shares its other branches with every seat.
func checkoutWork(ctx context.Context, repo string) string {
	commits := gitCount(ctx, repo, "rev-list", "--count", "HEAD", "--not", "--remotes")
	if commits > 0 && landed(ctx, repo) {
		commits = 0
	}
	changed := gitLines(ctx, repo, "status", "--porcelain")
	var parts []string
	if commits > 0 {
		parts = append(parts, fmt.Sprintf("%d commit(s) on no remote", commits))
	}
	if changed > 0 {
		parts = append(parts, fmt.Sprintf("%d changed file(s)", changed))
	}
	return strings.Join(parts, ", ")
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
	output, err := exec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func gitCount(ctx context.Context, repo string, args ...string) int {
	count, _ := strconv.Atoi(gitOutput(ctx, repo, args...))
	return count
}

func gitLines(ctx context.Context, repo string, args ...string) int {
	output := gitOutput(ctx, repo, args...)
	if output == "" {
		return 0
	}
	return len(strings.Split(output, "\n"))
}

// knownOrigin keeps a launcher's origin only when it is one of the two values.
func knownOrigin(origin string) string {
	if origin == originWindow || origin == originHeadless {
		return origin
	}
	return ""
}
