package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/goccy/go-yaml"
)

const harnessLaunchProfilesRelativePath = ".agents/harness-launch-profiles.yaml"

var compiledHarnessLaunchProfilesBase64 string

var errHarnessLaunchProfilesMissing = errors.New("harness launch profiles missing")

type harnessLaunchProfileDocument struct {
	Roles         map[string]harnessLaunchRole `yaml:"roles"`
	Permissions   map[string]string            `yaml:"permissions"`
	DefaultAgents map[string]string            `yaml:"-"`
}

type harnessLaunchRole struct {
	Agent     string                         `yaml:"agent"`
	Harnesses map[string]harnessModelProfile `yaml:"harnesses"`
}

func loadHarnessLaunchProfiles(data []byte) (harnessLaunchProfileDocument, error) {
	var document harnessLaunchProfileDocument
	if err := yaml.UnmarshalWithOptions(data, &document, yaml.Strict()); err != nil {
		return harnessLaunchProfileDocument{}, fmt.Errorf("decode harness launch profiles: %w", err)
	}
	if len(document.Roles) == 0 {
		return harnessLaunchProfileDocument{}, fmt.Errorf("harness launch profile roles are empty")
	}
	if err := validateHarnessPermissions(document.Permissions); err != nil {
		return harnessLaunchProfileDocument{}, err
	}
	document.DefaultAgents = make(map[string]string, len(document.Roles))
	for role, profile := range document.Roles {
		if !safeRoleSlug(role) {
			return harnessLaunchProfileDocument{}, fmt.Errorf(
				"harness launch profile registry has unsafe role %q",
				role,
			)
		}
		agent := strings.TrimSpace(profile.Agent)
		if !isSupportedHarness(agent) {
			return harnessLaunchProfileDocument{}, fmt.Errorf(
				"harness launch profile role %s has unsupported agent %q",
				role,
				profile.Agent,
			)
		}
		harnesses := make(map[string]harnessModelProfile, len(profile.Harnesses))
		for harness, model := range profile.Harnesses {
			validated, err := validateHarnessModelProfile(role, harness, model)
			if err != nil {
				return harnessLaunchProfileDocument{}, err
			}
			harnesses[harness] = validated
		}
		document.Roles[role] = harnessLaunchRole{Agent: agent, Harnesses: harnesses}
		document.DefaultAgents[role] = agent
	}
	return document, nil
}

type harnessLaunchProfilesSource struct {
	label string
	data  []byte
}

func loadConfiguredHarnessLaunchProfiles() (harnessLaunchProfileDocument, error) {
	source, err := resolveHarnessLaunchProfilesSource()
	if err != nil {
		return harnessLaunchProfileDocument{}, err
	}
	document, err := loadHarnessLaunchProfiles(source.data)
	if err != nil {
		return harnessLaunchProfileDocument{}, fmt.Errorf("load %s: %w", source.label, err)
	}
	return document, nil
}

func resolveHarnessLaunchProfilesSource() (harnessLaunchProfilesSource, error) {
	if path := strings.TrimSpace(os.Getenv("AOS_HARNESS_LAUNCH_PROFILES")); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return harnessLaunchProfilesSource{}, fmt.Errorf("read %s: %w", path, err)
		}
		return harnessLaunchProfilesSource{label: path, data: data}, nil
	}
	for _, path := range harnessLaunchProfileCandidatePaths() {
		data, err := os.ReadFile(path)
		if err == nil {
			return harnessLaunchProfilesSource{label: path, data: data}, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return harnessLaunchProfilesSource{}, fmt.Errorf("read %s: %w", path, err)
		}
	}
	if strings.TrimSpace(compiledHarnessLaunchProfilesBase64) != "" {
		data, err := base64.StdEncoding.DecodeString(compiledHarnessLaunchProfilesBase64)
		if err != nil {
			return harnessLaunchProfilesSource{}, fmt.Errorf("decode compiled harness launch profiles: %w", err)
		}
		return harnessLaunchProfilesSource{label: "compiled harness launch profiles", data: data}, nil
	}
	return harnessLaunchProfilesSource{}, fmt.Errorf(
		"%w: AOS could not find %s from the working directory or executable path",
		errHarnessLaunchProfilesMissing,
		harnessLaunchProfilesRelativePath,
	)
}

