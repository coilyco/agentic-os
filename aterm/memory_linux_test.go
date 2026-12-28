package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMeminfoTotalReadsKilobytesAsBytes(t *testing.T) {
	got := meminfoTotal("MemTotal:       60402452 kB\nMemFree:  100 kB\n")
	if want := uint64(60402452) << 10; got != want {
		t.Errorf("meminfoTotal = %d, want %d", got, want)
	}
	if got := meminfoTotal("MemFree: 1 kB\n"); got != 0 {
		t.Errorf("no MemTotal line gave %d, want 0", got)
	}
}

// A pod's container limit sits at the cgroup root, and a user unit's sits beside it.
func TestCgroupLimitsWalkUpAndSkipMax(t *testing.T) {
	root := t.TempDir()
	unit := filepath.Join(root, "user.slice", "treehouse.service")
	if err := os.MkdirAll(unit, 0o755); err != nil {
		t.Fatal(err)
	}
	for dir, text := range map[string]string{unit: "max\n", filepath.Dir(unit): "4294967296\n", root: "max\n"} {
		if err := os.WriteFile(filepath.Join(dir, "memory.max"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := cgroupLimits(root, "0::/user.slice/treehouse.service\n")
	if len(got) != 1 || got[0] != 4<<30 {
		t.Errorf("cgroupLimits = %v, want [4 GiB]", got)
	}
	if got := cgroupLimits(root, "12:cpu:/x\n"); len(got) != 0 {
		t.Errorf("a v1 line gave %v, want none", got)
	}
}
