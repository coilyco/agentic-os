package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// brokeredPasskeyRig is a brokered rig whose daemon holds one enrolled passkey and a
// passkey clock the test moves.
func brokeredPasskeyRig(t *testing.T) (*brokeredRig, *softKey, *resumeClock) {
	t.Helper()
	t.Setenv("SHELL", "/bin/sh")
	r := prepareBrokeredRig(t, time.Hour)
	store, err := newPasskeyStore(filepath.Join(t.TempDir(), "passkeys.json"), passkeyRPID, []string{passkeyOrigin})
	if err != nil {
		t.Fatal(err)
	}
	clock := &resumeClock{at: time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC)}
	store.now = clock.now
	r.d.local().passkeys = store
	key := newSoftKey(t)
	creation, session, err := store.beginEnroll()
	if err != nil {
		t.Fatal(err)
	}
	options, _ := json.Marshal(creation)
	if err := store.finishEnroll(*session, key.register(options)); err != nil {
		t.Fatal(err)
	}
	r.start()
	t.Cleanup(func() {
		r.d.mu.Lock()
		defer r.d.mu.Unlock()
		for _, s := range r.d.terminals {
			s.end()
		}
	})
	return r, key, clock
}

func TestABrokeredPhoneOpensAShellOnlyWithinFiveMinutesOfAPasskeyAssertion(t *testing.T) {
	r, key, clock := brokeredPasskeyRig(t)
	c, welcome := r.openLocked(t, "c1")
	open := func() (frame, error) {
		return c.request(frame{Type: "spawn", Kind: kindTerminal, Label: "scientist-evie", Rows: 24, Cols: 80})
	}

	// A locked channel asserts nothing, so an accounts token stays the first step.
	if reply, err := c.request(frame{Type: "passkey_assert_begin"}); err == nil {
		t.Fatalf("a locked brokered channel runs no ceremony: %+v", reply)
	}
	r.unlock(t, c, welcome.Unlock.Nonce)
	if reply, err := open(); err == nil || reply.Reason != reasonRemoteTerminal {
		t.Fatalf("an accounts token alone keeps %s: %+v, %v", reasonRemoteTerminal, reply, err)
	}

	begin, err := c.request(frame{Type: "passkey_assert_begin"})
	if err != nil || begin.Type != "passkey_assert_options" {
		t.Fatalf("an unlocked brokered channel runs the assertion: %+v, %v", begin, err)
	}
	done, err := c.request(frame{Type: "passkey_assert_finish", Credential: key.assert(begin.Options)})
	if err != nil || done.Type != "passkey_asserted" {
		t.Fatalf("assert finish: %+v, %v", done, err)
	}
	if done.Resume != "" {
		t.Fatal("a brokered channel is handed no resume proof, its unlock is the accounts token's")
	}
	clock.advance(4*time.Minute + 59*time.Second)
	if first, err := open(); err != nil || first.Type != "spawned" {
		t.Fatalf("inside the window a shell opens: %+v, %v", first, err)
	}
	if !strings.Contains(r.logs.String(), "remote terminal opened:") || !strings.Contains(r.logs.String(), "assertion_age=4m59s") {
		t.Fatalf("the shell left no audit line: %s", r.logs.String())
	}
	clock.advance(2 * time.Second)
	if reply, err := open(); err == nil || reply.Reason != reasonRemoteTerminal {
		t.Fatalf("past the window the refusal is %s: %+v, %v", reasonRemoteTerminal, reply, err)
	}
}

func TestABrokeredChannelKeepsEveryOtherPasskeyFrameShut(t *testing.T) {
	r, _, _ := brokeredPasskeyRig(t)
	c, welcome := r.openLocked(t, "c1")
	r.unlock(t, c, welcome.Unlock.Nonce)
	for _, typ := range []string{"passkey_enroll_begin", "passkey_mint", "passkey_revoke", "device_assert_begin", "resume"} {
		if reply, err := c.request(frame{Type: typ}); err == nil {
			t.Fatalf("%s should not work on a brokered channel: %+v", typ, reply)
		}
	}
}
