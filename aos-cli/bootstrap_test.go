package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

type fakeCommandRunner struct {
	commands    []string
	request     string
	requestPath string
	bundlesPath string
	composeErr  error
}

func (f *fakeCommandRunner) Run(_ context.Context, name string, args ...string) error {
	f.commands = append(f.commands, strings.Join(append([]string{name}, args...), " "))
	if name == "agent-compose" && len(args) >= 4 && args[0] == "roster" {
		out := args[2]
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		person := []byte(`{"roles":{"platform":{"supported_model_tiers":["frontier","commodity"]},"director":{"supported_model_tiers":["frontier"]}}}`)
		return os.WriteFile(filepath.Join(out, "person.json"), person, 0o644)
	}
	if name == "git" && len(args) >= 4 && args[0] == "clone" && args[1] == "--mirror" {
		return os.MkdirAll(args[3], 0o755)
	}
	if name == "git" && len(args) >= 4 && args[0] == "clone" && args[1] == "--no-hardlinks" {
		destination := args[3]
		if err := os.MkdirAll(destination, 0o755); err != nil {
			return err
		}
		return nil
	}
	if name == "agent-compose" && len(args) >= 4 && args[0] == "compose" {
		f.requestPath = args[1]
		f.bundlesPath = args[3]
		data, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		f.request = string(data)
		if f.composeErr != nil {
			return f.composeErr
		}
		out := args[3]
		bundle := filepath.Join(out, "0123456789abcdef")
		if err := os.MkdirAll(bundle, 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(bundle, "manifest.json"), []byte("{}\n"), 0o644)
	}
	if name == "agent-compose" && len(args) >= 8 && args[0] == "project" {
		target := args[7]
		if err := os.MkdirAll(filepath.Join(target, ".codex"), 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(target, ".codex", "AGENTS.md"), []byte("composed\n"), 0o644)
	}
	return nil
}

func TestComposeHomeSurfacesComposeFailureWithRoleCompatibilityTier(t *testing.T) {
	t.Parallel()
	runner := &fakeCommandRunner{
		composeErr: errors.New("compose failed"),
	}
	opts := bootstrapOptions{
		Role:            "director",
		Layout:          "goose",
		Delivery:        "native-skills",
		AgentHome:       t.TempDir(),
		AgentComposeBin: "agent-compose",
	}
	err := composeHome(context.Background(), opts, t.TempDir(), runner)
	if err == nil || !strings.Contains(err.Error(), "compose role director: compose failed") {
		t.Fatalf("compose error = %v", err)
	}
	if !strings.Contains(runner.request, `model-tier "frontier"`) {
		t.Fatalf("compose request omitted the role compatibility tier:\n%s", runner.request)
	}
	if strings.Contains(runner.request, "model-class") {
		t.Fatalf("compose request retained the deprecated model class:\n%s", runner.request)
	}
}

func TestLoadSubstrateRepos(t *testing.T) {
	t.Parallel()
	manifest := filepath.Join(t.TempDir(), "repos.txt")
	if err := os.WriteFile(manifest, []byte(`
# public references
coilyco/agentic-os
coilyco/ward
`), 0o644); err != nil {
		t.Fatal(err)
	}
	repos, err := loadSubstrateRepos(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 || repos[0].MirrorName() != "coilyco__agentic-os.git" {
		t.Fatalf("unexpected substrate repos: %+v", repos)
	}
}

func TestLoadSubstrateReposRejectsTraversalAndDuplicates(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		"../agentic-os\n",
		"coilyco/agentic-os\ncoilyco/agentic-os\n",
		"owner/name cache\n",
	} {
		manifest := filepath.Join(t.TempDir(), "repos.txt")
		if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := loadSubstrateRepos(manifest); err == nil {
			t.Fatalf("manifest %q passed validation", body)
		}
	}
}

