package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// readHostMemoryBytes is the smaller of MemTotal and every cgroup memory.max above this
// process, so a container or a unit with a limit is sized by that limit.
func readHostMemoryBytes() uint64 {
	total := meminfoTotal(readText("/proc/meminfo"))
	for _, limit := range cgroupLimits("/sys/fs/cgroup", readText("/proc/self/cgroup")) {
		if limit > 0 && (total == 0 || limit < total) {
			total = limit
		}
	}
	return total
}

func readText(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

// meminfoTotal reads the MemTotal line, which /proc reports in kB.
func meminfoTotal(meminfo string) uint64 {
	for _, line := range strings.Split(meminfo, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "MemTotal:" {
			kb, _ := strconv.ParseUint(fields[1], 10, 64)
			return kb << 10
		}
	}
	return 0
}

// cgroupLimits lists each numeric memory.max from this cgroup up to the root. A value of
// "max" means no limit at that level and is skipped.
func cgroupLimits(root, selfCgroup string) []uint64 {
	var limits []uint64
	for _, line := range strings.Split(selfCgroup, "\n") {
		path, ok := strings.CutPrefix(line, "0::")
		if !ok {
			continue
		}
		for dir := filepath.Join(root, path); strings.HasPrefix(dir, root); dir = filepath.Dir(dir) {
			text := strings.TrimSpace(readText(filepath.Join(dir, "memory.max")))
			if n, err := strconv.ParseUint(text, 10, 64); err == nil {
				limits = append(limits, n)
			}
			if dir == root {
				break
			}
		}
	}
	return limits
}
