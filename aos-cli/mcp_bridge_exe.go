package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// mcpBridge is the command a goose seat runs to reach a headered server, this binary.
// A zero mcpBridge mounts none.
type mcpBridge struct {
	Exe       string
	Inventory string
}

// bridgeSelf says where the OS runs this binary and how it was invoked. A variable so a
// test can stand in a Homebrew install.
var bridgeSelf = func() (resolved, argv0 string, err error) {
	resolved, err = os.Executable()
	return resolved, os.Args[0], err
}

// mcpBridgeFor is the bridge a goose launch mounts a headered server through: this
// binary. One that cannot name itself mounts none, and the launch names what it dropped.
func mcpBridgeFor(inventory string) mcpBridge {
	resolved, argv0, err := bridgeSelf()
	if err != nil {
		return mcpBridge{}
	}
	return mcpBridge{Exe: stableExecutable(resolved, argv0, os.LookupEnv), Inventory: inventory}
}

// stableExecutable names this binary by a path surviving `brew upgrade`, which removes
// the Cellar path under a live goose seat (COI-3588).
func stableExecutable(resolved, argv0 string, env func(string) (string, bool)) string {
	want, err := filepath.EvalSymlinks(resolved)
	if err != nil {
		return resolved
	}
	same := func(candidate string) bool {
		got, err := filepath.EvalSymlinks(candidate)
		return filepath.IsAbs(candidate) && err == nil && got == want
	}
	if given, ok := env("AOS_BIN"); ok && same(given) {
		return given
	}
	if strings.Contains(argv0, string(filepath.Separator)) {
		if absolute, err := filepath.Abs(argv0); err == nil && same(absolute) && !inCellar(absolute) {
			return absolute
		}
	} else if found, err := exec.LookPath(argv0); err == nil {
		if absolute, err := filepath.Abs(found); err == nil && same(absolute) && !inCellar(absolute) {
			return absolute
		}
	}
	for _, link := range cellarLinks(resolved) {
		if same(link) {
			return link
		}
	}
	return resolved
}

// inCellar says whether path sits in a versioned Homebrew directory.
func inCellar(path string) bool {
	return slices.Contains(strings.Split(path, string(filepath.Separator)), "Cellar")
}

// cellarLinks are the paths Homebrew keeps pointing at the current version of a formula:
// `<prefix>/opt/<formula>/<rest>`, then `<prefix>/bin/<name>` for a binary under bin/.
func cellarLinks(resolved string) []string {
	parts := strings.Split(resolved, string(filepath.Separator))
	at := slices.Index(parts, "Cellar")
	if at < 0 || len(parts) < at+4 {
		return nil
	}
	prefix, formula, rest := strings.Join(parts[:at], string(filepath.Separator)), parts[at+1], parts[at+3:]
	links := []string{filepath.Join(prefix, "opt", formula, filepath.Join(rest...))}
	if len(rest) == 2 && rest[0] == "bin" {
		links = append(links, filepath.Join(prefix, "bin", rest[1]))
	}
	return links
}
