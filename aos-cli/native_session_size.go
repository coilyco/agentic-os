package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Each guard pass tells the treehouse daemon what the session root holds, and the daemon
// warns past its host's mark. docs/native-agent-workspaces.md (COI-4808).
const (
	// nativeSeatTokenEnv is set in a treehouse seat, the only kind there is one to tell.
	nativeSeatTokenEnv    = "ATERM_SESSION_TOKEN"
	nativeSizeNamed       = 3
	nativeSizeReportBound = 30 * time.Second
)

type nativeSizeDir struct {
	path     string
	bytes    int64
	children []*nativeSizeDir
}

// measureNativeSession sizes a session root as du does: allocated blocks, symlinks not
// followed, a hardlinked file once. What vanishes or cannot be read is left out.
func measureNativeSession(root string) *nativeSizeDir {
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	top := &nativeSizeDir{path: root}
	dirs := map[string]*nativeSizeDir{root: top}
	seen := map[nativeFileID]bool{}
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		held, id, linked := nativeDiskUsage(info)
		if linked {
			if seen[id] {
				return nil
			}
			seen[id] = true
		}
		dir := dirs[filepath.Dir(path)]
		if entry.IsDir() {
			if path != root {
				child := &nativeSizeDir{path: path}
				dirs[filepath.Dir(path)].children = append(dirs[filepath.Dir(path)].children, child)
				dirs[path] = child
			}
			dir = dirs[path]
		}
		if dir != nil {
			dir.bytes += held
		}
		return nil
	})
	top.total()
	return top
}

// total adds each directory's children into it, which until then holds only its own.
func (dir *nativeSizeDir) total() int64 {
	for _, child := range dir.children {
		dir.bytes += child.total()
	}
	return dir.bytes
}

// largestNativeDirs names where the size sits. It goes down while the children holding a
// twentieth of the session make up half of a directory, and stops where size is spread.
func largestNativeDirs(top *nativeSizeDir) []*nativeSizeDir {
	named := []*nativeSizeDir{}
	var descend func(*nativeSizeDir)
	descend = func(dir *nativeSizeDir) {
		heavy, sum := []*nativeSizeDir{}, int64(0)
		for _, child := range dir.children {
			if child.bytes*20 >= top.bytes {
				heavy, sum = append(heavy, child), sum+child.bytes
			}
		}
		if len(heavy) > 0 && (dir == top || sum*2 >= dir.bytes) {
			for _, child := range heavy {
				descend(child)
			}
		} else if dir != top {
			named = append(named, dir)
		}
	}
	descend(top)
	sort.Slice(named, func(a, b int) bool { return named[a].bytes > named[b].bytes })
	return named[:min(len(named), nativeSizeNamed)]
}

// nativeSizeLine is the named directories under the root, on one line.
func nativeSizeLine(top *nativeSizeDir) string {
	named := []string{}
	for _, dir := range largestNativeDirs(top) {
		relative, err := filepath.Rel(top.path, dir.path)
		if err != nil {
			relative = dir.path
		}
		named = append(named, fmt.Sprintf("%s %.1f GiB", relative, float64(dir.bytes)/(1<<30)))
	}
	return strings.Join(named, ", ")
}

// runNativeSizeReport runs `treehouse session-size`, the one beside this binary first.
var runNativeSizeReport = func(args []string) ([]byte, error) {
	treehouse := "treehouse"
	if self, err := os.Executable(); err == nil {
		if beside := filepath.Join(filepath.Dir(self), treehouse); isNativeExecutable(beside) {
			treehouse = beside
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), nativeSizeReportBound)
	defer cancel()
	return exec.CommandContext(ctx, treehouse, append([]string{"session-size"}, args...)...).Output()
}

func isNativeExecutable(path string) bool {
	_, err := exec.LookPath(path)
	return err == nil
}

// nativeSizeWatch is what one guard remembers between passes.
type nativeSizeWatch struct{ told, failing bool }

// report sends one reading. The daemon warns a seat that is over and not yet told, so
// told stays until the root falls under the mark. A failed send changes nothing.
func (watch *nativeSizeWatch) report(runtime nativeRuntime, id, root string) {
	if os.Getenv(nativeSeatTokenEnv) == "" {
		return
	}
	top := measureNativeSession(root)
	args := []string{
		fmt.Sprintf("--bytes=%d", top.bytes), "--root=" + root, "--largest=" + nativeSizeLine(top),
		fmt.Sprintf("--told=%t", watch.told),
	}
	out, err := runNativeSizeReport(args)
	if err != nil {
		if !watch.failing {
			logNativeSize(runtime, id, fmt.Sprintf("bytes=%d report_err=%v", top.bytes, err))
		}
		watch.failing = true
		return
	}
	over := strings.TrimSpace(string(out)) == "over"
	if over != watch.told {
		logNativeSize(runtime, id, fmt.Sprintf("bytes=%d over=%t", top.bytes, over))
	}
	watch.told, watch.failing = over, false
}

// logNativeSize records when a session crossed the mark, or could not say.
func logNativeSize(runtime nativeRuntime, id, line string) {
	file, err := openNativeLog(nativeStatePath(runtime, "session-size.log"))
	if err != nil {
		return
	}
	defer file.Close()
	fmt.Fprintf(file, "%s %s %s\n", time.Now().UTC().Format(time.RFC3339), id,
		strings.ReplaceAll(line, "\n", " "))
}
