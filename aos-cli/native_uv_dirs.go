package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// uv records paths as HOME spells them, so a linked .local is pinned to the real
// home. An operator setting wins (COI-1070). Windows keeps these elsewhere.
func exportNativeUvDirs(sessionHome, home string) error {
	local := filepath.Join(home, ".local")
	if sessionHome == "" || runtime.GOOS == "windows" ||
		!samePath(filepath.Join(sessionHome, ".local"), local) {
		return nil
	}
	for _, pin := range []struct{ variable, base, path string }{
		{"UV_TOOL_DIR", "XDG_DATA_HOME", filepath.Join(local, "share", "uv", "tools")},
		{"UV_PYTHON_INSTALL_DIR", "XDG_DATA_HOME", filepath.Join(local, "share", "uv", "python")},
		{"UV_TOOL_BIN_DIR", "XDG_BIN_HOME", filepath.Join(local, "bin")},
	} {
		if os.Getenv(pin.variable) != "" || os.Getenv(pin.base) != "" {
			continue
		}
		if err := os.Setenv(pin.variable, pin.path); err != nil {
			return fmt.Errorf("set %s: %w", pin.variable, err)
		}
	}
	return nil
}
