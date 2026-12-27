package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLaunchRefusesFromInsideANativeSessionShadow(t *testing.T) {
	var spawns []recordedSpawn
	clearShadowEnv(t)
	t.Setenv(nativeSessionEnv, "ds74")
	out, err := runAtermRaw(t, stubDeps(t, &spawns, true), "eng-platform", "claude")
	if err == nil {
		t.Fatalf("a nested launch should refuse\n%s", out)
	}
	if code := exitCodeFor(err); code != exitNested {
		t.Fatalf("exit code = %d, want %d: %v", code, exitNested, err)
	}
	if !strings.Contains(err.Error(), "ds74") {
		t.Fatalf("the refusal should name the session it refused from: %v", err)
	}
	if len(spawns) != 0 {
		t.Fatalf("a refused launch should open no window, got %d", len(spawns))
	}
}

// The refusal has to stay clear of the read-only paths, because --dry-run is
// how the identity card is inspected from inside a session. agentic-os#1456
func TestDryRunStillWorksFromInsideANativeSessionShadow(t *testing.T) {
	var spawns []recordedSpawn
	clearShadowEnv(t)
	t.Setenv(nativeSessionEnv, "ds74")
	if _, err := runAtermRaw(t, stubDeps(t, &spawns, true), "--dry-run", "eng-platform", "claude"); err != nil {
		t.Fatalf("dry run inside a shadow: %v", err)
	}
	if _, err := runAtermRaw(t, stubDeps(t, &spawns, true), "--list"); err != nil {
		t.Fatalf("list inside a shadow: %v", err)
	}
	if len(spawns) != 0 {
		t.Fatalf("neither reads a window open, got %d", len(spawns))
	}
}

func TestLaunchProceedsWithoutANativeSessionShadow(t *testing.T) {
	var spawns []recordedSpawn
	t.Setenv(nativeSessionEnv, "")
	if _, err := runAtermRaw(t, stubDeps(t, &spawns, true), "eng-platform", "claude"); err != nil {
		t.Fatalf("top-level launch: %v", err)
	}
	if len(spawns) != 1 {
		t.Fatalf("spawned %d windows, want 1", len(spawns))
	}
}

func TestDoctorFailsInsideANativeSessionShadow(t *testing.T) {
	var spawns []recordedSpawn
	clearShadowEnv(t)
	t.Setenv(nativeSessionEnv, "ds74")
	out, err := runAtermRaw(t, stubDeps(t, &spawns, true), "doctor", "--json")
	if err == nil {
		t.Fatalf("doctor should fail the launch chain from inside a shadow\n%s", out)
	}
	check, ok := doctorVerdicts(t, out)["native session"]
	if !ok {
		t.Fatalf("doctor reported no native session check\n%s", out)
	}
	if check.Status != doctorFail {
		t.Fatalf("native session status = %q, want %q", check.Status, doctorFail)
	}
	if !strings.Contains(check.Detail, "ds74") {
		t.Fatalf("the check should name the session: %q", check.Detail)
	}
}

func TestDoctorPassesTheNativeSessionCheckAtTheTopLevel(t *testing.T) {
	var spawns []recordedSpawn
	out, err := runAterm(t, stubDeps(t, &spawns, true), "doctor", "--json")
	if err != nil {
		t.Fatalf("doctor: %v\n%s", err, out)
	}
	if check := doctorVerdicts(t, out)["native session"]; check.Status != doctorOK {
		t.Fatalf("native session status = %q, want %q", check.Status, doctorOK)
	}
}

func TestRefusalUnwrapsToItsExitCode(t *testing.T) {
	// A modern shadow publishes the canonical trio, and inheriting it makes the
	// launch complete, so the refusal under test never fires. #1460
	clearShadowEnv(t)
	clearShadowEnv(t)
	t.Setenv(nativeSessionEnv, "ds74")
	err := refuseNestedLaunch()
	if err == nil {
		t.Fatal("refuseNestedLaunch returned nil inside a shadow")
	}
	var typed exitError
	if !errors.As(err, &typed) {
		t.Fatalf("the refusal should carry an exit code: %v", err)
	}
}

