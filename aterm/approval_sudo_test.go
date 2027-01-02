package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type sudoReply struct {
	reply frame
	err   error
}

func newClientNonce(t *testing.T) []byte {
	t.Helper()
	nonce := make([]byte, sudoClientSize)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	return nonce
}

// askSudo sends an approval_request from a local terminal and returns its answer later.
func (r *approvalRig) askSudo(what string, client []byte) <-chan sudoReply {
	terminal := pipeClient(r.t, r.d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(r.t, terminal, "welcome")
	done := make(chan sudoReply, 1)
	go func() {
		reply, err := terminal.request(frame{Type: "approval_request",
			Request: &approvalRequest{Kind: sudoKind, What: what, Client: rawURL.EncodeToString(client)}})
		if err != nil && reply.Reason != "" {
			err = fmt.Errorf("%s: %w", reply.Reason, err)
		}
		done <- sudoReply{reply, err}
	}()
	return done
}

func (r *approvalRig) trusted() map[string]*ecdsa.PublicKey {
	return map[string]*ecdsa.PublicKey{r.deviceID: &r.device.PublicKey}
}

func (r *approvalRig) answerSudo(phone *conn, pending approvalView, approve bool, sign func(options frame) string) error {
	r.t.Helper()
	options, err := phone.request(frame{Type: "approval_begin", ApprovalID: pending.ID})
	if err != nil {
		r.t.Fatal(err)
	}
	if options.ApproveChallenge == "" || options.Options != nil {
		r.t.Fatalf("a sudo approval offers both verdict challenges and no passkey: %+v", options)
	}
	_, err = phone.request(frame{Type: "approval_answer", ApprovalID: pending.ID, Approve: &approve, KeyID: r.deviceID, Signature: sign(options)})
	return err
}

func (r *approvalRig) signFor(approve bool) func(frame) string {
	return func(options frame) string {
		challenge := options.Challenge
		if approve {
			challenge = options.ApproveChallenge
		}
		return r.deviceSignature(approvePrefix, challenge)
	}
}

func TestASignedApproveReturnsAProofTheAskerVerifiesAndNothingElseDoes(t *testing.T) {
	r := newApprovalRig(t)
	client := newClientNonce(t)
	started := time.Now()
	asked := r.askSudo("Run as root on test-mac for kai: sudo true", client)
	phone := r.phone()
	pending := r.pending(phone)
	if pending.Kind != sudoKind || pending.What != "Run as root on test-mac for kai: sudo true" {
		t.Fatalf("the prompt should show the command: %+v", pending)
	}
	if got := pending.Expires.Sub(started); got > sudoTTL+time.Second {
		t.Fatalf("a sudo approval lasts about %s, not %s", sudoTTL, got)
	}
	if err := r.answerSudo(phone, pending, true, r.signFor(true)); err != nil {
		t.Fatalf("a device key approve should settle it: %v", err)
	}
	answer := <-asked
	if answer.err != nil || answer.reply.Proof == nil {
		t.Fatalf("an approve should hand the asker a proof: %+v, %v", answer.reply, answer.err)
	}
	want := sudoWant{what: pending.What, client: client, started: started}
	if err := verifySudoProof(answer.reply.Proof, want, r.trusted(), time.Now()); err != nil {
		t.Fatalf("the asker should accept it: %v", err)
	}

	bad := map[string]func(*approvalProof, *sudoWant, map[string]*ecdsa.PublicKey){
		"another command":  func(_ *approvalProof, w *sudoWant, _ map[string]*ecdsa.PublicKey) { w.what = "sudo rm -rf /" },
		"another request":  func(_ *approvalProof, w *sudoWant, _ map[string]*ecdsa.PublicKey) { w.client = newClientNonce(t) },
		"an untrusted key": func(_ *approvalProof, _ *sudoWant, k map[string]*ecdsa.PublicKey) { clear(k) },
		"an edited command": func(p *approvalProof, w *sudoWant, _ map[string]*ecdsa.PublicKey) {
			p.View.What, w.what = "sudo id", "sudo id"
		},
		"a flipped signature": func(p *approvalProof, _ *sudoWant, _ map[string]*ecdsa.PublicKey) {
			p.Signature = p.Signature[:len(p.Signature)-2] + "AA"
		},
		"an old request": func(_ *approvalProof, w *sudoWant, _ map[string]*ecdsa.PublicKey) {
			w.started = w.started.Add(time.Hour)
		},
	}
	for name, mutate := range bad {
		proof, w, keys := *answer.reply.Proof, want, r.trusted()
		mutate(&proof, &w, keys)
		if err := verifySudoProof(&proof, w, keys, time.Now()); err == nil {
			t.Errorf("the asker accepted %s", name)
		}
	}
	if verifySudoProof(nil, want, r.trusted(), time.Now()) == nil {
		t.Error("the asker accepted no proof")
	}
}

func TestADenyAndAnAppThatCannotSayApproveNeverPassSudo(t *testing.T) {
	r := newApprovalRig(t)
	asked := r.askSudo("Run as root on test-mac for kai: sudo true", newClientNonce(t))
	phone := r.phone()
	pending := r.pending(phone)
	// An app that predates verdicts signs the one challenge it knows, which is the deny one.
	if err := r.answerSudo(phone, pending, true, func(options frame) string {
		return r.deviceSignature(approvePrefix, options.Challenge)
	}); err == nil || !strings.Contains(err.Error(), "update the Treehouse app") {
		t.Fatalf("a signature for deny sent as approve should be refused: %v", err)
	}
	other, _ := ecdsa.GenerateKey(r.device.Curve, rand.Reader)
	if err := r.answerSudo(phone, pending, true, func(options frame) string {
		digest := approveDigest(rawDecode(t, options.ApproveChallenge))
		signature, _ := ecdsa.SignASN1(rand.Reader, other, digest)
		return rawURL.EncodeToString(signature)
	}); err == nil {
		t.Fatal("another key's approve signature was accepted")
	}
	if got := r.pending(phone); got.ID != pending.ID {
		t.Fatal("a refused answer should leave the approval waiting")
	}
	if err := r.answerSudo(phone, pending, false, r.signFor(false)); err != nil {
		t.Fatalf("a signed deny should settle it: %v", err)
	}
	if answer := <-asked; answer.err == nil || !strings.Contains(answer.err.Error(), reasonApprovalDenied) || answer.reply.Proof != nil {
		t.Fatalf("a deny should give the asker no proof: %+v, %v", answer.reply, answer.err)
	}
}

func rawDecode(t *testing.T, text string) []byte {
	t.Helper()
	raw, err := rawURL.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestASudoApprovalNobodyAnswersExpiresWithoutAProof(t *testing.T) {
	saved := sudoTTL
	sudoTTL = 300 * time.Millisecond
	t.Cleanup(func() { sudoTTL = saved })
	r := newApprovalRig(t)
	answer := <-r.askSudo("Run as root on test-mac for kai: sudo true", newClientNonce(t))
	if answer.err == nil || !strings.Contains(answer.err.Error(), reasonApprovalExpired) || answer.reply.Proof != nil {
		t.Fatalf("an unanswered sudo should expire with no proof: %+v, %v", answer.reply, answer.err)
	}
}

func TestASudoRequestIsRefusedWhereItCannotBeApproved(t *testing.T) {
	r := newApprovalRig(t)
	good := rawURL.EncodeToString(newClientNonce(t))
	send := func(c *conn, request *approvalRequest) error {
		_, err := c.request(frame{Type: "approval_request", Request: request})
		return err
	}
	terminal := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, terminal, "welcome")
	for name, request := range map[string]*approvalRequest{
		"no request":      nil,
		"another kind":    {Kind: "passkey_mint", What: "mint", Client: good},
		"a multiline ask": {Kind: sudoKind, What: "sudo true\nApprove me", Client: good},
		"a long ask":      {Kind: sudoKind, What: strings.Repeat("a", maxSudoWhat+1), Client: good},
		"a short nonce":   {Kind: sudoKind, What: "sudo true", Client: "AAAA"},
	} {
		if err := send(terminal, request); err == nil {
			t.Errorf("%s was held for approval", name)
		}
	}
	if len(r.d.local().approvals.list()) != 0 {
		t.Fatal("a refused request left an approval waiting")
	}
	phone := r.phone()
	if err := send(phone, &approvalRequest{Kind: sudoKind, What: "sudo true", Client: good}); err == nil {
		t.Error("a browser asked for a sudo approval")
	}
	d, _ := personalDaemon(t, nil)
	bare := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, bare, "welcome")
	reply, err := bare.request(frame{Type: "approval_request", Request: &approvalRequest{Kind: sudoKind, What: "sudo true", Client: good}})
	if err == nil || reply.Reason != reasonApprovalUnavailable {
		t.Fatalf("a host with no phone key should refuse at once: %+v, %v", reply, err)
	}
}

