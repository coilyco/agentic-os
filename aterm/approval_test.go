package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// approvalRig is a personal host that sends a mint to approval, holding one software
// passkey and one device key.
type approvalRig struct {
	t         *testing.T
	d         *daemon
	key       *softKey
	device    *ecdsa.PrivateKey
	deviceID  string
	presences *presenceStub
}

func newApprovalRig(t *testing.T) *approvalRig {
	t.Helper()
	d, stub := personalDaemon(t, nil)
	r := &approvalRig{t: t, d: d, key: newSoftKey(t), presences: stub, deviceID: "phone-key"}
	code := mintCode(t, d)
	enrolling := pipeClient(t, d, peerStanding{web: true, remote: true})
	nextFrame(t, enrolling, "welcome")
	begin, err := enrolling.request(frame{Type: "passkey_enroll_begin", EnrollCode: code})
	if err != nil {
		t.Fatal(err)
	}
	if done, err := enrolling.request(frame{Type: "passkey_enroll_finish", Credential: r.key.register(begin.Options)}); err != nil || done.Type != "passkey_enrolled" {
		t.Fatalf("enroll the approving passkey: %+v, %v", done, err)
	}
	if r.device, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
		t.Fatal(err)
	}
	spki, _ := x509.MarshalPKIXPublicKey(&r.device.PublicKey)
	if err := d.local().passkeys.addDeviceKey(deviceKey{KeyID: r.deviceID, PublicKey: spki, Level: "strongbox", Enrolled: time.Now()}); err != nil {
		t.Fatal(err)
	}
	d.local().approveEnrollments = true
	return r
}

