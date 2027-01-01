package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/coilyco/agentic-os/aos-cli/roles"
)

// fakeSpecComposer puts an agent-compose on PATH that writes the given spec for
// `launch --spec-out` and serves the claude-ui snapshot fixture.
func fakeSpecComposer(t *testing.T, spec nativeLaunchSpec) {
	t.Helper()
	// The shipped connector grant would turn every Claude launch into an allowlisted
	// one. A test that wants a grant sets its own after this call.
	useConnectors(t, nil)
	if runtime.GOOS == "windows" {
		t.Skip("the fake composer is a shell script")
	}
	bin := t.TempDir()
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "spec.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	snapshot, err := filepath.Abs(filepath.Join("testdata", "claude-ui", "snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = launch ] && [ \"$2\" = --spec-out ]; then cp '" + filepath.Join(bin, "spec.json") + "' \"$3\"; exit 0; fi\n" +
		"if [ \"$1\" = catalog ] && [ \"$2\" = snapshot ]; then cat '" + snapshot + "'; exit 0; fi\n" +
		"exit 9\n"
	if err := os.WriteFile(filepath.Join(bin, "agent-compose"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// An empty inventory of its own, so the host's is never read and the launch
	// is scoped rather than refused. A test replaces it to exercise selection.
	inventoryHome := t.TempDir()
	if err := os.MkdirAll(filepath.Join(inventoryHome, ".mcporter"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inventoryHome, ".mcporter", "mcporter.json"), []byte(`{"mcpServers":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(nativeCanonicalHomeEnv, inventoryHome)
	for _, name := range []string{"HOME", "USERPROFILE", "CODEX_HOME", "XDG_CONFIG_HOME", "CLAUDE_CONFIG_DIR",
		"AGENT_COMPOSE_LAUNCH", "AGENT_COMPOSE_SESSION_BUNDLE", "AGENT_COMPOSE_MODEL_TIER"} {
		t.Setenv(name, os.Getenv(name))
	}
}

func specFixture(t *testing.T, harness string) nativeLaunchSpec {
	t.Helper()
	// Keeps memory out of launch tests about something else. The memory tests reset it.
	roleListAutoMemory(t, "eng-platform", true)
	home, bundle := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bundle, "manifest.json"), []byte(`{"role":"eng-platform"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return nativeLaunchSpec{
		Format:      nativeLaunchSpecFormat,
		Role:        "platform",
		Harness:     harness,
		SeatName:    "Beetle-Ox-ab12",
		BundleDir:   bundle,
		RuntimeHome: home,
		EnvSet:      map[string]string{"AGENT_COMPOSE_LAUNCH": "1", "AGENT_COMPOSE_SESSION_BUNDLE": bundle},
		EnvUnset:    []string{"AGENT_COMPOSE_MODEL_TIER"},
	}
}

func TestSpecLaunchBuildsTheClaudeCommandAndEnvironment(t *testing.T) {
	spec := specFixture(t, "claude")
	fakeSpecComposer(t, spec)
	t.Setenv("AGENT_COMPOSE_MODEL_TIER", "frontier")

	got, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "claude", "--model", "opus"})
	if err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(spec.RuntimeHome, ".claude", "settings.eng-platform.json")
	if len(got) < 4 || got[1] != "--strict-mcp-config" || got[2] != "--mcp-config" {
		t.Fatalf("a claude spec launch leads with its MCP scope, got %q", got)
	}
	got = append(got[:1], got[4:]...)
	want := []string{"claude", "--name", "Beetle-Ox-ab12", "--settings", settings, "--model", "opus"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("argv\n got %q\nwant %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(spec.RuntimeHome, ".claude", "themes", "aos-eng-platform.json")); err != nil {
		t.Errorf("theme not installed where CLAUDE_CONFIG_DIR points: %v", err)
	}
	for name, value := range map[string]string{
		"HOME":                 spec.RuntimeHome,
		"CLAUDE_CONFIG_DIR":    filepath.Join(spec.RuntimeHome, ".claude"),
		"XDG_CONFIG_HOME":      filepath.Join(spec.RuntimeHome, ".config"),
		"AGENT_COMPOSE_LAUNCH": "1",
	} {
		if got := os.Getenv(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	if _, set := os.LookupEnv("AGENT_COMPOSE_MODEL_TIER"); set {
		t.Error("env_unset must remove the selector")
	}
}

func TestSpecLaunchLeavesCodexIdentityAndKeepsCallerFlags(t *testing.T) {
	spec := specFixture(t, "codex")
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "codex", "--config", "x=1"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"codex", "--config", "x=1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("argv %q, want %q", got, want)
	}
	if got := os.Getenv("CODEX_HOME"); got != filepath.Join(spec.RuntimeHome, ".codex") {
		t.Errorf("CODEX_HOME = %q", got)
	}
}

func TestSpecLaunchLetsTheCallerSettingsWin(t *testing.T) {
	spec := specFixture(t, "claude")
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "claude", "--settings=/mine.json"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(strings.Join(got, " "), "--settings") != 1 {
		t.Fatalf("a caller --settings must suppress aos's, got %q", got)
	}
}

func TestSpecLaunchRefusesWhatIsNotAnAgentComposeLaunch(t *testing.T) {
	if _, err := resolveSpecLaunch(context.Background(), []string{"claude"}); err == nil {
		t.Error("a bare harness command must be refused in spec mode")
	}
	spec := specFixture(t, "codex")
	fakeSpecComposer(t, spec)
	if _, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "claude"}); err == nil {
		t.Error("a spec for another harness must be refused")
	}
}

func writeMCPInventory(t *testing.T, body string) string {
	t.Helper()
	home := os.Getenv(nativeCanonicalHomeEnv)
	if err := os.MkdirAll(filepath.Join(home, ".mcporter"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".mcporter", "mcporter.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return home
}

const scopedInventory = `{"mcpServers":{
 "shared":{"command":"${HOME}/bin/shared"},
 "mine":{"url":"https://x.invalid/${HOME}","x-aos":{"seat_profile":"eng-platform"}},
 "theirs":{"command":"t","x-aos":{"seat_profile":"scientist"}}}}`

func TestSpecLaunchScopesClaudeMCPToTheRole(t *testing.T) {
	spec := specFixture(t, "claude")
	fakeSpecComposer(t, spec)
	home := writeMCPInventory(t, scopedInventory)
	got, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) < 4 || got[1] != "--strict-mcp-config" || got[2] != "--mcp-config" {
		t.Fatalf("claude argv must lead with the scoped MCP config, got %q", got)
	}
	raw, err := os.ReadFile(got[3])
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Servers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if _, ok := config.Servers["theirs"]; ok || len(config.Servers) != 2 {
		t.Errorf("want shared and mine only, got %v", config.Servers)
	}
	if cmd := config.Servers["shared"]["command"]; cmd != filepath.Join(home, "bin", "shared") {
		t.Errorf("${HOME} must expand against the inventory home, got %v", cmd)
	}
}

const codexHostConfig = `model = "x"

# BEGIN AOS-managed MCP servers
# Generated by AOS from the canonical mcporter inventory.

[mcp_servers."mine"]
url = "https://x.invalid/mine"

[mcp_servers."shared"]
command = "shared"

[mcp_servers."theirs"]
command = "t"

[mcp_servers."theirs".env]
K = "v"

# END AOS-managed MCP servers

[mcp_servers."handmade"]
command = "h"
`

// stageSessionCodexHome gives the runtime home the shape a shadow gives it: a real
// .codex directory whose config.toml links the host's file.
func stageSessionCodexHome(t *testing.T, spec nativeLaunchSpec) string {
	t.Helper()
	host := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(host, []byte(codexHostConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(spec.RuntimeHome, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(host, filepath.Join(spec.RuntimeHome, ".codex", "config.toml")); err != nil {
		t.Fatal(err)
	}
	return host
}

func TestSpecLaunchScopesCodexConfigInTheSessionHome(t *testing.T) {
	spec := specFixture(t, "codex")
	fakeSpecComposer(t, spec)
	writeMCPInventory(t, scopedInventory)
	host := stageSessionCodexHome(t, spec)
	got, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"codex"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("argv %q, want %q: the scope lives in the config, not in flags", got, want)
	}
	session := filepath.Join(spec.RuntimeHome, ".codex", "config.toml")
	if info, err := os.Lstat(session); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("the session config must be its own file, not the host link: %v %v", info, err)
	}
	raw, err := os.ReadFile(session)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`[mcp_servers."mine"]`, `[mcp_servers."shared"]`, `[mcp_servers."handmade"]`,
		`model = "x"`, aosMCPBlockBegin, aosMCPBlockEnd} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("session config lost %q:\n%s", want, raw)
		}
	}
	if strings.Contains(string(raw), "theirs") {
		t.Errorf("another role's server, or its subtable, is still in the session config:\n%s", raw)
	}
	if hostRaw, err := os.ReadFile(host); err != nil || string(hostRaw) != codexHostConfig {
		t.Errorf("the host file changed: %v\n%s", err, hostRaw)
	}
}

func TestSpecLaunchFallsBackToFlagsWhenCodexHomeIsTheHosts(t *testing.T) {
	spec := specFixture(t, "codex")
	fakeSpecComposer(t, spec)
	writeMCPInventory(t, scopedInventory)
	hostDir := t.TempDir()
	host := filepath.Join(hostDir, "config.toml")
	if err := os.WriteFile(host, []byte(codexHostConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(hostDir, filepath.Join(spec.RuntimeHome, ".codex")); err != nil {
		t.Fatal(err)
	}
	got, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"codex", "-c", "mcp_servers.theirs.enabled=false"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("argv %q, want %q", got, want)
	}
	if hostRaw, err := os.ReadFile(host); err != nil || string(hostRaw) != codexHostConfig {
		t.Errorf("the host file changed: %v\n%s", err, hostRaw)
	}
}

func TestSpecLaunchRefusesAnUnknownSeatProfile(t *testing.T) {
	spec := specFixture(t, "codex")
	fakeSpecComposer(t, spec)
	writeMCPInventory(t, `{"mcpServers":{"x":{"command":"x","x-aos":{"seat_profile":"ghost"}}}}`)
	if _, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "codex"}); err == nil {
		t.Fatal("a profile naming no roster role must refuse the launch")
	}
}

// psych and reporter are archived, so they are in no roles.json and an inventory that
// still scopes a server to one is refused with the way out named.
func TestSpecLaunchRefusesASeatProfileOfAnArchivedRole(t *testing.T) {
	spec := specFixture(t, "codex")
	fakeSpecComposer(t, spec)
	writeMCPInventory(t, `{"mcpServers":{"pw_psych":{"command":"x","x-aos":{"seat_profile":"psych"}}}}`)
	_, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "codex"})
	if err == nil {
		t.Fatal("a profile naming an archived role must refuse the launch")
	}
	for _, want := range []string{`"pw_psych"`, `"psych"`, "not a live role", "x-aos.seat_profile"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

func TestSpecLaunchLeavesACallerMCPConfigAlone(t *testing.T) {
	spec := specFixture(t, "claude")
	fakeSpecComposer(t, spec)
	writeMCPInventory(t, scopedInventory)
	got, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "claude", "--mcp-config", "/mine.json"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(got, " "), "--strict-mcp-config") {
		t.Fatalf("a caller --mcp-config must suppress scoping, got %q", got)
	}
}