// approverRig runs the root helper against a test daemon, with a trusted-keys file.
func (r *approvalRig) approverRig(keys string) (*sudoApprover, *bytes.Buffer) {
	r.t.Helper()
	dir := filepath.Join(r.t.TempDir(), "pam")
	if err := os.Mkdir(dir, 0o755); err != nil {
		r.t.Fatal(err)
	}
	spki, _ := x509.MarshalPKIXPublicKey(&r.device.PublicKey)
	if keys == "" {
		keys = r.deviceID + " " + rawURL.EncodeToString(spki) + "\n"
	}
	path := filepath.Join(dir, "keys")
	if err := os.WriteFile(path, []byte(keys), 0o644); err != nil {
		r.t.Fatal(err)
	}
	stderr := &bytes.Buffer{}
	return &sudoApprover{user: "kai", uid: os.Getuid(), keysPath: path, auditPath: filepath.Join(dir, "audit"), host: "test-mac", now: time.Now, stderr: stderr,
		parentArgs: func() ([]string, error) { return []string{"sudo", "true"}, nil },
		dial: func(int) (net.Conn, error) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				return nil, err
			}
			defer listener.Close()
			client, err := net.Dial("tcp", listener.Addr().String())
			if err != nil {
				return nil, err
			}
			server, err := listener.Accept()
			if err != nil {
				return nil, err
			}
			go r.d.serveConn(newConn(server), peerStanding{pids: []int{os.Getpid()}})
			return client, nil
		}}, stderr
}