// mintInBackground asks for a code from a terminal and hands back its answer later.
func (r *approvalRig) mintInBackground() <-chan error {
	terminal := pipeClient(r.t, r.d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(r.t, terminal, "welcome")
	done := make(chan error, 1)
	go func() {
		reply, err := terminal.request(frame{Type: "passkey_mint"})
		if err == nil && reply.Type != "passkey_minted" {
			err = fmt.Errorf("mint answered %s", reply.Type)
		}
		if err != nil && reply.Reason != "" {
			err = fmt.Errorf("%s: %w", reply.Reason, err)
		}
		done <- err
	}()
	return done
}

// pending waits for the one open approval and returns it.
func (r *approvalRig) pending(phone *conn) approvalView {
	r.t.Helper()
	for range 100 {
		reply, err := phone.request(frame{Type: "approvals"})
		if err != nil {
			r.t.Fatal(err)
		}
		if len(reply.Approvals) == 1 {
			return reply.Approvals[0]
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.t.Fatal("no approval opened")
	return approvalView{}
}

func (r *approvalRig) phone() *conn {
	phone := pipeClient(r.t, r.d, peerStanding{web: true, remote: true})
	nextFrame(r.t, phone, "welcome")
	return phone
}

// watcher is a client that only subscribes, so it needs no unlock of its own.
func (r *approvalRig) watcher() *conn {
	watcher := pipeClient(r.t, r.d, peerStanding{web: true})
	nextFrame(r.t, watcher, "welcome")
	return watcher
}

func (r *approvalRig) deviceSignature(prefix string, challenge string) string {
	raw, err := rawURL.DecodeString(challenge)
	if err != nil {
		r.t.Fatal(err)
	}
	digest := sha256.Sum256(append(append([]byte(prefix), 0), raw...))
	signature, err := ecdsa.SignASN1(rand.Reader, r.device, digest[:])
	if err != nil {
		r.t.Fatal(err)
	}
	return rawURL.EncodeToString(signature)
}

func TestAnEnrolledPasskeyApprovesTheNextMintOnAPersonalHost(t *testing.T) {
	r := newApprovalRig(t)
	before := len(r.presences.asked())
	minted := r.mintInBackground()
	phone := r.phone()
	pending := r.pending(phone)
	if pending.Kind != "passkey_mint" || pending.Host != "test-mac" || pending.Asker == "" {
		t.Fatalf("the approval should say what, where and who: %+v", pending)
	}
	options, err := phone.request(frame{Type: "approval_begin", ApprovalID: pending.ID})
	if err != nil {
		t.Fatal(err)
	}
	if challengeOf(t, options.Options) != options.Challenge {
		t.Fatalf("the passkey should sign the approval's own challenge: %s vs %s", challengeOf(t, options.Options), options.Challenge)
	}
	settled, err := phone.request(frame{Type: "approval_answer", ApprovalID: pending.ID, Approve: yes(), Credential: r.key.assert(options.Options)})
	if err != nil || settled.Type != "approval_settled" {
		t.Fatalf("a signed approval should settle it: %+v, %v", settled, err)
	}
	if err := <-minted; err != nil {
		t.Fatalf("an approved mint should mint: %v", err)
	}
	if after := len(r.presences.asked()); after != before {
		t.Fatal("with a key enrolled and approval on, the mint should not ask Touch ID")
	}
}

func TestAForgedOrUnsignedAnswerLeavesTheApprovalWaitingAndADenyMintsNothing(t *testing.T) {
	r := newApprovalRig(t)
	minted := r.mintInBackground()
	phone := r.phone()
	pending := r.pending(phone)
	options, err := phone.request(frame{Type: "approval_begin", ApprovalID: pending.ID})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := phone.request(frame{Type: "approval_answer", ApprovalID: pending.ID, Approve: yes()}); err == nil {
		t.Error("an unsigned yes was accepted")
	}
	// An unlock assertion is over another challenge and a ceremony of another kind.
	unlock, err := phone.request(frame{Type: "passkey_assert_begin"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := phone.request(frame{Type: "approval_answer", ApprovalID: pending.ID, Approve: yes(), Credential: r.key.assert(unlock.Options)}); err == nil {
		t.Error("an unlock assertion was accepted as an approval")
	}
	// A device key signing under the unlock prefix proves nothing about this approval.
	if _, err := phone.request(frame{Type: "approval_answer", ApprovalID: pending.ID, Approve: yes(), KeyID: r.deviceID,
		Signature: r.deviceSignature(assertPrefix, options.Challenge)}); err == nil {
		t.Error("an unlock-prefixed device signature was accepted as an approval")
	}
	if _, err := phone.request(frame{Type: "approval_answer", ApprovalID: pending.ID, Approve: yes(), KeyID: "not-enrolled",
		Signature: r.deviceSignature(approvePrefix, options.Challenge)}); err == nil {
		t.Error("an unenrolled key's signature was accepted")
	}
	if seat := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}}); true {
		nextFrame(t, seat, "welcome")
		if _, err := seat.request(frame{Type: "approval_answer", ApprovalID: pending.ID, Approve: yes()}); err == nil {
			t.Error("a terminal answered an approval")
		}
	}
	if got := r.pending(phone); got.ID != pending.ID {
		t.Fatalf("every forgery should leave the approval waiting: %+v", got)
	}

	if _, err := phone.request(frame{Type: "approval_answer", ApprovalID: pending.ID, Approve: no(), KeyID: r.deviceID,
		Signature: r.deviceSignature(approvePrefix, options.Challenge)}); err != nil {
		t.Fatalf("a signed deny should settle it: %v", err)
	}
	if err := <-minted; err == nil || !strings.Contains(err.Error(), reasonApprovalDenied) {
		t.Fatalf("a denied mint should be refused as denied: %v", err)
	}
	if r.d.local().passkeys.code != "" {
		t.Fatal("a denied mint left a code")
	}
}

func TestAnUnansweredApprovalExpiresAndMintsNothing(t *testing.T) {
	saved := approvalTTL
	approvalTTL = 300 * time.Millisecond
	t.Cleanup(func() { approvalTTL = saved })
	r := newApprovalRig(t)
	if err := <-r.mintInBackground(); err == nil || !strings.Contains(err.Error(), reasonApprovalExpired) {
		t.Fatalf("an unanswered mint should expire: %v", err)
	}
	if r.d.local().passkeys.code != "" {
		t.Fatal("an expired mint left a code")
	}
	if len(r.d.local().approvals.list()) != 0 {
		t.Fatal("an expired approval is still listed")
	}
}

func TestWithoutTheOptionAPersonalHostStillAsksTouchID(t *testing.T) {
	r := newApprovalRig(t)
	r.d.local().approveEnrollments = false
	before := len(r.presences.asked())
	if err := <-r.mintInBackground(); err != nil {
		t.Fatalf("Touch ID passes in this rig, so the mint should mint: %v", err)
	}
	if len(r.presences.asked()) != before+1 || len(r.d.local().approvals.list()) != 0 {
		t.Fatal("with approval off the mint should ask Touch ID and open no approval")
	}
}

// A subscribed client learns of an approval as it opens and as it settles, and one that
// subscribes while it waits is told at once, so the prompt needs no polling.
func TestSubscribedClientsHearAnApprovalOpenAndSettle(t *testing.T) {
	r := newApprovalRig(t)
	watcher := r.watcher()
	if _, err := watcher.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
		t.Fatal(err)
	}
	minted := r.mintInBackground()
	opened := nextFrame(t, watcher, "approvals")
	if len(opened.Approvals) != 1 {
		t.Fatalf("an opened approval should be announced: %+v", opened.Approvals)
	}
	late := r.watcher()
	if _, err := late.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
		t.Fatal(err)
	}
	if replay := nextFrame(t, late, "approvals"); len(replay.Approvals) != 1 || replay.Approvals[0].ID != opened.Approvals[0].ID {
		t.Fatalf("a late subscriber should be told what waits: %+v", replay.Approvals)
	}
	options, err := r.phone().request(frame{Type: "approval_begin", ApprovalID: opened.Approvals[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	answer := r.phone()
	if _, err := answer.request(frame{Type: "approval_answer", ApprovalID: opened.Approvals[0].ID, Approve: no(), KeyID: r.deviceID,
		Signature: r.deviceSignature(approvePrefix, options.Challenge)}); err != nil {
		t.Fatal(err)
	}
	if settled := nextFrame(t, watcher, "approvals"); len(settled.Approvals) != 0 {
		t.Fatalf("a settled approval should leave an empty list: %+v", settled.Approvals)
	}
	receive(t, minted, "minted approval")
}
