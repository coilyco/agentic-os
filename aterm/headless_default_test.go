package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHeadlessDefaultReadsTheEnvironmentThenDaemonEnv(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	if err := os.MkdirAll(filepath.Join(config, "aterm"), 0o700); err != nil {
		t.Fatal(err)
	}
	env := filepath.Join(config, "aterm", "daemon.env")
	if err := os.WriteFile(env, []byte("ATERM_OTHER=1\nATERM_HEADLESS=0\nATERM_HEADLESS=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if value, ok := daemonEnvValue(headlessEnv); !ok || value != "true" {
		t.Fatalf("daemon.env reads as the shell loaders do, the last line winning: %q, %v", value, ok)
	}
	earlier := headlessConfig
	t.Cleanup(func() { headlessConfig = earlier })
	headlessConfig = func() (string, bool) { return daemonEnvValue(headlessEnv) }
	if !headlessDefault() {
		t.Fatal("a daemon.env line sets the default when the environment is silent")
	}
	t.Setenv(headlessEnv, "false")
	if headlessDefault() {
		t.Fatal("the environment wins over daemon.env")
	}
	t.Setenv(headlessEnv, "nonsense")
	if headlessDefault() {
		t.Fatal("a value that does not parse is off, the shipped default")
	}
}

// COI-3901: with the operator default on, a plain launch opens no window, and an
// explicit --headless=false still does. Without it nothing changes.
func TestTheOperatorDefaultMakesAPlainLaunchHeadless(t *testing.T) {
	launch := func(args ...string) recordedSpawn {
		t.Helper()
		var spawns []recordedSpawn
		if _, err := runAterm(t, stubDeps(t, &spawns, true), args...); err != nil {
			t.Fatalf("launch %v: %v", args, err)
		}
		if len(spawns) != 1 {
			t.Fatalf("launch %v spawned %+v", args, spawns)
		}
		return spawns[0]
	}
	if launch("eng-platform", "claude").headless {
		t.Fatal("with no default a plain launch opens a window, as it ships")
	}
	t.Setenv(headlessEnv, "1")
	if !launch("eng-platform", "claude").headless {
		t.Fatal("with ATERM_HEADLESS=1 a plain launch is headless")
	}
	if launch("--headless=false", "eng-platform", "claude").headless {
		t.Fatal("an explicit --headless=false still opens a window")
	}
}
