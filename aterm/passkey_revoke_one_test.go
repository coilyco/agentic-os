package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// COI-5703: revoke one credential by key_id, leaving the others able to assert.
func TestRevokingOnePasskeyLeavesTheOtherAsserting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "passkeys.json")
	store, err := newPasskeyStore(path, passkeyRPID, []string{passkeyOrigin})
	if err != nil {
		t.Fatal(err)
	}
	keys := []*softKey{newSoftKey(t), newSoftKey(t)}
	for _, key := range keys {
		creation, session, err := store.beginEnroll()
		if err != nil {
			t.Fatal(err)
		}
		options, _ := json.Marshal(creation)
		if err := store.finishEnroll(*session, key.register(options)); err != nil {
			t.Fatal(err)
		}
	}
	store.addDeviceKey(deviceKey{KeyID: "phone-key", Level: "hardware", Enrolled: store.now().UTC()})
	listed := store.list()
	if len(listed) != 3 || listed[0].Kind != "passkey" || listed[2].Kind != "device_key" || listed[0].Enrolled.IsZero() {
		t.Fatalf("list = %+v, want two passkeys with enrollment times and one device key", listed)
	}
	assertWith := func(key *softKey) error {
		assertion, session, err := store.beginAssert()
		if err != nil {
			return err
		}
		options, _ := json.Marshal(assertion)
		return store.finishAssert(*session, key.assert(options))
	}
	if err := assertWith(keys[1]); err != nil {
		t.Fatal(err)
	}
	if got := store.list(); !got[0].LastUsed.IsZero() || got[1].LastUsed.IsZero() {
		t.Fatalf("only the asserting passkey is marked used: %+v", got)
	}
	if err := store.revokeOne(listed[0].KeyID); err != nil {
		t.Fatalf("revokeOne: %v", err)
	}
	if err := assertWith(keys[1]); err != nil {
		t.Fatalf("the other passkey must still assert: %v", err)
	}
	if err := assertWith(keys[0]); err == nil {
		t.Fatal("the revoked passkey must no longer assert")
	}
	if _, ok := store.findDeviceKey("phone-key"); !ok {
		t.Fatal("revoking a passkey must leave the device key enrolled")
	}
	if err := store.revokeOne("phone-key"); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.findDeviceKey("phone-key"); ok {
		t.Fatal("the device key should be gone")
	}
	if err := store.revokeOne("nobody"); err == nil {
		t.Fatal("an unknown key_id must be refused")
	}
	reloaded, _ := newPasskeyStore(path, passkeyRPID, []string{passkeyOrigin})
	if got := reloaded.list(); len(got) != 1 {
		t.Fatalf("a reload keeps exactly the one remaining passkey: %+v", got)
	}
}

func TestPasskeyListAndRevokeOneOverTheDaemon(t *testing.T) {
	d, _ := wsDaemon(t)
	d.host.kind = hostDurable
	d.users.(*localUsers).passkeys.addDeviceKey(deviceKey{KeyID: "k1", Enrolled: d.users.(*localUsers).passkeys.now().UTC()})
	d.users.(*localUsers).passkeys.addDeviceKey(deviceKey{KeyID: "k2", Enrolled: d.users.(*localUsers).passkeys.now().UTC()})
	terminal := pipeClient(t, d, peerStanding{pids: []int{1 << 30}})
	nextFrame(t, terminal, "welcome")
	reply, err := terminal.request(frame{Type: "passkey_list"})
	if err != nil || len(reply.Passkeys) != 2 {
		t.Fatalf("list: %+v, %v", reply, err)
	}
	if reply, err = terminal.request(frame{Type: "passkey_revoke", KeyID: "k1"}); err != nil || reply.KeyID != "k1" {
		t.Fatalf("revoke one: %+v, %v", reply, err)
	}
	reply, _ = terminal.request(frame{Type: "passkey_list"})
	if len(reply.Passkeys) != 1 || reply.Passkeys[0].KeyID != "k2" {
		t.Fatalf("after revoking k1 want only k2: %+v", reply.Passkeys)
	}
}
