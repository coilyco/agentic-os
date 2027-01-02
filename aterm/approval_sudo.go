package main

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// A sudo approval asks Kai's phone to allow one sudo. The root asker verifies the answer
// itself, as any process of hers could fake the daemon. references/sudo-approval.md
const (
	sudoKind       = "sudo"
	maxSudoWhat    = 300
	sudoClientSize = 32

	reasonApprovalUnavailable = "approval_unavailable"
)

// sudoTTL is how long a phone has to answer. A test shortens it.
var sudoTTL = 60 * time.Second

// approvalRequest is what a local client asks for. Client is a fresh base64url nonce the
// asker chose, folded into the challenge so an old signature never answers a new ask.
type approvalRequest struct {
	Kind   string `json:"kind"`
	What   string `json:"what"`
	Client string `json:"client"`
}

// approvalProof is the signed answer a sudo asker verifies for itself.
type approvalProof struct {
	View      approvalView `json:"view"`
	Nonce     string       `json:"nonce"`
	Client    string       `json:"client"`
	KeyID     string       `json:"key_id"`
	Signature string       `json:"signature"`
}

// hardwareKey is a key attested by Android's secure hardware. The Mac's own software key
// is not one, since any process of Kai's could use it.
func hardwareKey(level string) bool { return level == "strongbox" || level == "tee" }

// approveDigest is what a device key signs: the prefix, a zero byte and the challenge.
func approveDigest(challenge []byte) []byte {
	sum := sha256.Sum256(append(append([]byte(approvePrefix), 0), challenge...))
	return sum[:]
}

// sudoOptions adds both verdict challenges to an approval_begin reply. Challenge is the
// deny one, so a phone that predates the verdict can only ever deny.
func (a *approval) sudoOptions(reply frame) frame {
	reply.Challenge = rawURL.EncodeToString(approvalChallenge(a.approvalView, a.nonce, a.client, "deny"))
	reply.ApproveChallenge = rawURL.EncodeToString(approvalChallenge(a.approvalView, a.nonce, a.client, "approve"))
	return reply
}

// approvalRequestFrame holds one sudo approval for a terminal on this host and answers
// with the proof. Anything short of a signed approve is an error the asker falls through.
func (u *localUsers) approvalRequestFrame(cl *client, message frame) error {
	if cl.web || cl.remote || cl.brokered {
		return withExit(exitUsage, errors.New("a sudo approval is asked by a process on this host"))
	}
	request := message.Request
	if request == nil || request.Kind != sudoKind {
		return withExit(exitUsage, errors.New("approval_request asks for kind sudo"))
	}
	if !u.personalHost() || !u.passkeys.deviceKeyEnrolled() {
		return withReason(reasonApprovalUnavailable, errors.New("no phone key is enrolled on this host to approve"))
	}
	what := strings.TrimSpace(request.What)
	if what == "" || len([]rune(what)) > maxSudoWhat || strings.ContainsFunc(what, unicode.IsControl) {
		return withExit(exitUsage, fmt.Errorf("what is one line of up to %d characters", maxSudoWhat))
	}
	client, err := rawURL.DecodeString(request.Client)
	if err != nil || len(client) != sudoClientSize {
		return withExit(exitUsage, fmt.Errorf("client is %d random bytes, base64url", sudoClientSize))
	}
	a, err := u.holdApproval(cl, sudoKind, what, sudoTTL, client)
	if err != nil {
		return err
	}
	return cl.c.write(frame{Type: "approval_result", ID: message.ID, ApprovalID: a.ID, Proof: a.proof})
}

// checkedAnswer verifies an approval_answer and returns the verdict it stands for. A
// sudo answer reads its verdict from which challenge was signed.
func (u *localUsers) checkedAnswer(cl *client, a *approval, message frame) (bool, *approvalProof, error) {
	if a.Kind != sudoKind {
		return *message.Approve, nil, u.verifyApproval(cl, a, message)
	}
	if len(message.Credential) > 0 || message.KeyID == "" || message.Signature == "" {
		return false, nil, errors.New("a sudo approval is signed by the phone's device key")
	}
	held, ok := u.passkeys.findDeviceKey(message.KeyID)
	if !ok {
		return false, nil, withReason(reasonDeviceKeyGone, errors.New("that device key is not enrolled here"))
	}
	if !hardwareKey(held.Level) {
		return false, nil, errors.New("a sudo approval is signed by a hardware-backed phone key")
	}
	pub, err := parsePublicKey(held.PublicKey)
	if err != nil {
		return false, nil, err
	}
	signature, err := rawURL.DecodeString(message.Signature)
	if err != nil {
		return false, nil, errors.New("signature is not base64url")
	}
	approve := ecdsa.VerifyASN1(pub, approveDigest(approvalChallenge(a.approvalView, a.nonce, a.client, "approve")), signature)
	deny := ecdsa.VerifyASN1(pub, approveDigest(approvalChallenge(a.approvalView, a.nonce, a.client, "deny")), signature)
	switch {
	case !approve && !deny:
		return false, nil, errors.New("that signature does not cover this approval")
	case approve != *message.Approve:
		return false, nil, errors.New("the signature says the other answer, so update the Treehouse app")
	case !approve:
		return false, nil, nil
	}
	return true, &approvalProof{View: a.approvalView, Nonce: rawURL.EncodeToString(a.nonce), Client: rawURL.EncodeToString(a.client),
		KeyID: message.KeyID, Signature: message.Signature}, nil
}

// sudoWant is what the asker checks a proof against, none of it taken from the daemon.
type sudoWant struct {
	what    string
	client  []byte
	started time.Time
}

// verifySudoProof is the one check that lets sudo through. The proof must be a device
// key's signature over the approve challenge of the exact view this asker requested.
func verifySudoProof(proof *approvalProof, want sudoWant, trusted map[string]*ecdsa.PublicKey, now time.Time) error {
	if proof == nil {
		return errors.New("the daemon sent no proof")
	}
	if proof.View.Kind != sudoKind || proof.View.What != want.what {
		return errors.New("the proof is for another request")
	}
	client, err := rawURL.DecodeString(proof.Client)
	if err != nil || len(client) != sudoClientSize || subtle.ConstantTimeCompare(client, want.client) != 1 {
		return errors.New("the proof does not carry this request's nonce")
	}
	nonce, err := rawURL.DecodeString(proof.Nonce)
	if err != nil || len(nonce) == 0 {
		return errors.New("the proof has no daemon nonce")
	}
	if proof.View.Expires.Before(want.started) || proof.View.Expires.After(want.started.Add(sudoTTL+5*time.Second)) || now.After(proof.View.Expires.Add(2*time.Second)) {
		return errors.New("the proof is outside this request's time")
	}
	pub, ok := trusted[proof.KeyID]
	if !ok {
		return errors.New("the proof is signed by a key this host does not trust for sudo")
	}
	signature, err := rawURL.DecodeString(proof.Signature)
	if err != nil {
		return errors.New("the proof's signature is not base64url")
	}
	if !ecdsa.VerifyASN1(pub, approveDigest(approvalChallenge(proof.View, nonce, client, "approve")), signature) {
		return errors.New("the proof's signature does not cover an approve of this request")
	}
	return nil
}
