package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// aos sets these exactly when the process is running inside a per-session
// shadow, so they are declared markers rather than derived ones.
const (
	nativeSessionEnv         = "AOS_NATIVE_SESSION"
	nativeSessionRootEnv     = "AOS_NATIVE_SESSION_ROOT"
	nativeSessionProjectsEnv = "AOS_NATIVE_SESSION_PROJECTS"
	nativeSessionsDirEnv     = "AOS_NATIVE_SESSIONS_DIR"
	canonicalHomeEnv         = "AOS_NATIVE_CANONICAL_HOME"
	canonicalProjectsEnv     = "AOS_NATIVE_CANONICAL_PROJECTS"
	// A launched window is a session rather than a subagent of the one that
	// opened it, and inheriting this marker turns its transcript off.
	childSessionEnv = "CLAUDE_CODE_CHILD_SESSION"
	// A window opened from a seat restarts agent-compose's one-hop bound. The launch marker
	// stays, so the launch still skips host convergence. See docs/aterm.md.
	agentComposeLaunchDepthEnv = "AGENT_COMPOSE_LAUNCH_DEPTH"
	// The roster override agent-compose reads, which a test daemon points at a fixture.
	composeRosterEnv = "AGENT_COMPOSE_ROSTER"
)

// canonicalLaunch is what a session inside a shadow needs in order to open one
// that is not. See docs/aterm.md.
type canonicalLaunch struct {
	Session  string
	Root     string
	Home     string
	Projects string
}

func readCanonicalLaunch() canonicalLaunch {
	return canonicalLaunch{
		Session:  strings.TrimSpace(os.Getenv(nativeSessionEnv)),
		Root:     strings.TrimSpace(os.Getenv(nativeSessionRootEnv)),
		Home:     strings.TrimSpace(os.Getenv(canonicalHomeEnv)),
		Projects: strings.TrimSpace(os.Getenv(canonicalProjectsEnv)),
	}
}

func (launch canonicalLaunch) inShadow() bool { return launch.Session != "" }

func (launch canonicalLaunch) complete() bool {
	return launch.Root != "" && launch.Home != "" && launch.Projects != ""
}

// refuseNestedLaunch stops a launch whose window could only show an error. An
// aos too old to publish the canonical values is the remaining case.
func refuseNestedLaunch() error {
	launch := readCanonicalLaunch()
	if !launch.inShadow() || launch.complete() {
		return nil
	}
	return withExit(exitNested, fmt.Errorf(
		"refusing to launch from inside native session %s: the aos that opened it does not "+
			"publish %s, %s, and %s, so the new window would inherit this session's home and "+
			"die before the harness starts. Upgrade aos, or launch from the role's Dock bundle",
		launch.Session, nativeSessionRootEnv, canonicalHomeEnv, canonicalProjectsEnv,
	))
}

// testDaemonOverrides are the variables that point a launch at a daemon, state
// directory or roster other than the host's.
var testDaemonOverrides = []string{daemonSocketEnv, daemonHostSocketEnv, stateDirEnv, composeRosterEnv}

// droppedDaemonOverrides names each override canonicalEnviron would drop for
// pointing under this session's shadow.
func droppedDaemonOverrides(environ []string, launch canonicalLaunch) []string {
	if !launch.inShadow() || !launch.complete() {
		return nil
	}
	var dropped []string
	for _, entry := range environ {
		name, value, split := strings.Cut(entry, "=")
		if split && underRoot(value, launch.Root) && slices.Contains(testDaemonOverrides, name) {
			dropped = append(dropped, name)
		}
	}
	return dropped
}

// refuseDroppedOverrides stops a nested launch whose test-daemon override the
// canonical environment would drop. COI-3673
func refuseDroppedOverrides(environ []string) error {
	dropped := droppedDaemonOverrides(environ, readCanonicalLaunch())
	if len(dropped) == 0 {
		return nil
	}
	return withExit(exitNested, fmt.Errorf(
		"refusing to launch from inside native session %s: %s point%s under this session's shadow, "+
			"and a nested launch drops every such value, so the child would open on the host's real "+
			"daemon instead of yours. Start the test daemon outside the shadow and launch from there, "+
			"or drive it with a spawn frame (docs/aterm.md)",
		readCanonicalLaunch().Session, strings.Join(dropped, ", "), pluralVerb(len(dropped)),
	))
}

