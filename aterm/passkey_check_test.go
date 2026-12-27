package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkLines(t *testing.T, c *conn) map[string]passkeyCheck {
	t.Helper()
	reply, err := c.request(frame{Type: "passkey_check"})
	if err != nil || reply.Type != "passkey_checked" {
		t.Fatalf("passkey_check: %+v, %v", reply, err)
	}
	lines := map[string]passkeyCheck{}
	for _, line := range reply.PasskeyChecks {
		lines[line.Name] = line
	}
	return lines
}

// Mint and the check walk one gate list, so a replica fails both with the same error.
func TestAReplicaFailsBothMintAndTheCheckWithTheSameError(t *testing.T) {
	for _, kind := range []hostKind{hostPersonal, hostDurable} {
		d, stub := personalDaemon(t, nil)
		d.host.kind = kind
		d.local().passkeys, _ = newFollowingStore(filepath.Join(t.TempDir(), "followed.json"), passkeyRPID, []string{passkeyOrigin})
		terminal := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
		nextFrame(t, terminal, "welcome")
		_, mintErr := terminal.request(frame{Type: "passkey_mint"})
		lines := checkLines(t, terminal)
		if mintErr == nil || lines["primary"].State != checkFail || lines["primary"].Detail != errFollowing.Error() || mintErr.Error() != errFollowing.Error() {
			t.Errorf("%s: mint %v and check %+v should refuse alike", kind, mintErr, lines["primary"])
		}
		if len(stub.asked()) != 0 {
			t.Errorf("%s: a replica asked Touch ID before refusing", kind)
		}
	}
}

func TestACheckOnAPersonalHostProbesTouchIDWithoutAPromptAndMintsNothing(t *testing.T) {
	d, stub := personalDaemon(t, nil)
	terminal := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, terminal, "welcome")
	saved := touchIDProbe
	t.Cleanup(func() { touchIDProbe = saved })

	touchIDProbe = func() error { return nil }
	if line := checkLines(t, terminal)["touch_id"]; line.State != checkPass {
		t.Fatalf("a ready Touch ID should pass: %+v", line)
	}
	touchIDProbe = func() error { return errNoTouchID }
	if line := checkLines(t, terminal)["touch_id"]; line.State != checkFail {
		t.Fatalf("a missing Touch ID should fail: %+v", line)
	}
	if len(stub.asked()) != 0 || d.local().passkeys.code != "" {
		t.Fatal("a check raised a prompt or minted a code")
	}
}

func TestACheckReportsTheApprovalGateWhenItIsTheOneAMintMeets(t *testing.T) {
	r := newApprovalRig(t)
	terminal := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, terminal, "welcome")
	lines := checkLines(t, terminal)
	if lines["approval"].State != checkPass || lines["touch_id"].Name != "" {
		t.Fatalf("with approval on and a key enrolled, the check should name approval, not Touch ID: %+v", lines)
	}
	if len(r.d.local().approvals.list()) != 0 {
		t.Fatal("a check opened an approval")
	}
}

func TestOnAServerASeatIsAFindingAndKaisTerminalPasses(t *testing.T) {
	d, _ := personalDaemon(t, nil)
	d.host.kind = hostDurable
	wsSession(t, d, true)
	seat := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, seat, "welcome")
	if line := checkLines(t, seat)["session"]; line.State != checkFinding {
		t.Fatalf("a seat inside a session is refused as itself, a finding: %+v", line)
	}
	browser := pipeClient(t, d, peerStanding{web: true, remote: true})
	nextFrame(t, browser, "welcome")
	if line := checkLines(t, browser)["caller"]; line.State != checkFinding {
		t.Fatalf("a browser is refused as itself, a finding: %+v", line)
	}

	other, _ := personalDaemon(t, nil)
	other.host.kind = hostDurable
	terminal := pipeClient(t, other, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, terminal, "welcome")
	for name, line := range checkLines(t, terminal) {
		if name == "mint_off" {
			continue
		}
		if line.State != checkPass {
			t.Errorf("a terminal outside every session should pass %s: %+v", name, line)
		}
	}
	if line := checkLines(t, terminal)["mint_off"]; line.State != checkFail {
		t.Errorf("a server reports its mint as off, a failure and not a finding: %+v", line)
	}
}

func TestThePublishLineFollowsTheRuleARealEnrollFollows(t *testing.T) {
	cases := []struct {
		plan publishPlan
		want string
		off  string
	}{
		{publishPlan{}, "", "off (default)"},
		{publishPlan{name: "/x/p", named: true}, "/x/p", ""},
		{publishPlan{name: "/x/p", named: true, off: true}, "", "off: --no-publish"},
		{publishPlan{name: "off", named: true}, "", "off: --no-publish"},
	}
	for _, c := range cases {
		if got := c.plan.target(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.plan, got, c.want)
		}
		if c.off != "" && !strings.HasPrefix(c.plan.offDetail(), c.off) {
			t.Errorf("%+v: %q, want it to start %q", c.plan, c.plan.offDetail(), c.off)
		}
	}
}
