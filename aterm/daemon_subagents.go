package main

import (
	"os"
	"strconv"
	"strings"
)

// subagentCapVar is Claude Code's cap on subagents running at once in one session.
// Its default went from 20 to 64 in 2.1.349, far past what a shared cgroup carries.
const subagentCapVar = "CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS"

// subagentCapEnv overrides the memory-derived cap for this host. It is operator-local,
// from the daemon's environment or daemon.env (COI-6304).
const subagentCapEnv = "ATERM_SUBAGENT_CAP"

// One subagent per 8 GiB of memory, from 2 to 8. Memory is the smaller of the host
// and its cgroup, so a 3 GiB pod and a 64 GB host both size right.
const (
	subagentGiBEach = 8
	subagentFloor   = 2
	subagentCeiling = 8
)

// hostMemoryBytes is swapped by tests. Zero means the platform could not say.
var hostMemoryBytes = readHostMemoryBytes

// subagentCap is the cap a seat on this host starts with. An operator number wins.
func subagentCap(operator string, memory uint64) int {
	if n, err := strconv.Atoi(strings.TrimSpace(operator)); err == nil && n > 0 {
		return n
	}
	if memory == 0 {
		return subagentFloor
	}
	return min(max(int(memory>>30)/subagentGiBEach, subagentFloor), subagentCeiling)
}

// withSubagentCap gives a seat the host's cap unless its launcher already set one.
// Every seat on every host starts through the daemon, so this is the one owner.
func (d *daemon) withSubagentCap(environ []string) []string {
	if envValue(environ, subagentCapVar) != "" {
		return environ
	}
	cap := subagentCap(os.Getenv(subagentCapEnv), hostMemoryBytes())
	kept := make([]string, 0, len(environ)+1)
	for _, entry := range environ {
		if key, _, _ := strings.Cut(entry, "="); key != subagentCapVar {
			kept = append(kept, entry)
		}
	}
	return append(kept, subagentCapVar+"="+strconv.Itoa(cap))
}