// droppedStandIns names each harness binary on a PATH entry a nested launch drops,
// so a stand-in is not swapped for the real harness without a word. COI-5488
func droppedStandIns(path string, launch canonicalLaunch) []string {
	if !launch.inShadow() || !launch.complete() {
		return nil
	}
	var found []string
	for _, entry := range filepath.SplitList(path) {
		if !underRoot(entry, launch.Root) {
			continue
		}
		for _, harness := range nativeHarnesses {
			candidate := filepath.Join(entry, harness)
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
				found = append(found, candidate)
			}
		}
	}
	return found
}

func pluralVerb(count int) string {
	if count == 1 {
		return "s"
	}
	return ""
}

// checkDefaultWorkingDirectory fails a launch whose fallback root does not exist,
// naming the variables that should have settled it.
func checkDefaultWorkingDirectory() error {
	dir := defaultWorkingDirectory()
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return nil
	}
	launch := readCanonicalLaunch()
	missing := []string{}
	for _, entry := range []struct{ name, value string }{
		{defaultWorkingEnvVar, os.Getenv(defaultWorkingEnvVar)},
		{canonicalProjectsEnv, launch.Projects},
		{canonicalHomeEnv, launch.Home},
		{nativeSessionRootEnv, launch.Root},
	} {
		if strings.TrimSpace(entry.value) == "" {
			missing = append(missing, entry.name)
		}
	}
	return withExit(exitUsage, fmt.Errorf(
		"the default working directory %q does not exist, and %s %s unset. "+
			"Set %s to the real projects root, or pass --working-directory",
		dir, strings.Join(missing, ", "), pluralIs(len(missing)), defaultWorkingEnvVar,
	))
}

func pluralIs(count int) string {
	if count == 1 {
		return "is"
	}
	return "are"
}

// launchWorkingDirectory is the flag's value, checked. A directory the person
// named keeps the plain stat error, since the variables did not choose it.
func launchWorkingDirectory(explicit bool, value string) (string, error) {
	if !explicit {
		if err := checkDefaultWorkingDirectory(); err != nil {
			return "", err
		}
	}
	return validateWorkingDirectory(value)
}

// canonicalEnviron drops every value pointing into this session's shadow and
// restores the canonical home and projects root. See docs/aterm.md.
func canonicalEnviron(environ []string, launch canonicalLaunch) []string {
	if !launch.inShadow() || !launch.complete() {
		return nil
	}
	kept := make([]string, 0, len(environ)+2)
	for _, entry := range environ {
		name, value, split := strings.Cut(entry, "=")
		if !split {
			continue
		}
		switch name {
		case nativeSessionEnv, nativeSessionRootEnv, nativeSessionProjectsEnv,
			canonicalHomeEnv, canonicalProjectsEnv, childSessionEnv, agentComposeLaunchDepthEnv:
			continue
		case "PATH":
			kept = append(kept, "PATH="+withoutShadowPath(value, launch.Root))
			continue
		}
		if underRoot(value, launch.Root) {
			continue
		}
		kept = append(kept, entry)
	}
	return append(kept, "HOME="+launch.Home, defaultWorkingEnvVar+"="+launch.Projects)
}

// underRoot matches a whole path rather than a substring, so a value that
// merely mentions the root is kept.
func underRoot(value, root string) bool {
	return value == root || strings.HasPrefix(value, root+string(os.PathSeparator))
}

func withoutShadowPath(value, root string) string {
	entries := strings.Split(value, string(os.PathListSeparator))
	kept := make([]string, 0, len(entries))
	for _, entry := range entries {
		if underRoot(entry, root) {
			continue
		}
		kept = append(kept, entry)
	}
	return strings.Join(kept, string(os.PathListSeparator))
}
