package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// renewBefore is how long before expiry the daemon renews, and a redial renews inside it.
var renewBefore = 10 * time.Minute

// renewRetry paces a failed renewal. The certificate lasts an hour, so it tries often.
var renewRetry = 30 * time.Second

// accountsPoster posts a JSON body to accounts and decodes the reply. A non-2xx reply
// becomes an error carrying treehouse.error.v1's message.
func accountsPoster(base string) func(ctx context.Context, path string, body, out any) error {
	return func(ctx context.Context, path string, body, out any) error {
		return postAccounts(ctx, strings.TrimRight(base, "/")+path, body, out)
	}
}

func postAccounts(ctx context.Context, address string, body, out any) error {
	if !strings.HasPrefix(address, "https://") && !isLoopbackURL(address) {
		return errors.New("accounts must be https")
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		var e struct{ Error, Message string }
		_ = json.Unmarshal(data, &e)
		return fmt.Errorf("accounts answered %d %s %s", resp.StatusCode, e.Error, e.Message)
	}
	return json.Unmarshal(data, out)
}

func isLoopbackURL(address string) bool {
	rest, ok := strings.CutPrefix(address, "http://")
	if !ok {
		return false
	}
	host, _, _ := strings.Cut(rest, "/")
	return isLoopbackHost(host)
}

// certReply is accounts' answer to an enrollment or a renewal.
type certReply struct {
	DaemonID  string `json:"daemon_id"`
	Cert      string `json:"cert"`
	ExpiresIn int    `json:"expires_in"`
}

func (l *brokerLink) currentCert() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cert
}

// certExpiry reads exp from the certificate this daemon holds, which was verified when
// it was loaded or renewed.
func (l *brokerLink) certExpiry() time.Time { return certExpiry(l.currentCert()) }

func certExpiry(cert string) time.Time {
	c, ok := certClaims(cert)
	if !ok {
		return time.Time{}
	}
	return time.Unix(c.Exp, 0)
}

// certName is the host name a certificate carries, accounts' name at issue.
func certName(cert string) string {
	c, _ := certClaims(cert)
	return c.Name
}

type unverifiedClaims struct {
	Exp  int64
	Name string
}

// certClaims reads a certificate already verified when it was loaded or reissued.
func certClaims(cert string) (unverifiedClaims, bool) {
	var c unverifiedClaims
	parts := strings.Split(cert, ".")
	if len(parts) != 3 {
		return c, false
	}
	raw, err := rawURL.DecodeString(parts[1])
	if err != nil || json.Unmarshal(raw, &c) != nil {
		return unverifiedClaims{}, false
	}
	return c, true
}

// renew trades the certificate for a new one at accounts, which takes a lapsed one on a
// good proof.
func (l *brokerLink) renew(ctx context.Context) error {
	return l.reissue(ctx, "/v1/daemons/renew", nil)
}

// reissue trades a proof for a certificate that must verify and name this daemon and
// owner. certMu keeps a renewal from landing after a rename with the old name.
func (l *brokerLink) reissue(ctx context.Context, path string, extra map[string]string) error {
	l.certMu.Lock()
	defer l.certMu.Unlock()
	proof, err := signDaemonProof(l.key, "treehouse-accounts", "", time.Now())
	if err != nil {
		return err
	}
	body := map[string]string{"cert": l.currentCert(), "proof": proof}
	for k, v := range extra {
		body[k] = v
	}
	var reply certReply
	if err := l.post(ctx, path, body, &reply); err != nil {
		return err
	}
	identity, err := loadDaemonIdentity(ctx, l.keys, l.accounts, reply.Cert, time.Now(), false)
	if err != nil {
		return err
	}
	if identity != l.identity {
		return errors.New("accounts renewed a certificate for another daemon")
	}
	if err := writeFileAtomic(l.certPath, []byte(strings.TrimSpace(reply.Cert)+"\n"), 0o600); err != nil {
		return err
	}
	l.mu.Lock()
	l.cert = strings.TrimSpace(reply.Cert)
	l.mu.Unlock()
	l.d.logf("Treehouse issued a new daemon certificate")
	return nil
}

