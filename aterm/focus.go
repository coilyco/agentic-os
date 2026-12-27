package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/urfave/cli/v3"
)

// plistIdentifier and runningIdentifier read a bundle id out of an Info.plist
// and out of `lsappinfo list`, so neither needs a macOS API to be tested.
var (
	plistIdentifier   = regexp.MustCompile(`<key>CFBundleIdentifier</key>\s*<string>([^<]+)</string>`)
	runningIdentifier = regexp.MustCompile(`bundleID="([^"]+)"`)
)

func newFocusCommand(deps commandDeps) *cli.Command {
	return &cli.Command{
		Name:      "focus",
		Usage:     "bring a running role bundle forward, and refuse when it is not running",
		ArgsUsage: "<role>",
		Description: "Takes the role slug every other verb takes. All role bundles run as kitty, so the\n" +
			"bundle id is what tells them apart, and focus resolves the slug to it. It brings the bundle\n" +
			"forward through LaunchServices (`open -b`), which launches a bundle that is not running, so\n" +
			"focus checks first and exits non-zero instead. An unknown role names the installed and\n" +
			"running sets. macOS only.",
		Flags: []cli.Flag{
			&cli.StringSliceFlag{
				Name:  "dir",
				Usage: "directory holding the bundles (repeatable, default Desktop and ~/Applications)",
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 1 {
				return withExit(exitUsage, fmt.Errorf("treehouse focus needs one role. `treehouse --list` names them"))
			}
			return runFocus(ctx, deps, cmd.Root().Writer, runtime.GOOS,
				focusDirs(cmd.StringSlice("dir")), cmd.Args().First())
		},
	}
}

func focusDirs(given []string) []string {
	if len(given) > 0 {
		return given
	}
	dirs := []string{defaultBundleDir()}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return dirs
}

func runFocus(ctx context.Context, deps commandDeps, out interface{ Write([]byte) (int, error) }, goos string, dirs []string, role string) error {
	if goos != "darwin" {
		return withExit(exitUsage, fmt.Errorf("focus drives macOS LaunchServices, and this host is %s", goos))
	}
	role = strings.TrimSpace(role)
	if !safeRoleSlug(role) {
		return withExit(exitUsage, fmt.Errorf("%q is not a role slug. `treehouse --list` names them", role))
	}
	installed := installedRoles(dirs)
	running, err := runningRoles(ctx, deps)
	if err != nil {
		return err
	}
	if !installed[role] {
		return withExit(exitUsage, fmt.Errorf("no bundle for role %q. installed: %s. running: %s",
			role, roleList(installed), roleList(running)))
	}
	if !running[role] {
		return withExit(exitFailure, fmt.Errorf("the %s bundle is installed and not running, so focus does not launch it. running: %s",
			role, roleList(running)))
	}
	if err := deps.run(ctx, "open", "-b", bundleIdentifierPrefix+"."+role); err != nil {
		return withExit(exitFailure, fmt.Errorf("open -b for %s: %w", role, err))
	}
	_, err = fmt.Fprintf(out, "focused %s\n", role)
	return err
}

// installedRoles reads each bundle's own identifier, so a renamed .app still
// resolves and a directory of other apps contributes nothing.
func installedRoles(dirs []string) map[string]bool {
	found := map[string]bool{}
	for _, dir := range dirs {
		plists, _ := filepath.Glob(filepath.Join(dir, "*.app", "Contents", "Info.plist"))
		for _, path := range plists {
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			match := plistIdentifier.FindSubmatch(raw)
			if match == nil {
				continue
			}
			if role, ok := roleFromIdentifier(string(match[1])); ok {
				found[role] = true
			}
		}
	}
	return found
}

func runningRoles(ctx context.Context, deps commandDeps) (map[string]bool, error) {
	raw, err := deps.output(ctx, "lsappinfo", "list")
	if err != nil {
		return nil, withExit(exitFailure, fmt.Errorf("lsappinfo list: %w", err))
	}
	found := map[string]bool{}
	for _, match := range runningIdentifier.FindAllStringSubmatch(string(raw), -1) {
		if role, ok := roleFromIdentifier(match[1]); ok {
			found[role] = true
		}
	}
	return found, nil
}

func roleFromIdentifier(identifier string) (string, bool) {
	role, ok := strings.CutPrefix(identifier, bundleIdentifierPrefix+".")
	return role, ok && safeRoleSlug(role)
}

func roleList(set map[string]bool) string {
	if len(set) == 0 {
		return "none"
	}
	roles := make([]string, 0, len(set))
	for role := range set {
		roles = append(roles, role)
	}
	sort.Strings(roles)
	return strings.Join(roles, ", ")
}
