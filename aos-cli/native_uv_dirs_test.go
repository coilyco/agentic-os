package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestExportNativeUvDirs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uv keeps its directories outside .local on Windows")
	}
	for _, testCase := range []struct {
		name     string
		linked   bool
		operator map[string]string
		want     map[string]string
	}{
		{name: "linked .local pins the real home", linked: true, want: map[string]string{
			"UV_TOOL_DIR":           ".local/share/uv/tools",
			"UV_PYTHON_INSTALL_DIR": ".local/share/uv/python",
			"UV_TOOL_BIN_DIR":       ".local/bin",
		}},
		{name: "a sealed home is left alone"},
		{name: "operator settings win", linked: true,
			operator: map[string]string{"UV_TOOL_DIR": "/opt/tools", "XDG_DATA_HOME": "/opt/data"},
			want:     map[string]string{"UV_TOOL_BIN_DIR": ".local/bin"},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			home, sessionHome := t.TempDir(), t.TempDir()
			if err := os.Mkdir(filepath.Join(home, ".local"), 0o700); err != nil {
				t.Fatal(err)
			}
			if testCase.linked {
				if err := os.Symlink(filepath.Join(home, ".local"), filepath.Join(sessionHome, ".local")); err != nil {
					t.Fatal(err)
				}
			}
			variables := []string{"UV_TOOL_DIR", "UV_PYTHON_INSTALL_DIR", "UV_TOOL_BIN_DIR", "XDG_DATA_HOME", "XDG_BIN_HOME"}
			for _, variable := range variables {
				t.Setenv(variable, testCase.operator[variable])
			}

			if err := exportNativeUvDirs(sessionHome, home); err != nil {
				t.Fatal(err)
			}

			for _, variable := range variables[:3] {
				want := testCase.operator[variable]
				if relative, pinned := testCase.want[variable]; pinned {
					want = filepath.Join(home, filepath.FromSlash(relative))
				}
				if got := os.Getenv(variable); got != want {
					t.Errorf("%s = %q, want %q", variable, got, want)
				}
			}
		})
	}
}