func TestSpecLaunchUsesTheSharedSeatsConfigDir(t *testing.T) {
	spec := specFixture(t, "claude")
	fakeSpecComposer(t, spec)
	shared := filepath.Join(t.TempDir(), ".claude-seats")
	if err := os.MkdirAll(shared, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(agentComposeClaudeConfigDirEnv, shared)

	got, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "claude", "--add-dir=/seat"})
	if err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(shared, "settings.eng-platform.json")
	got = append(got[:1], got[4:]...)
	want := []string{"claude", "--name", "Beetle-Ox-ab12", "--settings", settings, "--add-dir=/seat"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("argv\n got %q\nwant %q", got, want)
	}
	if got := os.Getenv("CLAUDE_CONFIG_DIR"); got != shared {
		t.Errorf("CLAUDE_CONFIG_DIR = %q, want the shared directory %q", got, shared)
	}
	if _, err := os.Stat(filepath.Join(shared, "themes", "aos-eng-platform.json")); err != nil {
		t.Errorf("theme not installed where CLAUDE_CONFIG_DIR points: %v", err)
	}
	if _, set := os.LookupEnv(agentComposeClaudeConfigDirEnv); set {
		t.Errorf("%s must not reach the harness", agentComposeClaudeConfigDirEnv)
	}
	if got := os.Getenv("HOME"); got != spec.RuntimeHome {
		t.Errorf("HOME = %q, want the runtime home", got)
	}
}

