package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestASeatScopeIsOptInAndLinuxOnly(t *testing.T) {
	if seatScopeArgv("linux", "", "50", "s~1") != nil || seatScopeArgv("linux", "  ", "50", "s~1") != nil {
		t.Fatal("no slice setting should mean no scope")
	}
	if seatScopeArgv("darwin", "treehouse-seats.slice", "50", "s~1") != nil {
		t.Fatal("a host without systemd should never be scoped")
	}
}

func TestASeatScopeNamesItsUnitSliceAndWeight(t *testing.T) {
	got := seatScopeArgv("linux", " treehouse-seats.slice ", "50", "eng-platform-x~ab12")
	want := []string{"systemd-run", "--user", "--scope", "--quiet", "--collect",
		"--unit=treehouse-seat-eng-platform-x_ab12", "--slice=treehouse-seats.slice", "-p", "CPUWeight=50", "--"}
	if !slices.Equal(got, want) {
		t.Fatalf("argv %q, want %q", got, want)
	}
}

func TestAnUnreadableSeatWeightLeavesTheSlicesOwn(t *testing.T) {
	for _, weight := range []string{"", "heavy", "0", "10001", "-3"} {
		if got := seatScopeArgv("linux", "s.slice", weight, "n"); slices.Contains(got, "-p") {
			t.Errorf("weight %q should not set CPUWeight: %q", weight, got)
		}
	}
}

func TestTheHolderStartsScopedOnlyWhenTheHostCanScope(t *testing.T) {
	socket := "/run/hold/boss~c3.sock"
	yes, no := func(string) bool { return true }, func(string) bool { return false }

	program, args := holderCommand("/bin/treehouse", socket, "linux", "", "", yes)
	if program != "/bin/treehouse" || !slices.Equal(args, []string{"hold", "--socket", socket}) {
		t.Fatalf("unset should be the plain spawn, got %s %q", program, args)
	}
	program, args = holderCommand("/bin/treehouse", socket, "linux", "s.slice", "", no)
	if program != "/bin/treehouse" || !slices.Equal(args, []string{"hold", "--socket", socket}) {
		t.Fatalf("a host that cannot scope should fall back, got %s %q", program, args)
	}
	program, args = holderCommand("/bin/treehouse", socket, "linux", "s.slice", "100", yes)
	tail := []string{"--", "/bin/treehouse", "hold", "--socket", socket}
	if program != "systemd-run" || !slices.Equal(args[len(args)-len(tail):], tail) || !slices.Contains(args, "--unit=treehouse-seat-boss_c3") {
		t.Fatalf("scoped spawn wrong: %s %q", program, args)
	}
}

// A real scope on a dashless throwaway slice, which shares no parent with live seats.
func TestAHolderStartedUnderTheSeatSliceLivesInItsOwnScope(t *testing.T) {
	if _, err := exec.LookPath("systemd-run"); err != nil {
		t.Skip("no systemd-run")
	}
	slice := "aterm_seat_scope_test.slice"
	if out, err := exec.Command("systemd-run", "--user", "--scope", "--quiet", "--collect", "--slice="+slice, "--", "true").CombinedOutput(); err != nil {
		t.Skipf("no user manager to scope in: %v %s", err, out)
	}
	t.Cleanup(func() {
		// A holder outlives its seat on purpose, so a bare stop waits out systemd's grace.
		_ = exec.Command("systemctl", "--user", "kill", "--signal=SIGKILL", slice).Run()
		_ = exec.Command("systemctl", "--user", "stop", slice).Run()
	})
	t.Setenv(seatSliceEnv, slice)
	t.Setenv(seatCPUWeightEnv, "20")

	dir, err := os.MkdirTemp("", "aterm-scope-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	pid, err := startHolder(holdSocketPath(dir, "scoped~t1"), frame{
		Type: "spawn", Session: "scoped~t1", Argv: []string{"/bin/sh", "-c", "while :; do sleep 1; done"},
		Env: os.Environ(), Cwd: dir, Rows: 24, Cols: 80,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cgroup"))
	if err != nil {
		t.Fatalf("read cgroup of %d: %v", pid, err)
	}
	if line := strings.TrimSpace(string(raw)); !strings.Contains(line, slice+"/treehouse-seat-") {
		t.Fatalf("seat process %d is in %q, want a treehouse-seat scope under %s", pid, line, slice)
	}
}

func TestTheTestsNeverInheritTheHostsSeatSlice(t *testing.T) {
	for _, name := range []string{seatSliceEnv, seatCPUWeightEnv} {
		if value := os.Getenv(name); value != "" {
			t.Fatalf("%s=%q reached a test, so its holders would start in the host's user manager", name, value)
		}
	}
}
