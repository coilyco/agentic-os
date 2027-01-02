package main

import (
	"fmt"
	"os"
)

// nativeAutoMemoryEnv outranks every settings file, --settings included, and the launch
// sets it for every claude role. Claude reads 0 as forced on and 1 as forced off.
const nativeAutoMemoryEnv = "CLAUDE_CODE_DISABLE_AUTO_MEMORY"

// applyRoleMemoryPolicy sets a claude role's auto memory from roles.json on any launch
// path. Only spec mode writes a settings fragment, so the env var is what binds.
func applyRoleMemoryPolicy(command []string, harness, role string) ([]string, error) {
	if harness != "claude" || role == "" {
		return command, nil
	}
	document, err := loadRoleList()
	if err != nil {
		return nil, fmt.Errorf("read the role memory policy: %w", err)
	}
	if document.AutoMemory(role) {
		return command, os.Setenv(nativeAutoMemoryEnv, "0")
	}
	if err := os.Setenv(nativeAutoMemoryEnv, "1"); err != nil {
		return nil, err
	}
	// Spec mode adds the same deny itself, in withRoleLaunchPolicy.
	if nativeLaunchSpecEnabled() {
		return command, nil
	}
	return insertNativeHarnessArgs(command, harness, []string{"--disallowedTools=" + nativeMemoryDeny}), nil
}