// writeFileAtomic replaces path with data through a temp file beside it.
func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-"+filepath.Base(path))
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// renewLoop renews ahead of expiry for as long as the link lives, and tells the broker.
func (s *brokerSession) renewLoop(ctx context.Context) {
	for {
		wait := max(time.Until(s.link.certExpiry())-renewBefore, 0)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		if err := s.link.renew(ctx); err != nil {
			s.link.d.logf("could not renew the Treehouse daemon certificate: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(renewRetry):
			}
			continue
		}
		if err := s.send(ctx, brokerMsg{Type: "treehouse.reg.cert.v1", Cert: s.link.currentCert()}); err != nil {
			return
		}
	}
}

// eventState is what emit will do with an event of this kind. The broker sends no
// receipt, so brokerSent is handed to the link, not what the broker did next.
func (l *brokerLink) eventState(kind string) string {
	if l.sendEvent != nil {
		return brokerSent
	}
	l.mu.Lock()
	s := l.cur
	l.mu.Unlock()
	switch {
	case s == nil:
		return brokerNoLink
	case kind == "notify" && !s.notifyKind:
		return brokerUnsupported
	}
	return brokerSent
}

// emit tells the broker a seat is waiting. With no link up the event is dropped, and the
// broker's reachable push covers the return.
func (l *brokerLink) emit(e waitEvent) {
	msg := brokerMsg{Type: "treehouse.reg.event.v1", Kind: e.Kind, SessionName: e.Session, Role: e.Role, Identity: e.Identity,
		Title: e.Title, Body: e.Body, Page: e.Page, Note: e.Note}
	// The question leaves the daemon only for an ask, and only when the owner turned it on.
	// The setting is read here, per event, so a change applies to the next one.
	if e.Kind == "ask" && l.settings != nil && l.settings.Bool(l.identity.Owner, settingPushQuestionText, false) {
		msg.Question = firstChars(e.Question, questionChars)
	}
	if l.sendEvent != nil {
		l.sendEvent(msg)
		return
	}
	l.mu.Lock()
	s := l.cur
	l.mu.Unlock()
	if s == nil {
		return
	}
	msg = noteForBroker(msg, s.noteKind)
	msg = noteIDForBroker(msg, s.notifyNote)
	// A broker that does not read notify would end the link on it.
	if msg.Kind == "notify" && !s.notifyKind {
		l.d.logf("no phone push for a notify: the Treehouse broker does not read it")
		return
	}
	go func() {
		defer l.d.guard("broker event")
		_ = s.send(context.Background(), msg)
	}()
}

// noteIDForBroker drops a notify's id for a broker without notify-note, which would
// end the link on a member it does not know.
func noteIDForBroker(msg brokerMsg, notifyNote bool) brokerMsg {
	if !notifyNote {
		msg.Note = ""
	}
	return msg
}

// noteForBroker cuts a note to a notify for a broker without note-event, which would end
// the link on a note. The tap still opens the app, where the note is whole.
func noteForBroker(msg brokerMsg, noteKind bool) brokerMsg {
	if msg.Kind == "note" && !noteKind {
		msg.Kind, msg.Title, msg.Body = "notify", firstChars(msg.Title, maxNotifyTitle), firstChars(msg.Body, notifyBodyChars)
	}
	return msg
}

// emitEnroll tells the broker of a passkey store change, to push the phone.
// A broker whose ready lacks enroll-event would end the link on it, so it is skipped.
func (l *brokerLink) emitEnroll(event string, at time.Time) {
	msg := brokerMsg{Type: "treehouse.reg.enroll.v1", Event: event, At: at.Unix()}
	l.mu.Lock()
	s := l.cur
	l.mu.Unlock()
	switch {
	case s == nil:
		l.d.logf("no broker enrollment event for %s: the Treehouse broker link is down", event)
		return
	case !s.enrollEvent:
		l.d.logf("no broker enrollment event for %s: the Treehouse broker does not read it", event)
		return
	}
	go func() {
		defer l.d.guard("broker enrollment event")
		if err := s.send(context.Background(), msg); err != nil {
			l.d.logf("could not send the broker enrollment event for %s: %v", event, err)
			return
		}
		l.d.logf("sent the Treehouse broker an enrollment event for %s", event)
	}()
}

// watchSeats reads the roster on a timer and emits what the wait tracker finds, as the
// local Web Push watcher does, on a tracker of its own.
func (l *brokerLink) watchSeats(ctx context.Context, every time.Duration) {
	defer l.d.guard("broker seat watcher")
	tracker := waitTracker{settle: l.settle}
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			for _, event := range tracker.observe(l.views(), now) {
				if !l.d.mayPing(event.Role) || event.Kind == "done" {
					continue
				}
				l.emit(event)
			}
		}
	}
}
