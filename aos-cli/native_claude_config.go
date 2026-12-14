// Claude Code reads its config from CLAUDE_CONFIG_DIR, which sits one level
// below the home-root .claude.json most installs use. See docs/native-harness-config.md.

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// nativeClaudeConfigPath is the single owner of the config-location question.
// Both the MCP projection and the shadow staging resolve through it.
func nativeClaudeConfigPath(home string) string {
	scoped := filepath.Join(home, ".claude", ".claude.json")
	if _, err := os.Lstat(scoped); err == nil {
		return scoped
	}
	return filepath.Join(home, ".claude.json")
}

func linkNativeClaudeConfig(sourceHome, targetHome string) error {
	target := filepath.Join(targetHome, ".claude", ".claude.json")
	if _, err := os.Lstat(target); err == nil {
		return nil
	}
	source := nativeClaudeConfigPath(sourceHome)
	if _, err := os.Stat(source); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("inspect host Claude config %s: %w", source, err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return fmt.Errorf("create native Claude config directory: %w", err)
	}
	if err := os.Symlink(source, target); err != nil {
		return fmt.Errorf("link host Claude config %s: %w", source, err)
	}
	return nil
}

// A shadow home reaches the config through a symlink, and an atomic rename
// would replace that link with a copy, so writers resolve it first.
func nativeClaudeWritePath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}

// A staged session home is always its own CLAUDE_CONFIG_DIR, so its config sits
// inside .claude even when the host keeps the home-root spelling.
func nativeClaudeSessionConfigPath(sessionHome string) string {
	return filepath.Join(sessionHome, ".claude", ".claude.json")
}

// nativeClaudeTrustKeys are the per-project dialogs a launch pre-accepts; the
// composed CLAUDE.md imports host files outside every session path.
var nativeClaudeTrustKeys = []string{
	"hasTrustDialogAccepted",
	"hasCompletedProjectOnboarding",
	"hasClaudeMdExternalIncludesApproved",
	"hasClaudeMdExternalIncludesWarningShown",
}

// nativeClaudeTrustKeysFor drops the external-imports approval unless external is set,
// which only an import check passing sets. See nativeClaudeImportsApproved.
func nativeClaudeTrustKeysFor(external bool) []string {
	if external {
		return nativeClaudeTrustKeys
	}
	return nativeClaudeTrustKeys[:2]
}

func readNativeClaudeJSON(path string) (map[string]json.RawMessage, error) {
	top := map[string]json.RawMessage{}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &top); err != nil {
			return nil, fmt.Errorf("parse Claude config %s: %w", path, err)
		}
	case errors.Is(err, fs.ErrNotExist):
	default:
		return nil, fmt.Errorf("read Claude config %s: %w", path, err)
	}
	return top, nil
}

func writeNativeClaudeJSON(path string, top map[string]json.RawMessage) error {
	payload, err := json.MarshalIndent(top, "", "  ")
	if err != nil {
		return fmt.Errorf("render Claude config: %w", err)
	}
	return writeAtomicFile(path, appendNativeTrailingNewline(payload), 0o600)
}

// Folder trust is keyed by absolute project path, and every native session
// mints a fresh one, so the launcher pre-accepts the paths it just created.
func seedNativeClaudeTrust(configPath string, projects []string, external bool) error {
	_, err := seedNativeClaudeTrustChanged(configPath, projects, external)
	return err
}

// seedNativeClaudeTrustChanged is the seed, and whether it had anything to write.
func seedNativeClaudeTrustChanged(configPath string, projects []string, external bool) (bool, error) {
	path := nativeClaudeWritePath(configPath)
	top, err := readNativeClaudeJSON(path)
	if err != nil {
		return false, err
	}
	entries := map[string]map[string]json.RawMessage{}
	if current := top["projects"]; len(current) > 0 {
		if err := json.Unmarshal(current, &entries); err != nil {
			return false, fmt.Errorf("parse Claude project state %s: %w", path, err)
		}
	}
	changed := false
	for _, project := range nativeClaudeTrustPaths(projects) {
		entry := entries[project]
		if entry == nil {
			entry = map[string]json.RawMessage{}
		}
		for _, key := range nativeClaudeTrustKeysFor(external) {
			if string(entry[key]) == "true" {
				continue
			}
			entry[key] = json.RawMessage("true")
			changed = true
		}
		entries[project] = entry
	}
	if !changed {
		return false, nil
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		return false, fmt.Errorf("render Claude project state: %w", err)
	}
	top["projects"] = encoded
	return true, writeNativeClaudeJSON(path, top)
}

// nativeClaudeSeedChecks are the waits at which the seed is read back and repaired, since
// a live claude's write that straddles ours erases it silently (COI-3343).
var nativeClaudeSeedChecks = []time.Duration{150 * time.Millisecond, 350 * time.Millisecond, time.Second}

// nativeClaudeSeedSleep is where a test puts the other claude's write.
var nativeClaudeSeedSleep = time.Sleep

// nativeSeedResult is whether the first write had work, how many checks found the seed
// erased, and whether the last was clean.
type nativeSeedResult struct {
	Wrote   bool
	Repairs int
	Clean   bool
}

// ensureNativeClaudeTrust seeds, then reads back at each wait and repairs what it finds.
func ensureNativeClaudeTrust(configPath string, projects []string, external bool, checks []time.Duration) (nativeSeedResult, error) {
	result := nativeSeedResult{}
	wrote, err := seedNativeClaudeTrustChanged(configPath, projects, external)
	if err != nil {
		return result, err
	}
	result.Wrote, result.Clean = wrote, true
	for _, wait := range checks {
		nativeClaudeSeedSleep(wait)
		repaired, err := seedNativeClaudeTrustChanged(configPath, projects, external)
		if err != nil {
			return result, err
		}
		if repaired {
			result.Repairs++
		}
		result.Clean = !repaired
	}
	return result, nil
}

// seedNativeClaudeTokenOnboarding answers the first-run screens when a token is the
// login, as on a headless host where nobody can. Bypass acceptance stays unseeded.
func seedNativeClaudeTokenOnboarding(configPath string) error {
	if strings.TrimSpace(os.Getenv("CLAUDE_CODE_OAUTH_TOKEN")) == "" {
		return nil
	}
	return setNativeClaudeFlag(configPath, "hasCompletedOnboarding")
}

// setNativeClaudeFlag sets one top-level boolean in a Claude JSON file and
// leaves every other key as found. It is a no-op when the flag is already true.
func setNativeClaudeFlag(path, key string) error {
	path = nativeClaudeWritePath(path)
	top, err := readNativeClaudeJSON(path)
	if err != nil {
		return err
	}
	if string(top[key]) == "true" {
		return nil
	}
	top[key] = json.RawMessage("true")
	return writeNativeClaudeJSON(path, top)
}

// macOS resolves /var to /private/var, and the harness records whichever form
// it was launched with, so both spellings get seeded.
func nativeClaudeTrustPaths(projects []string) []string {
	seen := map[string]bool{}
	resolved := make([]string, 0, len(projects)*2)
	for _, project := range projects {
		if project == "" {
			continue
		}
		candidates := []string{project}
		if evaluated, err := filepath.EvalSymlinks(project); err == nil {
			candidates = append(candidates, evaluated)
		}
		for _, candidate := range candidates {
			if seen[candidate] {
				continue
			}
			seen[candidate] = true
			resolved = append(resolved, candidate)
		}
	}
	return resolved
}
