package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	gitAttributionHarnessEnv  = "AGENT_GIT_ATTRIBUTION_HARNESS"
	gitAttributionCoauthorEnv = "AGENT_GIT_ATTRIBUTION_COAUTHOR"
)

// applyNativeGitAttribution sets up commit attribution for the launching harness, on a
// host whose installed shim declares support. See docs/native-git-attribution.md.
func applyNativeGitAttribution(harness, hostHome string) error {
	if strings.TrimSpace(harness) == "" || strings.TrimSpace(hostHome) == "" {
		return nil
	}
	shimDir := filepath.Join(hostHome, ".local", "libexec", "agent-git-attribution")
	if _, err := os.Stat(filepath.Join(shimDir, "launch-env")); err != nil {
		return nil
	}
	rest := slices.DeleteFunc(filepath.SplitList(os.Getenv("PATH")), func(entry string) bool {
		return entry == shimDir
	})
	// A parent harness's coauthor would outrank this launch's harness.
	if err := os.Unsetenv(gitAttributionCoauthorEnv); err != nil {
		return fmt.Errorf("unset %s: %w", gitAttributionCoauthorEnv, err)
	}
	for name, value := range map[string]string{
		gitAttributionHarnessEnv: harness,
		"PATH":                   strings.Join(append([]string{shimDir}, rest...), string(os.PathListSeparator)),
	} {
		if err := os.Setenv(name, value); err != nil {
			return fmt.Errorf("set %s: %w", name, err)
		}
	}
	return nil
}
