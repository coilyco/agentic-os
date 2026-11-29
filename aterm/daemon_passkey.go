package main

import (
	"encoding/json"
	"errors"

	"github.com/go-webauthn/webauthn/webauthn"
)

// remoteLocked are the frames a remote device needs a passkey for, besides the ones
// that type (see typingRefusal). The rest only read, or resize a view.
var remoteLocked = map[string]bool{
	"spawn": true, "close": true, "send": true, "stage": true, "claim": true, "ask": true, "cancel_ask": true,
	"grant_request": true, "grant_check": true,
	"gateway_add": true, "view_call": true, "view_close": true, "push_subscribe": true, "push_unsubscribe": true,
	"image_upload": true, "feedback_image": true, "feedback": true, "transcript": true, "transcript_search": true, "media_read": true, "image_thumb": true,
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
	u.host.logf("a remote device asserted its passkey (%s)", want)
	if want == "enroll" {
		u.notifyEnrollment("a passkey was enrolled")
	}
	proof, err := u.issueResume(cl, frame{Type: reply, ID: message.ID})
	if err != nil {
		return err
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

func (u *localUsers) passkeyAdmin(cl *client, message frame) error {
	if cl.web {
		return withExit(exitUsage, errors.New("a passkey is minted and revoked from a terminal, not a browser"))
	}
	if u.personalHost() && message.Type == "passkey_mint" && u.approveEnrollments && u.passkeys.enrolledAny() {
		if err := u.awaitApproval(cl, message.Type, "mint a code that lets a new device type into treehouse seats"); err != nil {
			return err
		}
	} else if u.personalHost() {
		if err := u.provePresence(cl, message.Type); err != nil {
			return err
		}
	} else if err := u.host.typingRefusal(cl, "a process inside a treehouse session cannot mint or revoke a passkey, use a terminal of your own"); err != nil {
		return err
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
	u.notifyEnrollment("an enrollment code was minted")
	return cl.c.write(frame{Type: "passkey_minted", ID: message.ID, EnrollCode: code[:4] + "-" + code[4:], ExpiresIn: int(ttl.Seconds())})
}