// A bare invocation used to die on the working directory, which is the same
// root cause reported as its symptom. agentic-os#1460
func TestRefusalOutrunsTheWorkingDirectoryCheck(t *testing.T) {
	var spawns []recordedSpawn
	clearShadowEnv(t)
	clearShadowEnv(t)
	t.Setenv(nativeSessionEnv, "ds74")
	t.Setenv(defaultWorkingEnvVar, "")
	t.Setenv("HOME", filepath.Join(t.TempDir(), "no-projects-here"))
	stdout := &bytes.Buffer{}
	command := newCommand(stubDeps(t, &spawns, true))
	command.Writer = stdout
	err := command.Run(context.Background(), []string{"aterm", "eng-platform", "claude"})
	if err == nil {
		t.Fatalf("a nested launch should refuse\n%s", stdout.String())
	}
	if code := exitCodeFor(err); code != exitNested {
		t.Fatalf("exit code = %d, want %d: %v", code, exitNested, err)
	}
}

func clearShadowEnv(t *testing.T) {
	t.Helper()
	for _, variable := range []string{
		nativeSessionEnv, nativeSessionRootEnv, nativeSessionProjectsEnv,
		canonicalHomeEnv, canonicalProjectsEnv,
	} {
		t.Setenv(variable, "")
	}
}

func shadowEnv(t *testing.T) canonicalLaunch {
	t.Helper()
	home := t.TempDir()
	launch := canonicalLaunch{
		Session:  "ds74",
		Root:     "/tmp/aos/native/ds74",
		Home:     home,
		Projects: filepath.Join(home, "projects"),
	}
	t.Setenv(nativeSessionEnv, launch.Session)
	t.Setenv(nativeSessionRootEnv, launch.Root)
	t.Setenv(nativeSessionProjectsEnv, launch.Root+"/projects")
	t.Setenv(canonicalHomeEnv, launch.Home)
	t.Setenv(canonicalProjectsEnv, launch.Projects)
	return launch
}

// The refusal survives only for an aos too old to publish the canonical values,
// which is the case the guard was built for. agentic-os#1460
func TestLaunchProceedsInsideAShadowThatPublishesTheCanonicalValues(t *testing.T) {
	var spawns []recordedSpawn
	shadowEnv(t)
	if _, err := runAtermRaw(t, stubDeps(t, &spawns, true), "eng-platform", "claude"); err != nil {
		t.Fatalf("launch inside a complete shadow: %v", err)
	}
	if len(spawns) != 1 {
		t.Fatalf("spawned %d windows, want 1", len(spawns))
	}
}

func TestCanonicalEnvironReplacesTheShadowWithWhatItReplaced(t *testing.T) {
	launch := shadowEnv(t)
	environ := []string{
		"HOME=/tmp/aos/native/ds74/home",
		"USERPROFILE=/tmp/aos/native/ds74/home",
		"XDG_CONFIG_HOME=/tmp/aos/native/ds74/home/.config",
		"CLAUDE_CONFIG_DIR=/tmp/aos/native/ds74/home/.claude",
		nativeSessionEnv + "=ds74",
		nativeSessionRootEnv + "=/tmp/aos/native/ds74",
		nativeSessionProjectsEnv + "=/tmp/aos/native/ds74/projects",
		canonicalHomeEnv + "=" + launch.Home,
		canonicalProjectsEnv + "=" + launch.Projects,
		"PATH=/tmp/aos/native/ds74/home/.local/bin:/opt/homebrew/bin:/usr/bin",
		"EDITOR=vim",
		"NOTE=/tmp/aos/native/ds74 is where the shadow lives",
		childSessionEnv + "=1",
		agentComposeLaunchDepthEnv + "=1",
		"AGENT_COMPOSE_LAUNCH=1",
	}
	got := map[string]string{}
	for _, entry := range canonicalEnviron(environ, launch) {
		name, value, _ := strings.Cut(entry, "=")
		got[name] = value
	}
	if got["HOME"] != launch.Home {
		t.Fatalf("HOME = %q, want %q", got["HOME"], launch.Home)
	}
	if got[defaultWorkingEnvVar] != launch.Projects {
		t.Fatalf("%s = %q, want %q", defaultWorkingEnvVar, got[defaultWorkingEnvVar], launch.Projects)
	}
	for _, gone := range []string{
		"USERPROFILE", "XDG_CONFIG_HOME", "CLAUDE_CONFIG_DIR",
		nativeSessionEnv, nativeSessionRootEnv, nativeSessionProjectsEnv,
		canonicalHomeEnv, canonicalProjectsEnv, childSessionEnv, agentComposeLaunchDepthEnv,
	} {
		if _, still := got[gone]; still {
			t.Fatalf("%s should not reach the new session, got %q", gone, got[gone])
		}
	}
	if got["PATH"] != "/opt/homebrew/bin:/usr/bin" {
		t.Fatalf("PATH kept a shadow entry: %q", got["PATH"])
	}
	if got["EDITOR"] != "vim" {
		t.Fatalf("an unrelated variable was dropped: %q", got["EDITOR"])
	}
	if got["AGENT_COMPOSE_LAUNCH"] != "1" {
		t.Fatalf("the converge-skip marker was dropped: %q", got["AGENT_COMPOSE_LAUNCH"])
	}
	// A value that mentions the root without being a path under it is kept,
	// because the rule is a path match rather than a substring match.
	if got["NOTE"] == "" {
		t.Fatal("a value merely mentioning the root should survive")
	}
}

