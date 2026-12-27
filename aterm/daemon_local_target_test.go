package main

import (
	"os"
	"strings"
	"testing"
)

// COI-5671: this host's own name, a bare ref and a bare conversation id each name a
// local seat to close and reload, as the ambiguity error's `name@host` already promised.
func TestCloseTakesThisHostsNameABareRefAndAConversationID(t *testing.T) {
	d, c, _ := reopenRig(t, nil)
	d.mesh.self = func() (string, error) { return "kais-macbook-pro.tail1234.ts.net", nil }
	spawn := func(name string) *ptySession {
		t.Helper()
		if _, err := c.request(frame{
			Type: "spawn", Session: name, Role: "eng-platform", Identity: name, Seat: "claude",
			Argv: []string{"/bin/sh", "-c", "sleep 30"}, Env: os.Environ(), Cwd: t.TempDir(), Rows: 24, Cols: 80,
		}); err != nil {
			t.Fatalf("spawn %s: %v", name, err)
		}
		return d.session(name)
	}
	const conversation = "11111111-2222-4333-8444-555555555555"
	short, full, ref, byConversation := spawn("seat-short"), spawn("seat-full"), spawn("seat-ref"), spawn("seat-conversation")
	byConversation.conversation = conversation
	for target, want := range map[string]*ptySession{
		"seat-short@kais-macbook-pro":                short,
		"seat-full@kais-macbook-pro.tail1234.ts.net": full,
		sessionRef(ref.name, ref.started):            ref,
		conversation:                                 byConversation,
	} {
		reply, err := c.request(frame{Type: "close", Target: target})
		if err != nil || reply.Session != want.name {
			t.Errorf("close %q answered %q, %v, want %s closed", target, reply.Session, err, want.name)
		}
	}
}

// A host this daemon is not stays a mesh target, never a local name.
func TestCloseOfAnotherHostIsStillAMeshTarget(t *testing.T) {
	d, c, _ := reopenRig(t, nil)
	d.mesh.self = func() (string, error) { return "kais-macbook-pro.tail1234.ts.net", nil }
	_, err := c.request(frame{Type: "close", Target: "seat-ref@elsewhere"})
	if err == nil || !strings.Contains(err.Error(), "mesh link") {
		t.Fatalf("close on another host answered %v, want a mesh link refusal", err)
	}
}

func TestReloadTakesThisHostsName(t *testing.T) {
	d, c, reopened := reloadRig(t, idleClaude, idleClaude, "c-1")
	d.mesh.self = func() (string, error) { return "kais-macbook-pro.tail1234.ts.net", nil }
	tuiEventually(t, d, "eng-platform-beetle-ox", stateIdle)
	reply, err := c.request(frame{Type: "reload", Target: "eng-platform-beetle-ox@kais-macbook-pro"})
	if err != nil || reply.Type != "reloaded" || len(*reopened) != 1 {
		t.Fatalf("reload by this host's name answered %q, %v, reopened %d", reply.Type, err, len(*reopened))
	}
}
