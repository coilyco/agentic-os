package main

import (
	"os"
	"path/filepath"
	"strings"
)

// guardShimsEnv names the directory of guarded binaries every seat's PATH leads with.
// A terminal and any process the daemon did not spawn as a seat keep their own PATH.
const guardShimsEnv = "ATERM_GUARD_SHIMS"

// withGuardShims leads a seat's PATH with the guard directory and names the claude-env.sh
// beside it as CLAUDE_ENV_FILE. No directory, or no PATH in the launch, changes nothing.
func (d *daemon) withGuardShims(environ []string) []string {
	if d.guardShims == "" {
		return environ
	}
	envFile := filepath.Join(d.guardShims, "claude-env.sh")
	_, statErr := os.Stat(envFile)
	kept := make([]string, 0, len(environ)+1)
	hasEnvFile := false
	for _, entry := range environ {
		key, value, _ := strings.Cut(entry, "=")
		switch key {
		case "PATH":
			if value != d.guardShims && !strings.HasPrefix(value, d.guardShims+string(os.PathListSeparator)) {
				entry = "PATH=" + d.guardShims + string(os.PathListSeparator) + value
			}
		case "CLAUDE_ENV_FILE":
			hasEnvFile = value != ""
		}
		kept = append(kept, entry)
	}
	if !hasEnvFile && statErr == nil {
		kept = append(kept, "CLAUDE_ENV_FILE="+envFile)
	}
	return kept
}