func TestCanonicalEnvironStaysOutOfTheWayWhenItCannotHelp(t *testing.T) {
	clearShadowEnv(t)
	if environ := canonicalEnviron([]string{"HOME=/Users/kai"}, readCanonicalLaunch()); environ != nil {
		t.Fatalf("a top-level launch should inherit unchanged, got %v", environ)
	}
	clearShadowEnv(t)
	t.Setenv(nativeSessionEnv, "ds74")
	if environ := canonicalEnviron([]string{"HOME=/x"}, readCanonicalLaunch()); environ != nil {
		t.Fatalf("an incomplete shadow has nothing to build from, got %v", environ)
	}
}

func TestDoctorPassesInsideAShadowThatPublishesTheCanonicalValues(t *testing.T) {
	var spawns []recordedSpawn
	shadowEnv(t)
	out, err := runAtermRaw(t, stubDeps(t, &spawns, true), "doctor", "--json")
	if err != nil {
		t.Fatalf("doctor: %v\n%s", err, out)
	}
	if check := doctorVerdicts(t, out)["native session"]; check.Status != doctorOK {
		t.Fatalf("native session status = %q, want %q", check.Status, doctorOK)
	}
}

// The launch resolves its own working directory before it builds the child's
// environment, and inside a shadow both fallbacks point at an empty home.
func TestDefaultWorkingDirectoryPrefersTheCanonicalProjectsRoot(t *testing.T) {
	launch := shadowEnv(t)
	t.Setenv(defaultWorkingEnvVar, "/tmp/aos/native/ds74/home/projects")
	if got := defaultWorkingDirectory(); got != launch.Projects {
		t.Fatalf("default working directory = %q, want %q", got, launch.Projects)
	}
	clearShadowEnv(t)
	t.Setenv(defaultWorkingEnvVar, "/Users/kai/projects")
	if got := defaultWorkingDirectory(); got != "/Users/kai/projects" {
		t.Fatalf("a top-level launch should keep %s, got %q", defaultWorkingEnvVar, got)
	}
}

// An incomplete shadow with no PROJECTS_ROOT falls back to <home>/projects,
// which a shadow home does not hold.
func TestDefaultWorkingDirectoryCheckNamesTheVariablesThatShouldHaveSettledIt(t *testing.T) {
	clearShadowEnv(t)
	t.Setenv(defaultWorkingEnvVar, "")
	t.Setenv("HOME", t.TempDir())
	err := checkDefaultWorkingDirectory()
	if err == nil {
		t.Fatal("a fallback that does not exist should fail the launch")
	}
	for _, name := range []string{defaultWorkingEnvVar, canonicalProjectsEnv, canonicalHomeEnv, nativeSessionRootEnv} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("the error should name %s: %v", name, err)
		}
	}
	if code := exitCodeFor(err); code != exitUsage {
		t.Errorf("exit code = %d, want %d", code, exitUsage)
	}
}

