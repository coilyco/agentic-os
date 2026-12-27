package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// secretFormFeature is how a client knows the daemon takes secret_ask and secret_answer.
const secretFormFeature = "secret-form"

const (
	maxSecretBytes = 4096
	maxSecretPath  = 256
	// secretPrefixEnv is where seats may ask for a secret to go. Unset, the form is off.
	secretPrefixEnv = "ATERM_SECRET_SSM_PREFIX"
)

var secretSegment = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// secretAsk is a card asking a person for one secret, which the daemon writes to SSM. The
// value is in no ask, no frame sent to a client and no log line (COI-5710).
type secretAsk struct {
	ID      string    `json:"id"`
	Session string    `json:"session"`
	From    string    `json:"from"`
	Path    string    `json:"path"`
	Note    string    `json:"note,omitempty"`
	Asked   time.Time `json:"asked"`
}

type pendingSecret struct {
	ask  secretAsk
	done chan secretResult
}

type secretResult struct {
	State  string
	Reason string
}

// secretBook holds the secret asks showing now, in memory only so a restart drops them.
type secretBook struct {
	mu      sync.Mutex
	pending map[string]*pendingSecret
	// prefix and put are set by tests, and read from the environment and SSM otherwise.
	prefix string
	put    func(path string, value []byte) error
}

func (b *secretBook) list() []secretAsk {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]secretAsk, 0, len(b.pending))
	for _, one := range b.pending {
		out = append(out, one.ask)
	}
	return out
}

// settle ends one ask, once, and reports whether this call did.
func (b *secretBook) settle(id string, result secretResult) bool {
	b.mu.Lock()
	one := b.pending[id]
	delete(b.pending, id)
	b.mu.Unlock()
	if one == nil {
		return false
	}
	one.done <- result
	return true
}

// checkSecretPath holds a seat's asked path under the operator's prefix, so a seat cannot
// aim a person's typing at any parameter it names.
func checkSecretPath(prefix, path string) error {
	if strings.Trim(prefix, "/") == "" {
		return fmt.Errorf("no SSM prefix is configured for seat-asked secrets, so the daemon needs %s", secretPrefixEnv)
	}
	prefix = "/" + strings.Trim(prefix, "/") + "/"
	if len(path) > maxSecretPath || !strings.HasPrefix(path, prefix) {
		return fmt.Errorf("the path must sit under %s and be at most %d bytes", prefix, maxSecretPath)
	}
	for _, segment := range strings.Split(strings.TrimPrefix(path, prefix), "/") {
		if segment == "." || segment == ".." || !secretSegment.MatchString(segment) {
			return errors.New("the path takes segments of letters, digits, dot, dash and underscore")
		}
	}
	return nil
}

func checkSecretValue(value string) error {
	switch {
	case value == "":
		return errors.New("the secret is empty")
	case len(value) > maxSecretBytes:
		return fmt.Errorf("the secret is at most %d bytes", maxSecretBytes)
	case !utf8.ValidString(value):
		return errors.New("the secret is UTF-8 text")
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return errors.New("the secret takes no control character, so a line break cannot carry it")
		}
	}
	return nil
}

// secretAskFrame shows a seat's secret request to every client and replies once it ends.
// The reply carries the path and never the value.
func (d *daemon) secretAskFrame(cl *client, message frame) error {
	asker := d.byToken(message.Token)
	if asker == nil {
		return withExit(exitUsage, errors.New("a secret ask speaks for a session treehouse launched, and this token names no live one"))
	}
	path := strings.TrimSpace(message.SecretPath)
	if err := checkSecretPath(cmp.Or(d.secrets.prefix, os.Getenv(secretPrefixEnv)), path); err != nil {
		return withExit(exitUsage, err)
	}
	if err := checkStageNote(message.Text); err != nil {
		return withExit(exitUsage, err)
	}
	ask := secretAsk{ID: randomID(6), Session: asker.name, From: asker.role + " " + asker.identity, Path: path, Note: message.Text, Asked: time.Now().UTC()}
	one := &pendingSecret{ask: ask, done: make(chan secretResult, 1)}
	d.secrets.mu.Lock()
	if d.secrets.pending == nil {
		d.secrets.pending = map[string]*pendingSecret{}
	}
	d.secrets.pending[ask.ID] = one
	d.secrets.mu.Unlock()
	d.broadcast(frame{Type: "secret_ask", SecretAsk: &ask})
	go func() {
		defer d.guard("secret ask")
		expiry := time.AfterFunc(d.askWait, func() { d.secrets.settle(ask.ID, secretResult{State: "timed_out", Reason: "no one answered"}) })
		defer expiry.Stop()
		result := <-one.done
		d.broadcast(frame{Type: "secret_settled", AskID: ask.ID})
		reply := frame{Type: "secret_asked", ID: message.ID, AskID: ask.ID, State: result.State, SecretPath: path, Text: result.Reason}
		_ = cl.c.write(reply)
	}()
	return nil
}

// secretAnswer writes the typed secret to SSM from a client outside every session. A
// failed write leaves the ask showing for another try.
func (d *daemon) secretAnswer(cl *client, message frame) error {
	value := message.Secret
	message.Secret = ""
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot answer a secret form"); err != nil {
		return err
	}
	d.secrets.mu.Lock()
	one := d.secrets.pending[message.AskID]
	d.secrets.mu.Unlock()
	if one == nil {
		return withExit(exitOffRoster, fmt.Errorf("no pending secret ask %q", message.AskID))
	}
	if message.Type == "secret_cancel" {
		d.secrets.settle(message.AskID, secretResult{State: "cancelled", Reason: dismissedReason})
		return cl.c.write(frame{Type: "secret_cancelled", ID: message.ID, AskID: message.AskID})
	}
	if err := checkSecretValue(value); err != nil {
		return withExit(exitUsage, err)
	}
	put := d.secrets.put
	if put == nil {
		put = func(path string, value []byte) error { return putSSMValue(path, value, false) }
	}
	if err := put(one.ask.Path, []byte(value)); err != nil {
		d.logf("a secret for %s was not stored: %v", one.ask.Path, err)
		return withExit(exitSpawn, fmt.Errorf("the secret was not stored: %w", err))
	}
	if !d.secrets.settle(message.AskID, secretResult{State: "stored", Reason: "stored at " + one.ask.Path + ". The value never reached this session"}) {
		return withExit(exitOffRoster, fmt.Errorf("secret ask %q was already settled", message.AskID))
	}
	d.logf("a secret was stored at %s for %s", one.ask.Path, one.ask.Session)
	return cl.c.write(frame{Type: "secret_stored", ID: message.ID, AskID: message.AskID, SecretPath: one.ask.Path})
}
