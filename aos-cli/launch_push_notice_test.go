package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPushAuthWarningFiresWhenThePlanCarriesNoCredential(t *testing.T) {
	t.Parallel()
	opts := launchOptions{
		ForwardedEnvs: []string{"CLAUDE_CODE_OAUTH_TOKEN"},
		AuthMounts:    []authMount{{HostPath: "/h/auth.json", ContainerPath: "/home/agent/.codex/auth.json"}},
	}
	if got := pushAuthWarning(opts); got == "" {
		t.Fatal("a plan with no push credential got no notice")
	}
}

func TestPushAuthWarningStaysSilentWhenACredentialIsHanded(t *testing.T) {
	t.Parallel()
	for name, opts := range map[string]launchOptions{
		"forwarded token": {ForwardedEnvs: []string{"GITHUB_TOKEN"}},
		"pinned token":    {PinnedEnvs: map[string]string{"GH_TOKEN": "x"}},
		"mounted file":    {AuthMounts: []authMount{{ContainerPath: "/home/agent/.git-credentials"}}},
		"mounted ssh key": {AuthMounts: []authMount{{ContainerPath: "/home/agent/.ssh/id_ed25519"}}},
	} {
		if got := pushAuthWarning(opts); got != "" {
			t.Fatalf("%s: a plan carrying push auth got %q", name, got)
		}
	}
}

func TestPushAuthNoticeNamesNoSourceHostOrUser(t *testing.T) {
	t.Parallel()
	for _, leak := range []string{"GH_TOKEN", "GITHUB_TOKEN", "github", ".ssh", "credentials", "@", "://"} {
		if strings.Contains(pushAuthNotice, leak) {
			t.Fatalf("the notice mentions %q", leak)
		}
	}
}

func planArgsFor(t *testing.T, opts launchOptions) []string {
	t.Helper()
	opts.Image, opts.Role, opts.Layout, opts.Delivery = "agentic-os:test", "platform", "claude", "compiled"
	opts.Composed, opts.CWD, opts.Command, opts.UID, opts.GID = true, t.TempDir(), []string{"claude"}, 1000, 1000
	plan, err := buildLaunchPlan(opts)
	if err != nil {
		t.Fatal(err)
	}
	return plan.DockerArgs
}

func TestLaunchPlanTellsTheContainerWhenNoPushCredentialIsHanded(t *testing.T) {
	t.Parallel()
	if !containsArg(planArgsFor(t, launchOptions{}), noPushAuthEnv+"=1") {
		t.Fatal("a plan with no push credential did not carry the no-push-auth env")
	}
	for name, opts := range map[string]launchOptions{
		"forwarded token": {ForwardedEnvs: []string{"GITHUB_TOKEN"}},
		"pinned token":    {PinnedEnvs: map[string]string{"GH_TOKEN": "x"}},
		"mounted file":    {AuthMounts: []authMount{{HostPath: "/h/c", ContainerPath: "/home/agent/.git-credentials"}}},
	} {
		if containsArg(planArgsFor(t, opts), noPushAuthEnv+"=1") {
			t.Fatalf("%s: a plan carrying push auth still carried the no-push-auth env", name)
		}
	}
}

func stagedInstruction(t *testing.T, noPushAuth bool) string {
	t.Helper()
	root := t.TempDir()
	skill := filepath.Join(root, "skill")
	if err := os.MkdirAll(skill, 0o755); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	uid, gid := hostIdentity()
	_, err := prepareContainer(context.Background(), bootstrapOptions{
		Role: "platform", Layout: "claude", Guarded: true, Workspace: filepath.Join(root, "ws"),
		UID: uid, GID: gid, Command: []string{"claude"}, AgentHome: home, AOSGuardSkill: skill,
		NoPushAuth: noPushAuth,
	}, &fakeCommandRunner{})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestAgentContextCarriesThePushAuthNoticeOnlyWhenNoCredentialIsHanded(t *testing.T) {
	t.Parallel()
	if got := stagedInstruction(t, true); !strings.Contains(got, pushAuthNotice) {
		t.Fatalf("agent instruction file lacks the notice:\n%s", got)
	}
	if got := stagedInstruction(t, false); strings.Contains(got, pushAuthNotice) {
		t.Fatalf("a credentialed launch put the notice in the agent's context:\n%s", got)
	}
}

func TestLaunchNoticeKeepsTheComposedContextAndLandsInEveryLayoutsFile(t *testing.T) {
	t.Parallel()
	for _, layout := range nativeHarnesses {
		home := t.TempDir()
		instruction, _, err := selectedContextLayout(layout)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(home, filepath.FromSlash(instruction))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("composed"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := stageLaunchNotice(layout, home, pushAuthNotice); err != nil {
			t.Fatal(err)
		}
		body, _ := os.ReadFile(path)
		if !strings.HasPrefix(string(body), "composed\n") || !strings.Contains(string(body), pushAuthNotice) {
			t.Fatalf("%s: instruction file = %q", layout, body)
		}
	}
}

// containerEntryFlags are the flags the pinned aos-v0.491.0 container entry
// accepts. A flag outside it makes an image on that pin refuse to start.
var containerEntryFlags = map[string]bool{
	"--role": true, "--layout": true, "--delivery": true, "--composed": true, "--guarded": true,
	"--no-substrate": true, "--workspace": true, "--uid": true, "--gid": true,
	"--mcp-inventory": true, "--tailnet-forward": true,
}

func TestNoCredentialPlanSendsNoNewContainerEntryFlag(t *testing.T) {
	t.Parallel()
	args := planArgsFor(t, launchOptions{})
	entry := slices.Index(args, "/usr/local/bin/aos")
	end := slices.Index(args, "--")
	if entry < 0 || end < entry {
		t.Fatalf("plan has no container entry: %v", args)
	}
	for _, arg := range args[entry:end] {
		if strings.HasPrefix(arg, "--") && !containerEntryFlags[arg] {
			t.Fatalf("the container entry gets %q, which an older pinned image rejects", arg)
		}
	}
	if !containsArg(args, noPushAuthEnv+"=1") {
		t.Fatal("the no-credential plan lost the env that carries the notice")
	}
}