func TestDefaultWorkingDirectoryCheckPassesForARealProjectsRoot(t *testing.T) {
	clearShadowEnv(t)
	t.Setenv(defaultWorkingEnvVar, t.TempDir())
	if err := checkDefaultWorkingDirectory(); err != nil {
		t.Fatalf("a real projects root should pass: %v", err)
	}
}

func TestSendNewFailsBeforeDialingWhenTheDefaultDirectoryIsGone(t *testing.T) {
	clearShadowEnv(t)
	t.Setenv(defaultWorkingEnvVar, "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv(sessionTokenEnv, "unused")
	for _, opts := range []sendOptions{{Fresh: true}, {Launch: true}} {
		_, err := sendMessage("scientist", "hello", opts)
		if err == nil || !strings.Contains(err.Error(), defaultWorkingEnvVar) {
			t.Fatalf("%+v: want an immediate error naming %s, got %v", opts, defaultWorkingEnvVar, err)
		}
	}
}

// A test daemon driven from a seat points its override variables under the
// shadow, which a nested launch drops. COI-3673
func TestNestedLaunchRefusesWhenAnOverrideWouldBeDropped(t *testing.T) {
	for _, name := range []string{daemonSocketEnv, daemonHostSocketEnv, stateDirEnv, composeRosterEnv} {
		t.Run(name, func(t *testing.T) {
			var spawns []recordedSpawn
			launch := shadowEnv(t)
			t.Setenv(name, launch.Root+"/test-daemon/value")
			out, err := runAtermRaw(t, stubDeps(t, &spawns, true), "eng-platform", "claude")
			if err == nil {
				t.Fatalf("a launch that drops %s should refuse\n%s", name, out)
			}
			if code := exitCodeFor(err); code != exitNested {
				t.Fatalf("exit code = %d, want %d: %v", code, exitNested, err)
			}
			if !strings.Contains(err.Error(), name) {
				t.Fatalf("the refusal should name %s: %v", name, err)
			}
			if len(spawns) != 0 {
				t.Fatalf("spawned %d windows before refusing", len(spawns))
			}
		})
	}
}

func TestNestedLaunchKeepsAnOverrideOutsideTheShadow(t *testing.T) {
	var spawns []recordedSpawn
	shadowEnv(t)
	t.Setenv(daemonSocketEnv, "/run/user/1000/aterm/daemon.sock")
	if _, err := runAtermRaw(t, stubDeps(t, &spawns, true), "eng-platform", "claude"); err != nil {
		t.Fatalf("an override the filter keeps is no reason to refuse: %v", err)
	}
}

func TestRunSelfRefusesWhenAnOverrideWouldBeDropped(t *testing.T) {
	launch := shadowEnv(t)
	t.Setenv(daemonSocketEnv, launch.Root+"/test-daemon/d.sock")
	err := runSelf([]string{"--headless", "eng-platform"})
	if err == nil || exitCodeFor(err) != exitNested || !strings.Contains(err.Error(), daemonSocketEnv) {
		t.Fatalf("runSelf should refuse naming %s with exit %d, got %v", daemonSocketEnv, exitNested, err)
	}
}

func TestDroppedStandInsNamesOnlyHarnessBinariesUnderTheShadow(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	write := func(dir, name string, mode os.FileMode) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	standIn := write(root, "claude", 0o755)
	write(root, "git", 0o755)
	write(root, "codex", 0o644)
	write(outside, "claude", 0o755)
	launch := canonicalLaunch{Session: "s", Root: root, Home: "/home/x", Projects: "/home/x/projects"}
	path := strings.Join([]string{root, outside}, string(os.PathListSeparator))
	if got := droppedStandIns(path, launch); !slices.Equal(got, []string{standIn}) {
		t.Fatalf("droppedStandIns = %v, want %v", got, []string{standIn})
	}
	if got := droppedStandIns(path, canonicalLaunch{}); got != nil {
		t.Fatalf("outside a shadow nothing is dropped, got %v", got)
	}
}