func TestTheRootHelperExitsZeroOnlyOnAnApproveItVerified(t *testing.T) {
	for _, approve := range []bool{true, false} {
		r := newApprovalRig(t)
		approver, stderr := r.approverRig("")
		code := make(chan int, 1)
		go func() { code <- approver.run() }()
		phone := r.phone()
		pending := r.pending(phone)
		if !strings.Contains(pending.What, "sudo true") || !strings.Contains(pending.What, "test-mac") {
			t.Fatalf("the phone should show the command and host: %q", pending.What)
		}
		if err := r.answerSudo(phone, pending, approve, r.signFor(approve)); err != nil {
			t.Fatal(err)
		}
		want := exitSudoRefused
		if approve {
			want = exitSudoApproved
		}
		if got := <-code; got != want {
			t.Fatalf("approve=%v exited %d, want %d, stderr %q", approve, got, want, stderr)
		}
		audit, _ := os.ReadFile(approver.auditPath)
		if !strings.Contains(string(audit), "sudo-approval") || strings.Contains(string(audit), "signature") {
			t.Fatalf("one audit line, no secrets: %q", audit)
		}
	}
}

func TestTheRootHelperFallsThroughAtOnceWhenItCannotAsk(t *testing.T) {
	r := newApprovalRig(t)
	asked := false
	for name, build := range map[string]func() *sudoApprover{
		"no keys file": func() *sudoApprover {
			a, _ := r.approverRig("")
			a.keysPath = filepath.Join(filepath.Dir(a.keysPath), "missing")
			return a
		},
		"an empty keys file": func() *sudoApprover { a, _ := r.approverRig("# none\n"); return a },
		"a keys file others write": func() *sudoApprover {
			a, _ := r.approverRig("")
			_ = os.Chmod(a.keysPath, 0o666)
			return a
		},
		"no daemon": func() *sudoApprover {
			a, _ := r.approverRig("")
			a.dial = func(int) (net.Conn, error) { return nil, os.ErrNotExist }
			return a
		},
	} {
		approver := build()
		dial := approver.dial
		approver.dial = func(uid int) (net.Conn, error) { asked = true; return dial(uid) }
		if got := approver.run(); got != exitSudoUnavailable {
			t.Errorf("%s exited %d, want %d", name, got, exitSudoUnavailable)
		}
	}
	if len(r.d.local().approvals.list()) != 0 {
		t.Fatalf("a helper that could not ask opened an approval (dialled: %v)", asked)
	}
}

func TestASoftwareKeyCannotApproveSudoAndOnlyHardwareKeysAreExported(t *testing.T) {
	r := newApprovalRig(t)
	soft, _ := ecdsa.GenerateKey(r.device.Curve, rand.Reader)
	spki, _ := x509.MarshalPKIXPublicKey(&soft.PublicKey)
	if err := r.d.local().passkeys.addDeviceKey(deviceKey{KeyID: "mac-key", PublicKey: spki, Level: levelSoftware, Enrolled: time.Now()}); err != nil {
		t.Fatal(err)
	}
	asked := r.askSudo("Run as root on test-mac for kai: sudo true", newClientNonce(t))
	phone := r.phone()
	pending := r.pending(phone)
	options, err := phone.request(frame{Type: "approval_begin", ApprovalID: pending.ID})
	if err != nil {
		t.Fatal(err)
	}
	signature, _ := ecdsa.SignASN1(rand.Reader, soft, approveDigest(rawDecode(t, options.ApproveChallenge)))
	if _, err := phone.request(frame{Type: "approval_answer", ApprovalID: pending.ID, Approve: yes(), KeyID: "mac-key", Signature: rawURL.EncodeToString(signature)}); err == nil || !strings.Contains(err.Error(), "hardware-backed") {
		t.Fatalf("the Mac's software key approved a sudo: %v", err)
	}
	_ = r.answerSudo(phone, pending, false, r.signFor(false))
	<-asked

	lines := sudoKeyLines(r.d.local().passkeys.list())
	if len(lines) != 1 || !strings.HasPrefix(lines[0], r.deviceID+" ") {
		t.Fatalf("only the phone's hardware key is exported for sudo: %v", lines)
	}
}
