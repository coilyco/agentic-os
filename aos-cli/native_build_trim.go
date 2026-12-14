package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// A live session's Cargo targets are trimmed while it runs, because the shadow sweep
// only takes them once it ends. docs/native-agent-workspaces.md (COI-4682).
const (
	nativeBuildIdleEnv   = "AOS_BUILD_TRIM_IDLE"
	nativeBuildBudgetEnv = "AOS_BUILD_TRIM_BUDGET_GB"
	// nativeBuildBusy spares a directory written this recently, whatever the budget says.
	nativeBuildBusy = 10 * time.Minute
)

var nativeBuildGuardEvery = 5 * time.Minute

// nativeBuildLimits are one session's two rules. Zero turns that rule off.
type nativeBuildLimits struct {
	idle   time.Duration
	budget int64
}

func nativeBuildLimitsFrom(env func(string) string) nativeBuildLimits {
	limits := nativeBuildLimits{idle: time.Hour, budget: 5 << 30}
	idle, err := time.ParseDuration(strings.TrimSpace(env(nativeBuildIdleEnv)))
	if err == nil && idle >= 0 {
		limits.idle = idle
	}
	gib, err := strconv.ParseInt(strings.TrimSpace(env(nativeBuildBudgetEnv)), 10, 32)
	if err == nil && gib >= 0 {
		limits.budget = gib << 30
	}
	return limits
}

type nativeBuildDir struct {
	path    string
	bytes   int64
	written time.Time
}

// findNativeBuildDirs lists Cargo's own targets under a session's temp and worktrees.
// Cargo tags only a directory it created, so one aimed at an existing folder is left be.
func findNativeBuildDirs(sessionRoot string) []nativeBuildDir {
	found := []nativeBuildDir{}
	for _, name := range []string{nativeSessionTempName, "projects"} {
		top := filepath.Join(sessionRoot, name)
		_ = filepath.WalkDir(top, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.IsDir() || path == top {
				return nil
			}
			switch entry.Name() {
			case ".git", "node_modules", ".venv":
				return fs.SkipDir
			}
			tag, err := os.ReadFile(filepath.Join(path, "CACHEDIR.TAG"))
			if err != nil || !bytes.Contains(tag, []byte("created by cargo")) {
				return nil
			}
			found = append(found, measureNativeBuildDir(path))
			return fs.SkipDir
		})
	}
	return found
}

func measureNativeBuildDir(path string) nativeBuildDir {
	dir := nativeBuildDir{path: path}
	_ = filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		if !entry.IsDir() {
			dir.bytes += info.Size()
		}
		if info.ModTime().After(dir.written) {
			dir.written = info.ModTime()
		}
		return nil
	})
	return dir
}

// trimNativeBuildDirs removes idle targets, then the least recently written ones until
// the rest fit the budget. One written within nativeBuildBusy always stays.
func trimNativeBuildDirs(
	sessionRoot string, limits nativeBuildLimits, now time.Time,
) ([]nativeBuildDir, error) {
	dirs := findNativeBuildDirs(sessionRoot)
	sort.Slice(dirs, func(a, b int) bool { return dirs[a].written.Before(dirs[b].written) })
	total := int64(0)
	for _, dir := range dirs {
		total += dir.bytes
	}
	removed := []nativeBuildDir{}
	failures := []error{}
	for _, dir := range dirs {
		age := now.Sub(dir.written)
		idle := limits.idle > 0 && age >= limits.idle
		over := limits.budget > 0 && total > limits.budget && age >= nativeBuildBusy
		if !idle && !over {
			continue
		}
		// Renamed first, so a build starting now makes a fresh directory instead of
		// writing into one being deleted.
		doomed := fmt.Sprintf("%s.aos-trim-%d", dir.path, now.UnixNano())
		if err := os.Rename(dir.path, doomed); err != nil {
			failures = append(failures, err)
			continue
		}
		if err := os.RemoveAll(doomed); err != nil {
			failures = append(failures, err)
			continue
		}
		total -= dir.bytes
		removed = append(removed, dir)
	}
	return removed, errors.Join(failures...)
}

// startNativeBuildGuard detaches the helper that trims this session until it ends.
func startNativeBuildGuard(runtime nativeRuntime, id string) {
	if id != "" {
		startDetachedNative(runtime.StateRoot, "_native-shadow", "--build-guard", id)
	}
}

// runNativeBuildGuard is that helper, which also reports the session's size. It ends
// with the process that holds the lease.
func runNativeBuildGuard(runtime nativeRuntime, id string) error {
	path := nativeStatePath(runtime, "leases", id+".json")
	limits := nativeBuildLimitsFrom(os.Getenv)
	owner := 0
	size := nativeSizeWatch{}
	for {
		var lease nativeLease
		if err := readNativeJSON(path, &lease); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("read the lease for session %s: %w", id, err)
		}
		if owner == 0 {
			owner = lease.PID
		}
		if lease.PID != owner || !nativeLeaseIsLive(lease) {
			return nil
		}
		removed, err := trimNativeBuildDirs(lease.SessionRoot, limits, time.Now())
		logNativeBuildTrim(runtime, id, removed, err)
		// After the trim, so the reading is what stays.
		size.report(runtime, id, lease.SessionRoot)
		time.Sleep(nativeBuildGuardEvery)
	}
}

// logNativeBuildTrim records what was removed, so a vanished target has an answer.
func logNativeBuildTrim(runtime nativeRuntime, id string, removed []nativeBuildDir, failure error) {
	if len(removed) == 0 && failure == nil {
		return
	}
	file, err := openNativeLog(nativeStatePath(runtime, "build-trim.log"))
	if err != nil {
		return
	}
	defer file.Close()
	stamp := time.Now().UTC().Format(time.RFC3339)
	for _, dir := range removed {
		fmt.Fprintf(file, "%s %s removed=%s bytes=%d last_write=%s\n",
			stamp, id, dir.path, dir.bytes, dir.written.UTC().Format(time.RFC3339))
	}
	if failure != nil {
		fmt.Fprintf(file, "%s %s err=%s\n",
			stamp, id, strings.ReplaceAll(failure.Error(), "\n", " "))
	}
}
