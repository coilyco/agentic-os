package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// heldProfile writes a role config and a SingletonLock naming pid.
func heldProfile(t *testing.T, configs, role string, pid int) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(configs, "playwright_"+role+".json"), []byte(profileConfig(dir)), 0o600); err != nil {
		t.Fatal(err)
	}
	if pid != 0 {
		if err := os.Symlink(fmt.Sprintf("some-host-%d", pid), filepath.Join(dir, "SingletonLock")); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestBrowserHoldersNamesTheSeatBehindEachHeldProfile(t *testing.T) {
	configs := t.TempDir()
	t.Setenv(playwrightConfigEnv, configs)
	// Both pids are live, which profileLockPID requires: this test and its parent.
	self, parent := os.Getpid(), os.Getppid()
	heldProfile(t, configs, "eng-platform", self)
	heldProfile(t, configs, "frontend-eng", 0)
	streamed := heldProfile(t, configs, "scientist", parent)

	sessions := []sessionView{
		{Name: "eng-platform-a", PID: 900001, State: stateIdle, QuietSeconds: 3600},
		{Name: "scientist-b", PID: 900002, State: "busy"},
	}
	// eng-platform's browser is two processes below its seat's harness.
	processes := []processEntry{{PID: self, PPID: 900003}, {PID: 900003, PPID: 900001}}
	records := []browserRecord{{PID: parent, Session: "scientist-b", Profile: streamed}}

	roles := playwrightRoles()
	if want := []string{"eng-platform", "frontend-eng", "scientist"}; !slices.Equal(roles, want) {
		t.Fatalf("roles %v, want %v", roles, want)
	}
	out := &bytes.Buffer{}
	if err := writeRoleProfiles(out, roleProfiles(roles, sessions, processes, records), sessions, time.Now()); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	for index, wants := range [][]string{
		{"held since", "by eng-platform-a (idle 1h0m0s)", fmt.Sprintf("pid %d", self)},
		{"free"},
		{"by scientist-b (busy)", "the streamed browser"},
	} {
		for _, want := range wants {
			if !strings.Contains(lines[index], want) {
				t.Fatalf("line %d lacks %q:\n%s", index, want, out)
			}
		}
	}
}

func TestBrowserHoldersSaysWhenNoLiveSeatHoldsTheProfileOrThereIsNone(t *testing.T) {
	configs := t.TempDir()
	t.Setenv(playwrightConfigEnv, configs)
	heldProfile(t, configs, "eng-platform", os.Getpid())

	out := &bytes.Buffer{}
	profiles := roleProfiles([]string{"eng-platform", "psych"}, nil, nil, nil)
	if err := writeRoleProfiles(out, profiles, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"by no live seat on this host", "No Playwright profile is configured for the psych role"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
}

func TestBrowserHoldersListsAHeldSlotAndLeavesOutAFreeOne(t *testing.T) {
	configs := t.TempDir()
	t.Setenv(playwrightConfigEnv, configs)
	dir := heldProfile(t, configs, "frontend-eng", 0)
	for slot, pid := range map[string]int{"-slot2": os.Getpid(), "-slot3": 0} {
		if err := os.MkdirAll(dir+slot, 0o700); err != nil {
			t.Fatal(err)
		}
		if pid != 0 {
			if err := os.Symlink(fmt.Sprintf("some-host-%d", pid), filepath.Join(dir+slot, "SingletonLock")); err != nil {
				t.Fatal(err)
			}
		}
		// The wrapper's own lock file sits beside each slot.
		if err := os.WriteFile(dir+slot+".lock", nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	profiles := roleProfiles([]string{"frontend-eng"}, nil, nil, nil)

	labels := []string{}
	for _, profile := range profiles {
		labels = append(labels, profile.role)
	}
	if want := []string{"frontend-eng", "frontend-eng-slot2"}; !slices.Equal(labels, want) {
		t.Fatalf("listed %v, want %v", labels, want)
	}
	if profiles[0].pid != 0 || profiles[1].pid != os.Getpid() {
		t.Fatalf("pids %d and %d", profiles[0].pid, profiles[1].pid)
	}
}
