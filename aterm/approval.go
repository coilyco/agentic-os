package main

import (
	"cmp"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

// An approval is a guarded action an enrolled key must sign for. COI-3960, COI-4014,
// references/passkey-replica.md
const (
	approvalFeature     = "approval"
	maxPendingApprovals = 8
	// approvePrefix and a zero byte lead what a device key signs, so an unlock signature
	// over the same bytes can never stand for an approval.
	approvePrefix = "treehouse-approve-v1"

	reasonApprovalDenied  = "approval_denied"
	reasonApprovalExpired = "approval_expired"
)

// approvalTTL is how long a request waits. A test shortens it.
var approvalTTL = 5 * time.Minute

// approvalView is what a client is shown and what the challenge covers.
type approvalView struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	What    string    `json:"what"`
	Host    string    `json:"host"`
	Asker   string    `json:"asker"`
	Expires time.Time `json:"expires"`
}

type approval struct {
	approvalView
	nonce, client []byte
	settled       chan struct{}
	approved      bool
	proof         *approvalProof
}

// approvalChallenge is the SHA-256 of every shown field and the nonces, so a signature
// approves exactly what the prompt said. A verdict and a client nonce bind a sudo answer.
func approvalChallenge(view approvalView, nonce, client []byte, verdict string) []byte {
	canonical, _ := json.Marshal(struct {
		View    approvalView `json:"view"`
		Nonce   []byte       `json:"nonce"`
		Client  []byte       `json:"client,omitempty"`
		Verdict string       `json:"verdict,omitempty"`
	}{view, nonce, client, verdict})
	sum := sha256.Sum256(canonical)
	return sum[:]
}

func (a *approval) challenge() []byte { return approvalChallenge(a.approvalView, a.nonce, nil, "") }

type approvalStore struct {
	mu      sync.Mutex
	pending map[string]*approval
	now     func() time.Time
}

func newApprovalStore() *approvalStore {
	return &approvalStore{pending: map[string]*approval{}, now: time.Now}
}

func (s *approvalStore) open(kind, what, host, asker string, ttl time.Duration, client []byte) (*approval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropExpired()
	if len(s.pending) >= maxPendingApprovals {
		return nil, fmt.Errorf("%d approvals are already waiting, so no more are opened", maxPendingApprovals)
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	a := &approval{
		approvalView: approvalView{ID: randomID(8), Kind: kind, What: what, Host: host, Asker: asker, Expires: s.now().Add(ttl).UTC()},
		nonce:        nonce,
		client:       client,
		settled:      make(chan struct{}),
	}
	s.pending[a.ID] = a
	return a, nil
}

// dropExpired forgets requests past their time. The caller holds mu.
func (s *approvalStore) dropExpired() {
	for id, a := range s.pending {
		if !s.now().Before(a.Expires) {
			delete(s.pending, id)
		}
	}
}

func (s *approvalStore) get(id string) (*approval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropExpired()
	if a, ok := s.pending[id]; ok {
		return a, nil
	}
	return nil, withReason(reasonApprovalExpired, errors.New("no approval with that id is waiting, it was settled or it expired"))
}

// settle answers a request once. A second answer finds it gone.
func (s *approvalStore) settle(id string, approved bool, proof *approvalProof) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.pending[id]
	if !ok {
		return withReason(reasonApprovalExpired, errors.New("no approval with that id is waiting, it was settled or it expired"))
	}
	delete(s.pending, id)
	a.approved, a.proof = approved, proof
	close(a.settled)
	return nil
}

func (s *approvalStore) list() []approvalView {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropExpired()
	views := make([]approvalView, 0, len(s.pending))
	for _, a := range s.pending {
		views = append(views, a.approvalView)
	}
	return views
}

// awaitApproval holds a guarded action until an enrolled key signs for it, then reports
// the answer. Nothing is done on a denial or an expiry.
func (u *localUsers) awaitApproval(cl *client, kind, what string) error {
	_, err := u.holdApproval(cl, kind, what, approvalTTL, nil)
	return err
}

