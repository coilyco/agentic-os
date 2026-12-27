package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// A seat exports its own launch context to everything it runs, so the suite would
// otherwise read the host seat instead of the fixture each test builds.
func TestMain(m *testing.M) {
	clearLaunchContext()
	spawnNativeFleetPass = func() {}
	os.Exit(m.Run())
}

func clearLaunchContext() {
	prefixes := []string{"AGENT_COMPOSE_", "AOS_", "ATERM_"}
	names := []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", claudeAdditionalDirectoriesClaudeMdEnv}
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		launched := slices.Contains(names, name) ||
			slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(name, prefix) })
		if launched {
			_ = os.Unsetenv(name)
		}
	}
}