func TestPrepareContainerHydratesSubstrateAndProjectsHome(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	manifest := filepath.Join(root, "repos.txt")
	seed := filepath.Join(root, "seed")
	cache := filepath.Join(root, "cache")
	substrate := filepath.Join(root, "substrate")
	home := filepath.Join(root, "home")
	t.Cleanup(func() {
		_ = filepath.WalkDir(substrate, func(path string, _ os.DirEntry, _ error) error {
			_ = os.Chmod(path, 0o755)
			return nil
		})
	})
	for _, ref := range []string{
		"coilyco/agentic-os",
		"coilyco/ward",
	} {
		parts := strings.Split(ref, "/")
		mirror := filepath.Join(seed, parts[0]+"__"+parts[1]+".git")
		if err := os.MkdirAll(mirror, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(
		manifest,
		[]byte("coilyco/agentic-os\ncoilyco/ward\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	runner := &fakeCommandRunner{}
	uid, gid := hostIdentity()
	spec, err := prepareContainer(context.Background(), bootstrapOptions{
		Role:              "platform",
		Layout:            "codex",
		Delivery:          "native-skills",
		Composed:          true,
		Workspace:         filepath.Join(root, "workspace"),
		UID:               uid,
		GID:               gid,
		Command:           []string{"codex", "exec", "task"},
		SubstrateManifest: manifest,
		SubstrateSeed:     seed,
		SubstrateCache:    cache,
		SubstrateRoot:     substrate,
		AgentHome:         home,
	}, runner)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(spec.Command, " ") != "codex exec task" {
		t.Fatalf("exec command = %q", spec.Command)
	}
	if _, err := os.Stat(filepath.Join(home, ".codex", "AGENTS.md")); err != nil {
		t.Fatalf("composed Codex HOME is absent: %v", err)
	}
	config, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if err != nil {
		t.Fatalf("Codex container defaults are absent: %v", err)
	}
	for _, want := range []string{
		`approval_policy = "never"`,
		`sandbox_mode = "danger-full-access"`,
		`[notice]`,
		`hide_rate_limit_model_nudge = true`,
		"[projects." + tomlBasicString(filepath.Join(root, "workspace")) + "]",
		`trust_level = "trusted"`,
	} {
		if !strings.Contains(string(config), want) {
			t.Errorf("Codex config missing %q:\n%s", want, config)
		}
	}
	for _, retired := range []string{
		"model = ",
		"model_reasoning_effort = ",
		"model_verbosity = ",
	} {
		if strings.Contains(string(config), retired) {
			t.Errorf("Codex config retained %q:\n%s", retired, config)
		}
	}
	for _, path := range []string{
		filepath.Join(substrate, "coilyco", "agentic-os"),
		filepath.Join(substrate, "coilyco", "ward"),
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o222 != 0 {
			t.Fatalf("substrate path remained writable: %s %o", path, info.Mode().Perm())
		}
	}
	provider := filepath.Join(substrate, "coilyco", "agentic-os")
	for _, want := range []string{
		`role "platform"`,
		`delivery "native-skills"`,
		`model-tier "frontier"`,
		`source "aos" root="." required=#true`,
	} {
		if !strings.Contains(runner.request, want) {
			t.Errorf("compose request missing %q:\n%s", want, runner.request)
		}
	}
	if strings.Contains(runner.request, "model-class") {
		t.Errorf("compose request retained the deprecated model class:\n%s", runner.request)
	}
	if got := filepath.Dir(runner.requestPath); got != provider {
		t.Errorf("compose request directory = %q, want provider %q", got, provider)
	}
	entries, err := os.ReadDir(provider)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".aos-compose-") && strings.HasSuffix(entry.Name(), ".kdl") {
			t.Errorf("compose request was not removed: %s", entry.Name())
		}
	}
	if got := filepath.Dir(runner.bundlesPath); got != aosTempPath("bundles") {
		t.Errorf("bundle directory = %q, want %q", got, aosTempPath("bundles"))
	}
	if !environmentContains(spec.Environment, "HOME="+home) {
		t.Fatalf("exec environment omitted HOME: %v", spec.Environment)
	}
	joined := strings.Join(runner.commands, "\n")
	for _, want := range []string{
		"agent-compose compose",
		"agent-compose verify",
		"agent-compose project",
		"--scope home",
		"no-push://substrate",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("bootstrap commands omitted %q:\n%s", want, joined)
		}
	}
	for _, command := range runner.commands {
		if strings.HasPrefix(command, "ward ") || command == "ward" {
			t.Fatalf("Ward command leaked into container bootstrap:\n%s", joined)
		}
	}
}

func TestStageHarnessDefaultsEscapesCodexWorkspaceAndIgnoresOtherLayouts(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	workspace := `/workspace/repo\"quoted`
	if err := stageHarnessDefaults("platform", "codex", home, workspace); err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`hide_rate_limit_model_nudge = true`,
		`[projects."/workspace/repo\\\"quoted"]`,
	} {
		if !strings.Contains(string(config), want) {
			t.Errorf("Codex config missing %q:\n%s", want, config)
		}
	}
	for _, retired := range []string{
		`model = "`,
		`model_reasoning_effort = "`,
		`model_verbosity = "`,
	} {
		if strings.Contains(string(config), retired) {
			t.Errorf("Codex config retained %q:\n%s", retired, config)
		}
	}

	otherHome := t.TempDir()
	if err := stageHarnessDefaults("platform", "claude", otherHome, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(otherHome, ".codex", "config.toml")); !os.IsNotExist(err) {
		t.Fatalf("non-Codex layout received Codex defaults: %v", err)
	}
}

