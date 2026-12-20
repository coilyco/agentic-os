package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

func gooseSpec(t *testing.T, denied ...string) nativeLaunchSpec {
	t.Helper()
	spec := specFixture(t, "goose")
	spec.DeniedTools = denied
	fakeSpecComposer(t, spec)
	return spec
}

func readNeverAllow(t *testing.T, home string) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(home, ".config", "goose", "permission.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		User map[string][]string `yaml:"user"`
	}
	if err := yaml.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return document.User
}

func TestGooseSeatNameFollowsTheSessionVerb(t *testing.T) {
	gooseSpec(t)
	got, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "goose"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"goose", "session", "--no-profile", "--name", "Beetle-Ox-ab12"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("argv %q, want %q", got, want)
	}
}

func TestGooseSeatNameLeavesAResumeAndACallersNameAlone(t *testing.T) {
	for _, args := range [][]string{
		{"session", "--resume"}, {"session", "-r"}, {"session", "--name", "mine"},
		{"session", "-n", "mine"}, {"session", "--session-id", "x"}, {"configure"}, {"info"},
	} {
		if gooseNameApplies(args) {
			t.Errorf("--name must not be added to %q", args)
		}
	}
	for _, args := range [][]string{nil, {"session"}, {"run", "-t", "go"}, {"s"}} {
		if !gooseNameApplies(args) {
			t.Errorf("--name belongs on %q", args)
		}
	}
}

func TestGooseDeniedToolsTakeGoosesSpelling(t *testing.T) {
	names, skipped := gooseNeverAllowNames([]string{
		"Artifact", "mcp__linear__DeleteIssue", "mcp__claude-artifacts", "Bash(rm:*)", "mcp__a__b", "mcp__a__b", "",
	})
	if want := []string{"Artifact", "linear__DeleteIssue", "a__b"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names %q, want %q", names, want)
	}
	if skipped != 3 {
		t.Errorf("skipped %d, want the whole-server name, the pattern and the empty one", skipped)
	}
}

func TestGooseDeniedToolsRenderIntoThePermissionFile(t *testing.T) {
	spec := gooseSpec(t, "Artifact", "mcp__linear__DeleteIssue", "mcp__claude-artifacts")
	if _, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "goose"}); err != nil {
		t.Fatal(err)
	}
	user := readNeverAllow(t, spec.RuntimeHome)
	if want := []string{"Artifact", "linear__DeleteIssue"}; !reflect.DeepEqual(user["never_allow"], want) {
		t.Errorf("never_allow %q, want %q", user["never_allow"], want)
	}
	for _, level := range []string{"always_allow", "ask_before"} {
		if _, present := user[level]; !present {
			t.Errorf("goose refuses a block without %s", level)
		}
	}
}

// The session home links the host's config entries, so a write through one would
// deny the role's tools in every goose session on the host.
func TestGooseDeniedToolsReplaceALinkedPermissionFileWithoutWritingThrough(t *testing.T) {
	spec := gooseSpec(t, "mcp__linear__DeleteIssue")
	host := filepath.Join(t.TempDir(), "permission.yaml")
	hostBody := "user:\n  always_allow:\n  - keepme\n  ask_before: []\n  never_allow:\n  - theirs\nsmart_approve:\n  always_allow: []\n  ask_before: []\n  never_allow: []\n"
	if err := os.WriteFile(host, []byte(hostBody), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(spec.RuntimeHome, ".config", "goose")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "permission.yaml")
	if err := os.Symlink(host, link); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "goose"}); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(host); string(after) != hostBody {
		t.Errorf("the host's file changed:\n%s", after)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("the seat's file must be its own, not a link: %v", err)
	}
	user := readNeverAllow(t, spec.RuntimeHome)
	if want := []string{"theirs", "linear__DeleteIssue"}; !reflect.DeepEqual(user["never_allow"], want) {
		t.Errorf("never_allow %q, want the host's entry kept and the role's added", user["never_allow"])
	}
	if want := []string{"keepme"}; !reflect.DeepEqual(user["always_allow"], want) {
		t.Errorf("always_allow %q was not carried over", user["always_allow"])
	}
	raw, _ := os.ReadFile(link)
	if !bytes.Contains(raw, []byte("smart_approve")) {
		t.Errorf("the other permission block was dropped:\n%s", raw)
	}
}

func TestGooseDeniedToolsWriteNothingWithoutAHomeOfItsOwn(t *testing.T) {
	spec := gooseSpec(t, "mcp__linear__DeleteIssue")
	spec.RuntimeHome = ""
	fakeSpecComposer(t, spec)
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	if _, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "goose"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(config, "goose", "permission.yaml")); !os.IsNotExist(err) {
		t.Errorf("the host's goose config must not be written: %v", err)
	}
}

func TestGooseDeniedToolsStayOutOfALinkedConfigDirectory(t *testing.T) {
	spec := gooseSpec(t, "mcp__linear__DeleteIssue")
	elsewhere := t.TempDir()
	if err := os.MkdirAll(filepath.Join(spec.RuntimeHome, ".config"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(spec.RuntimeHome, ".config", "goose")); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "goose"}); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Errorf("a config directory that resolves outside the home was written: %v", entries)
	}
}

func TestGooseWithNoDeniedToolsTouchesNoPermissionFile(t *testing.T) {
	spec := gooseSpec(t)
	if _, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "goose"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(spec.RuntimeHome, ".config", "goose", "permission.yaml")); !os.IsNotExist(err) {
		t.Errorf("no denied tools, so no file: %v", err)
	}
}

func TestGooseDeniedToolsAreRefusedLoudlyWhenThePermissionFileIsCorrupt(t *testing.T) {
	spec := gooseSpec(t, "mcp__linear__DeleteIssue")
	dir := filepath.Join(spec.RuntimeHome, ".config", "goose")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "permission.yaml"), []byte("user: [unclosed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := resolveSpecLaunch(context.Background(), []string{"agent-compose", "launch", "platform", "goose"})
	if err == nil || !strings.Contains(err.Error(), "parse goose permissions") {
		t.Fatalf("a permission file that cannot be merged must refuse the launch, got %v", err)
	}
}
