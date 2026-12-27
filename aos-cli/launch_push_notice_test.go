package main

import (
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
