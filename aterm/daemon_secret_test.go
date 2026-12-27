package main

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// secretRig is a daemon with a seat, an SSM prefix and a recording writer for SSM.
type secretRig struct {
	d      *daemon
	token  string
	mu     sync.Mutex
	stored map[string]string
	fail   error
	logs   []string
}

func (r *secretRig) snapshot() (map[string]string, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return maps.Clone(r.stored), slices.Clone(r.logs)
}

func (r *secretRig) setFail(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fail = err
}

func newSecretRig(t *testing.T) *secretRig {
	t.Helper()
	d, _ := wsDaemon(t)
	wsSession(t, d, false)
	r := &secretRig{d: d, stored: map[string]string{}}
	d.secrets.prefix = "/seats/"
	d.secrets.put = func(path string, value []byte) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.fail != nil {
			return r.fail
		}
		r.stored[path] = string(value)
		return nil
	}
	d.logf = func(format string, args ...any) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.logs = append(r.logs, strings.TrimSpace(format))
		for _, arg := range args {
			if s, ok := arg.(string); ok {
				r.logs = append(r.logs, s)
			}
			if e, ok := arg.(error); ok {
				r.logs = append(r.logs, e.Error())
			}
		}
	}
	seat := d.session("scientist-evie")
	d.mu.Lock()
	d.tokens[seat.token] = seat
	d.mu.Unlock()
	r.token = seat.token
	return r
}

func (r *secretRig) outside(t *testing.T) *conn {
	t.Helper()
	c := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, c, "welcome")
	return c
}

func TestASecretTypedInTheFormIsStoredAndNeverReachesTheSeat(t *testing.T) {
	r := newSecretRig(t)
	seat := r.outside(t)
	person := r.outside(t)
	viewer := r.outside(t)
	if _, err := viewer.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
		t.Fatal(err)
	}
	if err := seat.write(frame{Type: "secret_ask", ID: "q1", Token: r.token, SecretPath: "/seats/eco/api-key", Text: "for the eco mod sync"}); err != nil {
		t.Fatal(err)
	}
	shown := nextFrame(t, viewer, "secret_ask")
	if shown.SecretAsk == nil || shown.SecretAsk.Path != "/seats/eco/api-key" || shown.SecretAsk.Note != "for the eco mod sync" {
		t.Fatalf("a client is shown the path and note: %+v", shown.SecretAsk)
	}
	reply, err := person.request(frame{Type: "secret_answer", AskID: shown.SecretAsk.ID, Secret: "hunter2-value"})
	if err != nil || reply.Type != "secret_stored" || reply.SecretPath != "/seats/eco/api-key" {
		t.Fatalf("answer: %+v, %v", reply, err)
	}
	asked := nextFrame(t, seat, "secret_asked")
	if asked.State != "stored" || strings.Contains(asked.Text, "hunter2") {
		t.Fatalf("the seat hears it was stored and never the value: %+v", asked)
	}
	stored, logs := r.snapshot()
	if stored["/seats/eco/api-key"] != "hunter2-value" {
		t.Fatalf("stored = %v", stored)
	}
	for _, line := range logs {
		if strings.Contains(line, "hunter2") {
			t.Fatalf("the value reached a log line: %q", line)
		}
	}
}

func TestASecretAskRefusesAPathOutsideThePrefixAndNoPrefixAtAll(t *testing.T) {
	r := newSecretRig(t)
	seat := r.outside(t)
	for _, path := range []string{"/other/x", "/seats/../etc/x", "/seats/a b", "seats/x", "/seats/"} {
		if _, err := seat.request(frame{Type: "secret_ask", Token: r.token, SecretPath: path}); err == nil {
			t.Fatalf("%q should be refused", path)
		}
	}
	r.d.secrets.prefix = ""
	t.Setenv(secretPrefixEnv, "")
	if _, err := seat.request(frame{Type: "secret_ask", Token: r.token, SecretPath: "/seats/x"}); err == nil || !strings.Contains(err.Error(), secretPrefixEnv) {
		t.Fatalf("with no prefix the form is off and says why: %v", err)
	}
}

func TestASecretAnswerFromInsideASessionIsRefusedAndAFailedWriteKeepsTheAsk(t *testing.T) {
	r := newSecretRig(t)
	seat := r.outside(t)
	if err := seat.write(frame{Type: "secret_ask", ID: "q1", Token: r.token, SecretPath: "/seats/k"}); err != nil {
		t.Fatal(err)
	}
	var id string
	for deadline := time.Now().Add(5 * time.Second); id == "" && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if list := r.d.secrets.list(); len(list) == 1 {
			id = list[0].ID
		}
	}
	if id == "" {
		t.Fatal("the ask never registered")
	}
	// The same daemon seen from a process under the seat's session refuses the answer.
	r.d.processes = func() ([]processEntry, error) {
		return []processEntry{{PID: r.d.session("scientist-evie").pid, PPID: 1}, {PID: os.Getpid(), PPID: r.d.session("scientist-evie").pid}}, nil
	}
	inside := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, inside, "welcome")
	if _, err := inside.request(frame{Type: "secret_answer", AskID: id, Secret: "x"}); err == nil {
		t.Fatal("a process inside a session must not answer the form")
	}
	r.d.processes = func() ([]processEntry, error) { return nil, nil }
	person := r.outside(t)
	r.setFail(errors.New("AccessDeniedException"))
	if _, err := person.request(frame{Type: "secret_answer", AskID: id, Secret: "x"}); err == nil {
		t.Fatal("a failed write must come back as an error")
	}
	if len(r.d.secrets.list()) != 1 {
		t.Fatal("a failed write keeps the ask showing for another try")
	}
	r.setFail(nil)
	if _, err := person.request(frame{Type: "secret_answer", AskID: id, Secret: "line\nbreak"}); err == nil {
		t.Fatal("a secret with a line break is refused")
	}
	if reply, err := person.request(frame{Type: "secret_cancel", AskID: id}); err != nil || reply.Type != "secret_cancelled" {
		t.Fatalf("cancel: %+v, %v", reply, err)
	}
	if asked := nextFrame(t, seat, "secret_asked"); asked.State != "cancelled" {
		t.Fatalf("the seat hears it was cancelled: %+v", asked)
	}
}