func TestPrepareContainerWithoutSubstrateStillMaterializesProvider(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	manifest := filepath.Join(root, "repos.txt")
	seed := filepath.Join(root, "seed")
	for _, name := range []string{"agentic-os", "ward"} {
		if err := os.MkdirAll(
			filepath.Join(seed, "coilyco__"+name+".git"),
			0o755,
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(
		manifest,
		[]byte("coilyco/agentic-os\ncoilyco/ward\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	runner := &fakeCommandRunner{}
	uid, gid := hostIdentity()
	_, err := prepareContainer(context.Background(), bootstrapOptions{
		Role:              "director",
		Layout:            "codex",
		Delivery:          "compiled",
		Composed:          true,
		Workspace:         filepath.Join(root, "workspace"),
		UID:               uid,
		GID:               gid,
		Command:           []string{"codex"},
		NoSubstrate:       true,
		SubstrateManifest: manifest,
		SubstrateSeed:     seed,
		SubstrateCache:    filepath.Join(root, "cache"),
		SubstrateRoot:     filepath.Join(root, "substrate"),
		AgentHome:         filepath.Join(root, "home"),
	}, runner)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(runner.commands, "\n")
	if strings.Contains(joined, "coilyco__ward.git") {
		t.Fatalf("--no-substrate materialized Ward:\n%s", joined)
	}
	if !strings.Contains(joined, "coilyco__agentic-os.git") {
		t.Fatalf("--no-substrate omitted the required provider:\n%s", joined)
	}
}

func TestFindSingleBundleFailsClosed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if _, err := findSingleBundle(root); err == nil {
		t.Fatal("empty bundle cache passed")
	}
	for _, name := range []string{"one", "two"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "manifest.json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := findSingleBundle(root); err == nil {
		t.Fatal("ambiguous bundle cache passed")
	}
}

func environmentContains(environment []string, want string) bool {
	for _, value := range environment {
		if value == want {
			return true
		}
	}
	return false
}

// refuseChownOnReadOnly mimics the Docker Desktop bind mount. Its
// users stay serial because they swap a package variable.
func refuseChownOnReadOnly(t *testing.T) {
	t.Helper()
	original := chownEntry
	t.Cleanup(func() { chownEntry = original })
	chownEntry = func(path string, symlink bool, uid, gid int) error {
		if info, err := os.Lstat(path); err == nil && !symlink && info.Mode().Perm()&0o222 == 0 {
			return &os.PathError{Op: "chown", Path: path, Err: syscall.EPERM}
		}
		return original(path, symlink, uid, gid)
	}
}

func TestPrepareContainerLaunchesWithReadOnlyFileInStagedHome(t *testing.T) {
	refuseChownOnReadOnly(t)
	root := t.TempDir()
	home := filepath.Join(root, "home")
	jobs := filepath.Join(home, ".claude", "jobs")
	if err := os.MkdirAll(jobs, 0o755); err != nil {
		t.Fatal(err)
	}
	readOnly := filepath.Join(jobs, "state.json")
	if err := os.WriteFile(readOnly, []byte("{}"), 0o444); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "repos.txt")
	seed := filepath.Join(root, "seed")
	if err := os.MkdirAll(filepath.Join(seed, "coilyco__agentic-os.git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte("coilyco/agentic-os\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	uid, gid := hostIdentity()
	spec, err := prepareContainer(context.Background(), bootstrapOptions{
		Role:              "director",
		Layout:            "codex",
		Delivery:          "compiled",
		Composed:          true,
		Workspace:         filepath.Join(root, "workspace"),
		UID:               uid,
		GID:               gid,
		Command:           []string{"codex"},
		NoSubstrate:       true,
		SubstrateManifest: manifest,
		SubstrateSeed:     seed,
		SubstrateCache:    filepath.Join(root, "cache"),
		SubstrateRoot:     filepath.Join(root, "substrate"),
		AgentHome:         home,
	}, &fakeCommandRunner{})
	if err != nil {
		t.Fatalf("a read-only file in the staged home aborted the launch: %v", err)
	}
	if strings.Join(spec.Command, " ") != "codex" {
		t.Fatalf("exec command = %q", spec.Command)
	}
}

func TestChownTreeStillFailsOnNonPermissionErrors(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	original := chownEntry
	t.Cleanup(func() { chownEntry = original })
	boom := errors.New("input/output error")
	chownEntry = func(string, bool, int, int) error { return boom }
	if err := chownTree(root, 0, 0); !errors.Is(err, boom) {
		t.Fatalf("chownTree swallowed a non-permission error: %v", err)
	}
}

func TestStageHarnessDefaultsSeedsClaudeFirstRunState(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	workspace := "/workspace/repo"
	writeTestClaudeConfig(t, filepath.Join(home, ".claude.json"), map[string]any{
		"mcpServers": map[string]any{"kept": map[string]any{"type": "stdio"}},
	})
	if err := stageHarnessDefaults("platform", "claude", home, workspace); err != nil {
		t.Fatal(err)
	}
	config := readTestClaudeConfig(t, nativeClaudeConfigPath(home))
	if config["hasCompletedOnboarding"] != true {
		t.Errorf("onboarding not seeded: %v", config)
	}
	if _, ok := config["mcpServers"].(map[string]any)["kept"]; !ok {
		t.Errorf("existing MCP registry dropped: %v", config)
	}
	project := config["projects"].(map[string]any)[workspace].(map[string]any)
	for _, key := range nativeClaudeTrustKeys {
		if project[key] != true {
			t.Errorf("workspace trust key %s not seeded: %v", key, project)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("bypass acceptance seeded without authorization: %v", err)
	}
	if err := stageHarnessDefaults("platform", "claude", t.TempDir(), " "); err == nil {
		t.Fatal("empty workspace accepted")
	}
}

func TestWithContainerGuardShimsLeadsPATHOnlyWhenTheDirectoryExists(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "claude-env.sh"), []byte("x\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("CLAUDE_ENV_FILE", "")
	got := withContainerGuardShims(dir, map[string]string{"HOME": "/h"})
	if got["PATH"] != dir+":/usr/bin:/bin" {
		t.Fatalf("PATH = %q", got["PATH"])
	}
	if got["CLAUDE_ENV_FILE"] != filepath.Join(dir, "claude-env.sh") {
		t.Fatalf("CLAUDE_ENV_FILE = %q", got["CLAUDE_ENV_FILE"])
	}
	none := withContainerGuardShims(filepath.Join(dir, "absent"), map[string]string{"HOME": "/h"})
	if _, ok := none["PATH"]; ok || len(none) != 1 {
		t.Fatalf("an image with no shim directory changed the environment: %v", none)
	}
}
