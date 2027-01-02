package main

import (
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/coilyco/agentic-os/aos-cli/roles"
)

// The launch argv and env the seat execs with are what bind, so these read both.
func launchedMemoryEnv(t *testing.T) string {
	t.Helper()
	return os.Getenv(nativeAutoMemoryEnv)
}

func TestRoleMemoryPolicyForcesAutoMemoryOnForARoleThatSetsIt(t *testing.T) {
	t.Setenv(nativeAutoMemoryEnv, "1")
	roleListAutoMemory(t, "director", true)
	command := []string{"agent-compose", "launch", "director", "claude", "--", "a prompt"}
	got, err := applyRoleMemoryPolicy(command, "claude", "director")
	if err != nil {
		t.Fatal(err)
	}
	if env := launchedMemoryEnv(t); env != "0" {
		t.Errorf("%s = %q, want 0 (forced on over the host's autoMemoryEnabled false)", nativeAutoMemoryEnv, env)
	}
	if !reflect.DeepEqual(got, command) {
		t.Errorf("a role with auto memory keeps its argv, got %q", got)
	}
}

func TestRoleMemoryPolicyForcesAutoMemoryOffAndDeniesTheDirForEveryOtherRole(t *testing.T) {
	t.Setenv(nativeAutoMemoryEnv, "0")
	roleListAutoMemory(t, "platform", false)
	got, err := applyRoleMemoryPolicy([]string{"agent-compose", "launch", "platform", "claude", "--", "a prompt"}, "claude", "platform")
	if err != nil {
		t.Fatal(err)
	}
	if env := launchedMemoryEnv(t); env != "1" {
		t.Errorf("%s = %q, want 1", nativeAutoMemoryEnv, env)
	}
	want := []string{"agent-compose", "launch", "platform", "claude", "--disallowedTools=" + nativeMemoryDeny, "--", "a prompt"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("argv\n got %q\nwant %q, the deny sits ahead of the prompt", got, want)
	}
}

// Spec mode adds the deny itself, and a second copy would only repeat it.
func TestRoleMemoryPolicyLeavesTheDenyToSpecMode(t *testing.T) {
	t.Setenv(nativeLaunchSpecEnv, "1")
	t.Setenv(nativeAutoMemoryEnv, "0")
	roleListAutoMemory(t, "platform", false)
	command := []string{"agent-compose", "launch", "platform", "claude"}
	got, err := applyRoleMemoryPolicy(command, "claude", "platform")
	if err != nil {
		t.Fatal(err)
	}
	if env := launchedMemoryEnv(t); env != "1" {
		t.Errorf("%s = %q, want 1 in spec mode too", nativeAutoMemoryEnv, env)
	}
	if !reflect.DeepEqual(got, command) {
		t.Errorf("spec mode owns the deny flag, got %q", got)
	}
}

func TestRoleMemoryPolicyLeavesOtherHarnessesAndRolelessLaunchesAlone(t *testing.T) {
	roleListAutoMemory(t, "platform", false)
	for name, c := range map[string]struct{ harness, role string }{
		"codex":   {"codex", "platform"},
		"goose":   {"goose", "platform"},
		"no role": {"claude", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(nativeAutoMemoryEnv, "keep")
			command := []string{"agent-compose", "launch", c.role, c.harness}
			got, err := applyRoleMemoryPolicy(command, c.harness, c.role)
			if err != nil {
				t.Fatal(err)
			}
			if env := launchedMemoryEnv(t); env != "keep" || !reflect.DeepEqual(got, command) {
				t.Errorf("env %q, argv %q: want neither touched", env, got)
			}
		})
	}
}

func TestRoleMemoryPolicyRefusesWhenTheRoleListCannotLoad(t *testing.T) {
	previous := loadRoleList
	loadRoleList = func() (roles.Document, error) { return roles.Document{}, errors.New("broken") }
	t.Cleanup(func() { loadRoleList = previous })
	if _, err := applyRoleMemoryPolicy([]string{"agent-compose", "launch", "platform", "claude"}, "claude", "platform"); err == nil {
		t.Fatal("a seat must not start without its memory policy")
	}
}
