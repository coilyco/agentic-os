package main

import (
	"encoding/json"
	"errors"

	"github.com/go-webauthn/webauthn/webauthn"
)

// lockedOpen are a locked remote device's frames besides d.users' own. All else is shut
// (COI-5387). page_find is one bit (COI-5509), push_status only counts (COI-6554).
var lockedOpen = map[string]bool{"conn_log": true, "ping": true, "page_find": true, "push_status": true}

// lockedShut are d.users frames that aim alerts at a device, refused while locked.
var lockedShut = map[string]bool{"push_subscribe": true, "push_unsubscribe": true}

// lockedHeld are the channels a locked device's subscribe is kept for, so a client
// built before the gate need not ask again once it unlocks.
var lockedHeld = map[string]bool{"sessions": true, "views": true, "open_url": true, "media": true}

// hold keeps a refused roster or subscribe to run on unlock. One of each kind at most.
func (cl *client) hold(message frame) {
	if message.Type != "roster" && (message.Type != "subscribe" || !lockedHeld[message.Channel]) {
		return
	}
	for _, held := range cl.held {
		if held.Type == message.Type && held.Channel == message.Channel {
			return
		}
	}
	cl.held = append(cl.held, message)
}

// lockedOut reports whether a locked remote device is refused frameType.
func (d *daemon) lockedOut(frameType string) bool {
	if lockedOpen[frameType] {
		return false
	}
	return lockedShut[frameType] || !d.users.Handles(frameType)
}

// passkeyCeremony is the one challenge a connection has open, spent by the
// first finish it sees, right or wrong.
type passkeyCeremony struct {
	kind string
	data webauthn.SessionData
}

// passkey answers the frames that mint, revoke, enroll and assert a passkey. Mint and
// revoke are Kai's terminal, outside every session. The ceremonies are the browser's.
func (u *localUsers) passkey(cl *client, message frame) error {
	switch message.Type {
	case "passkey_mint", "passkey_revoke":
		return u.passkeyAdmin(cl, message)
	case "passkey_check":
		return u.passkeyCheckFrame(cl, message)
	case "passkey_list":
		return u.passkeyList(cl, message)
	}
	if !cl.web {
		return withExit(exitUsage, errors.New("a passkey is enrolled and asserted from a browser"))
	}
	store := u.passkeys
	switch message.Type {
	case "passkey_enroll_begin":
		if err := store.spendCode(message.EnrollCode); err != nil {
			return withExit(exitUsage, err)
		}
		creation, session, err := store.beginEnroll()
		if err != nil {
			return err
		}
		return u.openCeremony(cl, message, "enroll", "passkey_enroll_options", creation, session)
	case "passkey_assert_begin":
		assertion, session, err := store.beginAssert()
		if err != nil {
			return withExit(exitUsage, err)
		}
		return u.openCeremony(cl, message, "assert", "passkey_assert_options", assertion, session)
	}
	ceremony := cl.ceremony
	cl.ceremony = nil
	want, reply := "enroll", "passkey_enrolled"
	if message.Type == "passkey_assert_finish" {
		want, reply = "assert", "passkey_asserted"
	}
	if ceremony == nil || ceremony.kind != want {
		return withExit(exitUsage, errors.New("no "+want+" ceremony is open on this connection"))
	}
	var err error
	if want == "enroll" {
		err = store.finishEnroll(ceremony.data, message.Credential)
	} else {
		err = store.finishAssert(ceremony.data, message.Credential)
	}
	if err != nil {
		return withExit(exitUsage, err)
	}
	// An enrollment carried user verification too, so it needs no second prompt.
	cl.asserted = true
	if want == "assert" {
		// finishAssert refused an assertion without user verification, so this one carried it.
		cl.passkeyAt = u.passkeys.now()
	}
	u.host.logf("a remote device asserted its passkey (%s)", want)
	if want == "enroll" {
		u.notifyEnrollment(enrollPasskey)
	}
	proof := frame{Type: reply, ID: message.ID}
	if !cl.brokered {
		var err error
		if proof, err = u.issueResume(cl, proof); err != nil {
			return err
		}
	}
	if err := cl.c.write(proof); err != nil {
		return err
	}
	return cl.c.write(frame{Type: "typing", Typing: u.host.typingStanding(cl)})
}

func (u *localUsers) openCeremony(cl *client, message frame, kind, reply string, options any, session *webauthn.SessionData) error {
	encoded, err := json.Marshal(options)
	if err != nil {
		return err
	}
	cl.ceremony = &passkeyCeremony{kind: kind, data: *session}
	return cl.c.write(frame{Type: reply, ID: message.ID, Options: encoded})
}

// passkeyList shows each credential to a terminal. It changes nothing, so it asks no
// Touch ID, and a browser is refused as it is for mint and revoke.
func (u *localUsers) passkeyList(cl *client, message frame) error {
	if cl.web {
		return withExit(exitUsage, errors.New("passkeys are listed from a terminal, not a browser"))
	}
	return cl.c.write(frame{Type: "passkey_listed", ID: message.ID, Passkeys: u.passkeys.list()})
}

func (u *localUsers) passkeyAdmin(cl *client, message frame) error {
	gateKind := message.Type
	if message.Type == "passkey_revoke" && message.KeyID != "" {
		gateKind = "passkey_revoke_one"
	}
	for _, gate := range u.adminGates(cl, gateKind) {
		if err := gate.enforce(); err != nil {
			return err
		}
	}
	if gateKind == "passkey_revoke_one" {
		if err := u.passkeys.revokeOne(message.KeyID); err != nil {
			return withExit(exitUsage, err)
		}
		u.resume.clear()
		u.host.logf("one credential was revoked")
		return cl.c.write(frame{Type: "passkey_revoked", ID: message.ID, KeyID: message.KeyID})
	}
	if message.Type == "passkey_revoke" {
		if err := u.passkeys.revoke(); err != nil {
			return err
		}
		u.resume.clear()
		u.host.logf("every passkey was revoked")
		return cl.c.write(frame{Type: "passkey_revoked", ID: message.ID})
	}
	code, ttl, err := u.passkeys.mintCode()
	if err != nil {
		return err
	}
	u.host.logf("an enrollment code was issued")
	u.notifyEnrollment(enrollCodeMinted)
	return cl.c.write(frame{Type: "passkey_minted", ID: message.ID, EnrollCode: code[:4] + "-" + code[4:], ExpiresIn: int(ttl.Seconds())})
}