// The generated settings carry the deny too, with or without a connector grant.
func TestSpecLaunchWritesDeniedToolsIntoTheGeneratedSettings(t *testing.T) {
	spec := specFixture(t, "claude")
	spec.DeniedTools = []string{"One", "mcp__two"}
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "claude"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(got[indexOf(t, got, "--settings")+1])
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	if _, set := settings["allowedMcpServers"]; set {
		t.Errorf("a launch with no connector grant must name no allowlist: %s", raw)
	}
	permissions, _ := settings["permissions"].(map[string]any)
	if want := []any{"One", "mcp__two"}; !reflect.DeepEqual(permissions["deny"], want) {
		t.Errorf("permissions.deny = %v, want %v", permissions["deny"], want)
	}
}

// A caller --settings replaces the role's fragment, so the deny cannot ride in it.
func TestSpecLaunchDeniesTheRolesToolsBesideACallerSettings(t *testing.T) {
	spec := specFixture(t, "claude")
	spec.DeniedTools = []string{"One", "mcp__two"}
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "claude", "--settings=/mine.json"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, "--disallowedTools=One,mcp__two") {
		t.Fatalf("the role's denied tools are missing from %q", got)
	}
}

// roleListWith reads a one-role list that denies tools, so tests pin the merge and not
// the shipped list. Memory stays on, keeping its deny out of the argv.
func roleListWith(t *testing.T, role string, denied ...string) {
	t.Helper()
	encoded, err := json.Marshal(denied)
	if err != nil {
		t.Fatal(err)
	}
	document, err := roles.Parse([]byte(`{"format":"aos.roles.v2","roles":[{"slug":"` + role +
		`","display_name":"R","color":"#000000","identity":{"name":"X"},"auto_memory":true,"denied_tools":` + string(encoded) + `,"seats":[]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	previous := loadRoleList
	loadRoleList = func() (roles.Document, error) { return document, nil }
	t.Cleanup(func() { loadRoleList = previous })
}

func TestSpecLaunchAddsTheRoleListDenialsToTheComposers(t *testing.T) {
	spec := specFixture(t, "claude")
	roleListWith(t, "eng-platform", "Table", "One")
	spec.DeniedTools = []string{"One", "mcp__two"}
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, "--disallowedTools=One,mcp__two,Table") {
		t.Fatalf("want the composer's denials then the table's, repeats dropped, got %q", got)
	}
}

// The composer sends none once its roster stops carrying them, and the table alone holds.
func TestSpecLaunchDeniesTheRoleListToolsWithNoComposerDenials(t *testing.T) {
	spec := specFixture(t, "claude")
	roleListWith(t, "eng-platform", "Table")
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "claude", "--settings=/mine.json"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, "--disallowedTools=Table") {
		t.Fatalf("the role list's denial is missing from %q", got)
	}
}

func TestSpecLaunchLeavesACodexLaunchWithoutRoleListDenials(t *testing.T) {
	spec := specFixture(t, "codex")
	roleListWith(t, "eng-platform", "Table")
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range got {
		if strings.Contains(arg, "Table") {
			t.Fatalf("codex holds no denied tools, got %q", got)
		}
	}
}

func TestSpecLaunchRefusesWhenTheRoleListCannotLoad(t *testing.T) {
	spec := specFixture(t, "claude")
	previous := loadRoleList
	loadRoleList = func() (roles.Document, error) { return roles.Document{}, errors.New("broken") }
	t.Cleanup(func() { loadRoleList = previous })
	fakeSpecComposer(t, spec)
	if _, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "claude"}); err == nil || !strings.Contains(err.Error(), "role denials") {
		t.Fatalf("a seat must not start without its denials, got %v", err)
	}
}

// roleListAutoMemory makes the launch read a one-role list with auto_memory as given.
func roleListAutoMemory(t *testing.T, role string, autoMemory bool) {
	t.Helper()
	document, err := roles.Parse([]byte(fmt.Sprintf(`{"format":"aos.roles.v2","roles":[{"slug":%q,`+
		`"display_name":"R","color":"#000000","identity":{"name":"X"},"auto_memory":%t,"seats":[]}]}`, role, autoMemory)))
	if err != nil {
		t.Fatal(err)
	}
	previous := loadRoleList
	loadRoleList = func() (roles.Document, error) { return document, nil }
	t.Cleanup(func() { loadRoleList = previous })
}

func launchedClaudeSettings(t *testing.T, got []string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(got[indexOf(t, got, "--settings")+1])
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestSpecLaunchKeepsAutoMemoryOnAndTheMemoryDirOpenForARoleThatSetsIt(t *testing.T) {
	spec := specFixture(t, "claude")
	roleListAutoMemory(t, "eng-platform", true)
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "claude"})
	if err != nil {
		t.Fatal(err)
	}
	settings := launchedClaudeSettings(t, got)
	if settings["autoMemoryEnabled"] != true {
		t.Errorf("autoMemoryEnabled = %v, want true", settings["autoMemoryEnabled"])
	}
	if strings.Contains(strings.Join(got, " "), nativeMemoryDeny) {
		t.Errorf("a role with auto memory must not have the memory directory denied: %q", got)
	}
	if permissions, _ := settings["permissions"].(map[string]any); permissions != nil && slices.Contains(anyStrings(permissions["deny"]), nativeMemoryDeny) {
		t.Errorf("the settings deny the memory directory too: %v", permissions["deny"])
	}
}

func TestSpecLaunchTurnsAutoMemoryOffAndDeniesTheMemoryDirForEveryOtherRole(t *testing.T) {
	spec := specFixture(t, "claude")
	roleListAutoMemory(t, "eng-platform", false)
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "claude"})
	if err != nil {
		t.Fatal(err)
	}
	settings := launchedClaudeSettings(t, got)
	if settings["autoMemoryEnabled"] != false {
		t.Errorf("autoMemoryEnabled = %v, want an explicit false", settings["autoMemoryEnabled"])
	}
	if !slices.Contains(got, "--disallowedTools="+nativeMemoryDeny) {
		t.Errorf("the memory directory deny is missing from %q", got)
	}
}

// A caller --settings replaces the role's fragment, so only the flag can carry the deny.
func TestSpecLaunchDeniesTheMemoryDirBesideACallerSettings(t *testing.T) {
	spec := specFixture(t, "claude")
	roleListAutoMemory(t, "eng-platform", false)
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(),
		[]string{"agent-compose", "launch", "platform", "claude", "--settings=/mine.json"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, "--disallowedTools="+nativeMemoryDeny) {
		t.Fatalf("the memory directory deny is missing from %q", got)
	}
}

func TestSpecLaunchAddsNoMemoryDenyToAHarnessThatIsNotClaude(t *testing.T) {
	spec := specFixture(t, "codex")
	roleListAutoMemory(t, "eng-platform", false)
	fakeSpecComposer(t, spec)
	got, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(got, " "), nativeMemoryDeny) {
		t.Errorf("the memory rule is claude's spelling and reached a codex launch: %q", got)
	}
}

func anyStrings(value any) []string {
	items, _ := value.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
}
