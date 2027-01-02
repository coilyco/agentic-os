package main

import (
	"slices"
	"testing"
)

const gib = uint64(1) << 30

func TestSubagentCapFollowsMemoryWithinTheBounds(t *testing.T) {
	for name, tc := range map[string]struct {
		operator string
		memory   uint64
		want     int
	}{
		"a 3 GiB pod":        {"", 3 * gib, 2},
		"a 16 GiB laptop":    {"", 16 * gib, 2},
		"a 36 GiB laptop":    {"", 36 * gib, 4},
		"a 64 GiB host":      {"", 62 * gib, 7},
		"a huge host":        {"", 512 * gib, 8},
		"memory unreadable":  {"", 0, 2},
		"operator number":    {"5", 3 * gib, 5},
		"operator beyond":    {" 20 ", 3 * gib, 20},
		"operator zero":      {"0", 64 * gib, 8},
		"operator not a num": {"many", 36 * gib, 4},
	} {
		if got := subagentCap(tc.operator, tc.memory); got != tc.want {
			t.Errorf("%s: subagentCap(%q, %d GiB) = %d, want %d", name, tc.operator, tc.memory/gib, got, tc.want)
		}
	}
}

func TestASeatStartsWithTheHostsSubagentCapUnlessItsLauncherSetOne(t *testing.T) {
	t.Setenv(subagentCapEnv, "")
	hostMemoryBytes = func() uint64 { return 36 * gib }
	t.Cleanup(func() { hostMemoryBytes = readHostMemoryBytes })

	for name, tc := range map[string]struct{ launcher, want []string }{
		"lacked":       {[]string{"A=1"}, []string{"A=1", subagentCapVar + "=4"}},
		"sent empty":   {[]string{subagentCapVar + "=", "A=1"}, []string{"A=1", subagentCapVar + "=4"}},
		"launcher won": {[]string{subagentCapVar + "=3"}, []string{subagentCapVar + "=3"}},
	} {
		if got := (&daemon{}).withSubagentCap(slices.Clone(tc.launcher)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: withSubagentCap(%v) = %v, want %v", name, tc.launcher, got, tc.want)
		}
	}

	t.Setenv(subagentCapEnv, "6")
	got := (&daemon{}).withSubagentCap([]string{"A=1"})
	if want := []string{"A=1", subagentCapVar + "=6"}; !slices.Equal(got, want) {
		t.Errorf("operator cap: got %v, want %v", got, want)
	}
}
