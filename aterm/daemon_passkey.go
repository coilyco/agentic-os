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
	case "passkey_check":
		return u.passkeyCheck(cl, message)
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

// passkeyGate is one refusal passkey_mint can return before a code exists. finding
// marks a refusal that is about this caller rather than the host.
type passkeyGate struct {
	name    string
	check   func() error
	finding func(err error) bool
}

// mintGates are mint's refusals in the order mint meets them. passkey_check runs the
// same list, so the dry run cannot pass a gate the real mint refuses. COI-4003
func (u *localUsers) mintGates(cl *client) []passkeyGate {
	return []passkeyGate{
		{name: "caller", check: func() error { return u.adminCaller(cl) }, finding: func(err error) bool {
			// A browser or a seat is refused as itself, and Kai's terminal is neither.
			return cl.web || reasonFor(err) == reasonSessionDescendant
		}},
		{name: "primary", check: u.passkeys.primary, finding: func(error) bool { return false }},
	}
}

func (u *localUsers) adminCaller(cl *client) error {
	if cl.web {
		return withExit(exitUsage, errors.New("a passkey is minted and revoked from a terminal, not a browser"))
	}
	return u.host.typingRefusal(cl, "a process inside an aterm session cannot mint or revoke a passkey, use a terminal of your own")
}

// passkeyCheck answers passkey_check with every gate's result, minting nothing.
func (u *localUsers) passkeyCheck(cl *client, message frame) error {
	var checks []passkeyCheck
	for _, gate := range u.mintGates(cl) {
		checks = append(checks, gateResult(gate.name, gate.check(), gate.finding))
	}
	if message.PasskeysSSM != "" {
		detail, err := publishReady(message.PasskeysSSM)
		checks = append(checks, publishResult(detail, err))
	}
	return cl.c.write(frame{Type: "passkey_checked", ID: message.ID, PasskeyChecks: checks})
}

func (u *localUsers) passkeyAdmin(cl *client, message frame) error {
	if message.Type == "passkey_revoke" {
		if err := u.adminCaller(cl); err != nil {
			return err
		}
		if err := u.passkeys.revoke(); err != nil {
			return err
		}
		u.resume.clear()
		u.host.logf("every passkey was revoked")
		return cl.c.write(frame{Type: "passkey_revoked", ID: message.ID})
	}
	for _, gate := range u.mintGates(cl) {
		if err := gate.check(); err != nil {
			return err
		}
	}
	code, ttl, err := u.passkeys.mintCode()
	if err != nil {
		return err
	}
	u.host.logf("an enrollment code was issued")
	return cl.c.write(frame{Type: "passkey_minted", ID: message.ID, EnrollCode: code[:4] + "-" + code[4:], ExpiresIn: int(ttl.Seconds())})
}
