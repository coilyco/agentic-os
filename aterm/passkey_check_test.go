package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Check and mint share mintGates, so a replica fails both and a check mints nothing.
func TestAReplicaFailsBothMintAndTheCheckAndTheCheckMintsNothing(t *testing.T) {
	replica, _ := wsDaemon(t)
	replica.local().passkeys, _ = newFollowingStore(filepath.Join(t.TempDir(), "followed.json"), passkeyRPID, []string{passkeyOrigin})
	terminal := pipeClient(t, replica, peerStanding{pids: []int{os.Getpid()}})
	welcome := nextFrame(t, terminal, "welcome")
	if !strings.Contains(strings.Join(welcome.Features, ","), passkeyCheckFeature) {
		t.Fatalf("the welcome should offer %s: %v", passkeyCheckFeature, welcome.Features)
	}
	mint, mintErr := terminal.request(frame{Type: "passkey_mint"})
	if mintErr == nil || mint.Type == "passkey_minted" {
		t.Fatalf("a replica must not mint: %+v", mint)
	}
	reply, err := terminal.request(frame{Type: "passkey_check"})
	if err != nil || reply.Type != "passkey_checked" {
		t.Fatalf("passkey_check: %+v, %v", reply, err)
	}
	states := map[string]passkeyCheck{}
	for _, check := range reply.PasskeyChecks {
		states[check.Name] = check
	}
	if states["caller"].State != checkPass {
		t.Errorf("a terminal outside every session should pass the caller gate: %+v", states["caller"])
	}
	if got := states["primary"]; got.State != checkFail || got.Detail != errFollowing.Error() || mintErr.Error() != errFollowing.Error() {
		t.Errorf("check and mint should refuse with the same error: check %+v, mint %v", got, mintErr)
	}
	if replica.local().passkeys.code != "" {
		t.Error("a check minted a code")
	}
}

// A seat inside a session is a finding, since Kai's terminal is not refused for it.
func TestACheckFromInsideASessionReportsTheRefusalAsAFinding(t *testing.T) {
	d, _ := wsDaemon(t)
	wsSession(t, d, true)
	agent := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, agent, "welcome")
	reply, err := agent.request(frame{Type: "passkey_check"})
	if err != nil {
		t.Fatal(err)
	}
	if caller := reply.PasskeyChecks[0]; caller.Name != "caller" || caller.State != checkFinding {
		t.Fatalf("the session refusal should be a finding: %+v", reply.PasskeyChecks)
	}
	if d.local().passkeys.code != "" {
		t.Error("a check minted a code")
	}
}
