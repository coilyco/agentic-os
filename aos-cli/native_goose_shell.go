package main

import (
	"os"
	"path/filepath"
	"strings"
)

// gooseShellEnv names the program goose runs its shell tool through.
const gooseShellEnv = "GOOSE_SHELL"

// applyNativeGooseShell runs goose's shell calls through the redacting launcher from
// the first home that has one. An operator's own shell stays (COI-4860).
func applyNativeGooseShell(harness string, homes ...string) error {
	if harness != "goose" || os.Getenv(gooseShellEnv) != "" {
		return nil
	}
	for _, home := range homes {
		if strings.TrimSpace(home) == "" {
			continue
		}
		// Resolved, so it outlives a session home that is reaped.
		launcher, err := filepath.EvalSymlinks(filepath.Join(home, ".claude", "seat-shell", "bash"))
		if err != nil {
			continue
		}
		if info, err := os.Stat(launcher); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return os.Setenv(gooseShellEnv, launcher)
		}
	}
	return nil
}