func harnessLaunchProfileCandidatePaths() []string {
	var starts []string
	if cwd, err := os.Getwd(); err == nil {
		starts = append(starts, cwd)
	}
	if executable, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(executable))
	}
	var paths []string
	seen := make(map[string]bool)
	for _, start := range starts {
		start, err := filepath.Abs(start)
		if err != nil {
			continue
		}
		for {
			path := filepath.Join(start, harnessLaunchProfilesRelativePath)
			if !seen[path] {
				seen[path] = true
				paths = append(paths, path)
			}
			parent := filepath.Dir(start)
			if parent == start {
				break
			}
			start = parent
		}
	}
	return paths
}

// runLaunchAgent prints the agent a role launches on. The shell asks rather than
// parsing the profiles itself, so this file stays the one loader. See docs/aterm.md.
func runLaunchAgent(_ context.Context, cmd *cli.Command) error {
	role := strings.TrimSpace(cmd.Args().First())
	if role == "" {
		return fmt.Errorf("_launch-agent needs a role")
	}
	if err := refuseUnattendedCrossRoleLaunch(role); err != nil {
		return err
	}
	agent, err := standaloneDefaultAgentForRole(role)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(cmd.Root().Writer, agent)
	return err
}

// exitCrossRoleLaunch is what treehouse reads back to stop a launch rather than fall
// back to its own default, so the number is shared with aterm/exit.go.
const exitCrossRoleLaunch = 10

// launchAuthorizedEnv is set by treehouse once the daemon allowed this launch, kept equal
// to launchAuthorizedEnv in aterm/daemon_launch_gate.go.
const launchAuthorizedEnv = "AOS_LAUNCH_AUTHORIZED"

// directorRole launches any role, attended or not (COI-6487).
const directorRole = "prod-director"

// refuseUnattendedCrossRoleLaunch: a headless seat launches its own role only (COI-1123),
// but a prod-director or a daemon-allowed role passes (COI-6487).
func refuseUnattendedCrossRoleLaunch(role string) error {
	caller := strings.TrimSpace(os.Getenv("AGENT_GIT_ATTRIBUTION_ROLE"))
	if caller == "" || caller == role || caller == directorRole || os.Getenv(atermSessionOriginEnv) != "headless" {
		return nil
	}
	if os.Getenv(launchAuthorizedEnv) == role {
		return nil
	}
	return cli.Exit(fmt.Sprintf(
		"a %s seat running unattended cannot launch a %s seat. Open it as %s, or ask a human to launch it",
		caller, role, caller), exitCrossRoleLaunch)
}

const launchProfilesFormat = "aos.launch-profiles.v1"

type listedLaunchSetting struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

type listedLaunchProfiles struct {
	Format string                                    `json:"format"`
	Roles  map[string]map[string]listedLaunchSetting `json:"roles"`
}

// runLaunchProfiles prints each role's pinned model and effort per harness, for
// treehouse's roster. This file stays the one loader. See docs/aterm.md.
func runLaunchProfiles(_ context.Context, cmd *cli.Command) error {
	// A seat reads its profiles from inside its session shadow, which holds none
	// above it, so the caller's directory must not answer here.
	if err := os.Chdir(string(filepath.Separator)); err != nil {
		return fmt.Errorf("leave the caller's directory: %w", err)
	}
	document, err := loadConfiguredHarnessLaunchProfiles()
	// A launch with no profiles pins nothing, which is an empty listing.
	if err != nil && !errors.Is(err, errHarnessLaunchProfilesMissing) {
		return err
	}
	listed := listedLaunchProfiles{
		Format: launchProfilesFormat,
		Roles:  make(map[string]map[string]listedLaunchSetting, len(document.Roles)),
	}
	for role, profile := range document.Roles {
		harnesses := make(map[string]listedLaunchSetting, len(profile.Harnesses))
		for harness, pinned := range profile.Harnesses {
			harnesses[harness] = listedLaunchSetting{Model: pinned.Model, Effort: pinned.Effort}
		}
		listed.Roles[role] = harnesses
	}
	return json.NewEncoder(cmd.Root().Writer).Encode(listed)
}

func standaloneDefaultAgentForRole(role string) (string, error) {
	if !safeRoleSlug(role) {
		return "", fmt.Errorf("AOS has no default agent for unsafe role %q", role)
	}
	document, err := loadConfiguredHarnessLaunchProfiles()
	if err != nil {
		return "", err
	}
	agent, ok := document.DefaultAgents[role]
	if !ok {
		return "", fmt.Errorf("AOS has no default agent for role %s; add --agent", role)
	}
	return agent, nil
}
