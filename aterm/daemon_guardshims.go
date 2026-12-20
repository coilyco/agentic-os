package main

import (
	"os"
	"path/filepath"
	"strings"
)

// guardShimsEnv names the directory of guarded replacement binaries a seat's PATH leads
// with. It is seat-only: a plain terminal and any process the daemon did not spawn as a
// seat keep their own PATH, so a CI job in the same image still runs the real tools.
const guardShimsEnv = "ATERM_GUARD_SHIMS"

// withGuardShims leads a seat's PATH with the guard directory and points CLAUDE_ENV_FILE
// at the file beside it, which Claude Code sources to undo a shell snapshot that reordered
// PATH. A daemon with no directory, or a launch with no PATH, is left alone.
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
