package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// nativeStateEnv moves where aos keeps its session leases, as it does for aos.
const nativeStateEnv = "AOS_NATIVE_STATE_DIR"

// shadowLease is the part of aos's agentic-os.native-lease.v1 read here, written by
// aos-cli/native_shadow.go.
type shadowLease struct {
	ID              string  `json:"id"`
	PID             int     `json:"pid"`
	SessionRoot     string  `json:"session_root"`
	SessionProjects string  `json:"session_projects"`
	DeadSince       *string `json:"dead_since"`
	Released        *string `json:"released"`
}

func nativeLeaseDir() string {
	root := strings.TrimSpace(os.Getenv(nativeStateEnv))
	if root == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return ""
		}
		root = filepath.Join(cache, "agentic-os", "native-shadow")
	}
	return filepath.Join(root, "leases")
}

// shadowRoots are a seat's shadow checkout and scratchpad. The shadow is made after the
// spawn, so its lease names it, counted only if its process runs under the seat.
func (d *daemon) shadowRoots(s *ptySession) []string {
	dir := nativeLeaseDir()
	if dir == "" || s.pid <= 0 {
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) == 0 {
		return nil
	}
	entries, err := d.processes()
	if err != nil {
		return nil
	}
	under := descendantsOf(entries, s.pid)
	var roots []string
	for _, file := range files {
		raw, err := os.ReadFile(file)
		var lease shadowLease
		if err != nil || json.Unmarshal(raw, &lease) != nil || lease.Released != nil || lease.DeadSince != nil || !under[lease.PID] {
			continue
		}
		// Not the whole session root, which also holds the shadow's home.
		if !filepath.IsAbs(lease.SessionRoot) || filepath.Base(lease.SessionRoot) != lease.ID {
			continue
		}
		roots = append(roots, lease.SessionProjects, filepath.Join(lease.SessionRoot, "tmp"))
	}
	return roots
}

// descendantsOf is root and every process under it.
func descendantsOf(entries []processEntry, root int) map[int]bool {
	children := map[int][]int{}
	for _, entry := range entries {
		children[entry.PPID] = append(children[entry.PPID], entry.PID)
	}
	under := map[int]bool{root: true}
	for queue := []int{root}; len(queue) > 0; queue = queue[1:] {
		for _, child := range children[queue[0]] {
			if !under[child] {
				under[child] = true
				queue = append(queue, child)
			}
		}
	}
	return under
}
