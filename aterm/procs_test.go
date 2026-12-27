package main

import (
	"slices"
	"strings"
	"testing"
)

func procTable(entries ...procEntry) map[int]procEntry {
	table := map[int]procEntry{}
	for _, p := range entries {
		table[p.pid] = p
	}
	return table
}

func pidsOf(procs []procEntry) []int {
	pids := []int{}
	for _, p := range procs {
		pids = append(pids, p.pid)
	}
	return pids
}

// Two seats share a canonical checkout. Only the caller's own processes come back.
func TestSeatProcsKeepsToTheCallersSeat(t *testing.T) {
	const shadow, canonical = "/shadow/mine", "/projects/repo"
	table := procTable(
		procEntry{pid: 10, ppid: 1, argv: []string{"treehouse", "daemon"}},
		procEntry{pid: 20, ppid: 10, argv: []string{"treehouse", holdCommand, "--socket", "a"}},
		procEntry{pid: 21, ppid: 20, cwd: shadow, argv: []string{"claude"}},
		procEntry{pid: 22, ppid: 21, cwd: canonical, argv: []string{"bash"}},
		procEntry{pid: 23, ppid: 22, cwd: canonical, argv: []string{"treehouse", "procs"}},
		procEntry{pid: 24, ppid: 21, cwd: canonical, argv: []string{"go", "test"}},
		procEntry{pid: 30, ppid: 1, cwd: shadow + "/projects", argv: []string{"orphan"}},
		procEntry{pid: 31, ppid: 30, cwd: canonical, argv: []string{"orphan-child"}},
		procEntry{pid: 32, ppid: 1, cwd: shadow + "-other", argv: []string{"neighbour"}},
		procEntry{pid: 33, ppid: 21, cwd: canonical},
		procEntry{pid: 40, ppid: 10, argv: []string{"treehouse", holdCommand, "--socket", "b"}},
		procEntry{pid: 41, ppid: 40, cwd: canonical, argv: []string{"go", "test"}},
	)
	own, err := seatProcs(table, 23, shadow)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pidsOf(own), []int{24, 30, 31}; !slices.Equal(got, want) {
		t.Fatalf("seat processes = %v, want %v", got, want)
	}
	// The harness and the other seat's run are both refused, and nothing stops.
	for _, args := range [][]string{{"21"}, {"24", "41"}, {"x"}, {}} {
		if pids, err := stopTargets(own, args); err == nil {
			t.Errorf("stopTargets(%v) = %v, want a refusal", args, pids)
		}
	}
	if pids, err := stopTargets(own, []string{"24", "30"}); err != nil || !slices.Equal(pids, []int{24, 30}) {
		t.Errorf("stopTargets = %v, %v", pids, err)
	}
}

func TestSeatProcsOutsideASeatSelectsNothing(t *testing.T) {
	table := procTable(procEntry{pid: 5, ppid: 1, cwd: "/anywhere", argv: []string{"bash"}})
	if own, err := seatProcs(table, 5, ""); err == nil {
		t.Fatalf("seatProcs = %v, want an error", pidsOf(own))
	}
}

func TestCommandLineKeepsSecretsOut(t *testing.T) {
	leak := "ghp_" + strings.Repeat("a", 36)
	for _, argv := range [][]string{
		{"curl", "-H", "Authorization: Bearer " + leak},
		{"tool", "--token", "hunter2hunter2"},
		{"tool", "--api-key=hunter2hunter2"},
		// Joined here so the secret scan does not read the fixture as a real one.
		{"git", "clone", "https://u:" + "hunter2hunter2" + "@example.invalid/r"},
		{"bash", "-c", "PASSWORD=hunter2hunter2 run"},
		{"echo", leak},
	} {
		if line := commandLine(argv); strings.Contains(line, "hunter2") || strings.Contains(line, leak) {
			t.Errorf("commandLine(%q) = %q", argv, line)
		}
	}
	if got := commandLine([]string{"go", "test", "-p", "2", "./..."}); got != "go test -p 2 ./..." {
		t.Errorf("commandLine = %q", got)
	}
}
