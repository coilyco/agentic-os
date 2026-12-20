package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
)

// Goose half of the launch identity: the seat name and the role's denied tools.
// docs/native-harness-config.md

// gooseNameApplies is false where --name does not mean a new session: a verb that
// starts none, a resume, and a caller who already named or addressed one.
func gooseNameApplies(args []string) bool {
	if len(args) > 0 && !gooseSessionVerbs[args[0]] {
		return false
	}
	for _, flag := range []string{"--resume", "-r", "--name", "-n", "--session-id"} {
		if nativeSpecArgsCarry(args, flag) {
			return false
		}
	}
	return true
}

// gooseIdentityArgs adds the seat name to the scope flags and writes the denied tools.
func gooseIdentityArgs(spec nativeLaunchSpec, scope, args []string, stderr io.Writer) ([]string, error) {
	if spec.SeatName != "" && gooseNameApplies(args) {
		scope = append(scope, "--name", spec.SeatName)
	}
	names, skipped := gooseNeverAllowNames(spec.DeniedTools)
	if len(spec.DeniedTools) == 0 {
		return scope, nil
	}
	written, err := writeGooseNeverAllow(spec, names, stderr)
	if err != nil || !written {
		return scope, err
	}
	// Goose reads never_allow only past its mode check, and auto is its default.
	fmt.Fprintf(stderr, "aos: goose: %d denied tools in permission.yaml, %d without an exact goose name left out. "+
		"Goose enforces them only when GOOSE_MODE is approve or smart_approve, never in auto\n", len(names), skipped)
	return scope, nil
}

// gooseNeverAllowNames maps Claude-spelled denied tools to goose's exact names.
// A whole server or a pattern has none, so it is counted and left out.
func gooseNeverAllowNames(denied []string) ([]string, int) {
	var names []string
	skipped := 0
	for _, tool := range denied {
		name := tool
		if rest, isMCP := strings.CutPrefix(tool, "mcp__"); isMCP {
			server, leaf, ok := strings.Cut(rest, "__")
			if !ok || server == "" || leaf == "" {
				skipped++
				continue
			}
			name = server + "__" + leaf
		}
		if strings.TrimSpace(name) == "" || strings.ContainsAny(name, "()*") {
			skipped++
			continue
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, skipped
}

// writeGooseNeverAllow merges names into the seat's own permission.yaml and says
// whether it wrote. docs/native-goose-identity.md has why it never writes through.
func writeGooseNeverAllow(spec nativeLaunchSpec, names []string, stderr io.Writer) (bool, error) {
	if len(names) == 0 {
		return false, nil
	}
	skip := func(reason string) (bool, error) {
		fmt.Fprintf(stderr, "aos: goose: denied tools not written, %s\n", reason)
		return false, nil
	}
	if strings.TrimSpace(spec.RuntimeHome) == "" {
		return skip("the seat has no runtime home of its own")
	}
	if os.Getenv("GOOSE_PATH_ROOT") != "" {
		return skip("GOOSE_PATH_ROOT moves goose's config directory")
	}
	if samePath(spec.RuntimeHome, os.Getenv(nativeCanonicalHomeEnv)) {
		return skip("the runtime home is the host's own")
	}
	home, err := filepath.Abs(spec.RuntimeHome)
	if err != nil {
		return false, err
	}
	configDir := filepath.Join(home, ".config", "goose")
	if !gooseConfigDirIsInside(home, configDir) {
		return skip("the goose config directory resolves outside the runtime home")
	}
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return false, fmt.Errorf("create goose config %s: %w", configDir, err)
	}
	path := filepath.Join(configDir, "permission.yaml")
	document := map[string]any{}
	if raw, err := os.ReadFile(path); err == nil {
		if err := yaml.Unmarshal(raw, &document); err != nil {
			return false, fmt.Errorf("parse goose permissions %s: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return false, fmt.Errorf("read goose permissions %s: %w", path, err)
	}
	if document == nil {
		document = map[string]any{}
	}
	user, _ := document["user"].(map[string]any)
	if user == nil {
		user = map[string]any{}
	}
	// Goose refuses a block missing any of the three lists.
	for _, level := range []string{"always_allow", "ask_before", "never_allow"} {
		if _, ok := user[level].([]any); !ok {
			user[level] = []any{}
		}
	}
	denied, _ := user["never_allow"].([]any)
	for _, name := range names {
		if !slices.Contains(denied, any(name)) {
			denied = append(denied, name)
		}
	}
	user["never_allow"] = denied
	document["user"] = user
	payload, err := yaml.Marshal(document)
	if err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(configDir, ".permission-*.yaml")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	return true, os.Rename(tmp.Name(), path)
}

// gooseConfigDirIsInside is false when the deepest part of configDir that exists
// resolves outside home, which a link to the host's config would.
func gooseConfigDirIsInside(home, configDir string) bool {
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return false
	}
	probe := configDir
	for {
		if resolved, err := filepath.EvalSymlinks(probe); err == nil {
			return resolved == realHome || strings.HasPrefix(resolved, realHome+string(filepath.Separator))
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return false
		}
		probe = parent
	}
}