// holdApproval is awaitApproval handing back the settled request, for a caller that
// passes its proof on.
func (u *localUsers) holdApproval(cl *client, kind, what string, ttl time.Duration, client []byte) (*approval, error) {
	who := "an unnamed process"
	if u.host.callers != nil {
		who = u.host.callers(cl.pids)
	}
	host := cmp.Or(u.name, hostName())
	a, err := u.approvals.open(kind, what, host, who, ttl, client)
	if err != nil {
		return nil, err
	}
	u.host.logf("approval %s opened for %s asked by %s", a.ID, kind, who)
	u.announceApprovals()
	if u.push.enabled() {
		u.pushFanOut(pushPayload{Kind: "approval", Title: host + ": approve " + kind + "?",
			Body: what + ", asked by " + who + ".", Tag: "treehouse-approval-" + a.ID}, nil)
	}
	wait := time.Until(a.Expires)
	select {
	case <-a.settled:
	case <-time.After(wait):
		_ = u.approvals.settle(a.ID, false, nil)
		u.announceApprovals()
		u.host.logf("approval %s expired, so nothing changed", a.ID)
		return nil, withReason(reasonApprovalExpired, errors.New("no enrolled device answered the approval in time, so nothing changed"))
	}
	if !a.approved {
		u.host.logf("approval %s was denied, so nothing changed", a.ID)
		return nil, withReason(reasonApprovalDenied, errors.New("an enrolled device denied it, so nothing changed"))
	}
	u.host.logf("approval %s was approved", a.ID)
	return a, nil
}

// approvalFrame answers the approval frames from a browser or the app. Only a signature
// by an enrolled key settles a request, and a seat's token never does.
func (u *localUsers) approvalFrame(cl *client, message frame) error {
	if message.Type == "approval_request" {
		return u.approvalRequestFrame(cl, message)
	}
	if !cl.web {
		return withExit(exitUsage, errors.New("an approval is answered from the treehouse client or app"))
	}
	switch message.Type {
	case "approvals":
		return cl.c.write(frame{Type: "approvals", ID: message.ID, Approvals: u.approvals.list()})
	case "approval_begin":
		a, err := u.approvals.get(message.ApprovalID)
		if err != nil {
			return err
		}
		reply := frame{Type: "approval_options", ID: message.ID, ApprovalID: a.ID,
			Challenge: rawURL.EncodeToString(a.challenge())}
		if a.Kind == sudoKind {
			return cl.c.write(a.sudoOptions(reply))
		}
		if u.passkeys.enrolled() {
			assertion, session, err := u.passkeys.beginAssert(webauthn.WithChallenge(a.challenge()))
			if err != nil {
				return err
			}
			if reply.Options, err = json.Marshal(assertion); err != nil {
				return err
			}
			cl.ceremony = &passkeyCeremony{kind: "approve:" + a.ID, data: *session}
		}
		return cl.c.write(reply)
	}
	if message.Approve == nil {
		return withExit(exitUsage, errors.New("approval_answer carries approve, true or false"))
	}
	a, err := u.approvals.get(message.ApprovalID)
	if err != nil {
		return err
	}
	approve, proof, err := u.checkedAnswer(cl, a, message)
	if err != nil {
		u.host.logf("an answer to approval %s did not verify: %v", a.ID, err)
		return withExit(exitUsage, err)
	}
	if err := u.approvals.settle(a.ID, approve, proof); err != nil {
		return err
	}
	u.announceApprovals()
	return cl.c.write(frame{Type: "approval_settled", ID: message.ID, ApprovalID: a.ID, Approve: &approve})
}

// verifyApproval checks an assertion from approval_begin, or a device key signature over
// the prefixed challenge. A deny needs the same proof as an approve.
func (u *localUsers) verifyApproval(cl *client, a *approval, message frame) error {
	if len(message.Credential) > 0 {
		ceremony := cl.ceremony
		cl.ceremony = nil
		if ceremony == nil || ceremony.kind != "approve:"+a.ID {
			return errors.New("no approval ceremony is open on this connection, send approval_begin first")
		}
		return u.passkeys.finishAssert(ceremony.data, message.Credential)
	}
	if message.KeyID == "" || message.Signature == "" {
		return errors.New("an answer is signed by an enrolled passkey or device key")
	}
	held, ok := u.passkeys.findDeviceKey(message.KeyID)
	if !ok {
		return withReason(reasonDeviceKeyGone, errors.New("that device key is not enrolled here"))
	}
	pub, err := parsePublicKey(held.PublicKey)
	if err != nil {
		return err
	}
	signature, err := rawURL.DecodeString(message.Signature)
	if err != nil {
		return errors.New("signature is not base64url")
	}
	digest := sha256.Sum256(append(append([]byte(approvePrefix), 0), a.challenge()...))
	if !ecdsa.VerifyASN1(pub, digest[:], signature) {
		return errors.New("that signature does not cover this approval")
	}
	return nil
}

// enrolledAny is whether any key could sign an approval: a passkey or a device key.
func (s *passkeyStore) enrolledAny() bool { return s.enrolled() || s.deviceKeyEnrolled() }

// announceApprovals pushes what waits to subscribed clients, so a prompt opens and closes
// without polling. An approvals frame with no list means none wait.
func (u *localUsers) announceApprovals() {
	if u.host.toClients != nil {
		u.host.toClients(frame{Type: "approvals", Approvals: u.approvals.list()})
	}
}

func (u *localUsers) PendingApprovals() []approvalView { return u.approvals.list() }
