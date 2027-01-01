package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	loginFeature = "operator-login"
	// A login nobody finishes is ended, so its process and its card do not stand forever.
	loginTimeout = 15 * time.Minute
	// loginGap is the least time between one login ending and the next one pinging.
	loginGap = time.Minute
	// loginOutputMax bounds what is held of a CLI's output while it is being read.
	loginOutputMax = 64 << 10

	loginStarting  = "starting"
	loginWaiting   = "waiting"
	loginFinishing = "finishing"
	loginDone      = "done"
	loginFailed    = "failed"
)

// loginView is a login as a client sees it. URL and UserCode reach the person only.
type loginView struct {
	ID        string `json:"id"`
	Provider  string `json:"provider"`
	Title     string `json:"title"`
	State     string `json:"state"`
	URL       string `json:"url,omitempty"`
	UserCode  string `json:"user_code,omitempty"`
	NeedsCode bool   `json:"needs_code,omitempty"`
	Error     string `json:"error,omitempty"`
	Seat      string `json:"seat,omitempty"`
	At        string `json:"at"`
}

func (v loginView) over() bool { return v.State == loginDone || v.State == loginFailed }

type loginRun struct {
	view   loginView
	stdin  io.WriteCloser
	cancel context.CancelFunc
	ended  time.Time
}

// loginDesk holds one login a provider, live or last finished.
type loginDesk struct {
	mu   sync.Mutex
	runs map[string]*loginRun
}

// loginStart answers a seat or the person asking for a provider to be signed in. One
// already running is joined, so ten seats with an expired login ping once.
func (d *daemon) loginStart(cl *client, message frame) error {
	var sender *ptySession
	if message.Token != "" {
		if sender = d.byToken(message.Token); sender == nil {
			return withExit(exitUsage, errors.New("the token names no live session"))
		}
	} else if err := d.typingRefusal(cl, "a process inside a treehouse session asks with its own token"); err != nil {
		return err
	}
	provider, ok := loginProviders[message.Provider]
	if !ok {
		return withExit(exitUsage, fmt.Errorf("no login named %q: want aws, gcloud or claude", message.Provider))
	}
	ssoSession := ""
	if provider.name == "aws" {
		config, err := os.ReadFile(awsConfigPath())
		if err != nil {
			return withExit(exitUsage, fmt.Errorf("read the AWS config: %w", err))
		}
		if ssoSession, err = pickSSOSession(config, message.SSOSession); err != nil {
			return withExit(exitUsage, err)
		}
	}
	if err := d.startLogin(provider, ssoSession, sender); err != nil {
		return err
	}
	return d.writeLogins(cl, message.ID)
}

func (d *daemon) startLogin(provider loginProvider, ssoSession string, sender *ptySession) error {
	d.logins.mu.Lock()
	defer d.logins.mu.Unlock()
	if run := d.logins.runs[provider.name]; run != nil {
		if !run.view.over() {
			return nil
		}
		if time.Since(run.ended) < loginGap {
			return withReason(reasonTooSoon, withExit(exitUsage,
				fmt.Errorf("the %s sign-in ended a moment ago, so wait a minute", provider.title)))
		}
	}
	binary, err := provider.find()
	if err != nil {
		return withExit(exitFailure, fmt.Errorf("%s is not on the daemon's PATH", provider.binary))
	}
	ctx, cancel := context.WithTimeout(context.Background(), loginTimeout)
	command := exec.CommandContext(ctx, binary, provider.args(ssoSession)...)
	if command.Env, err = provider.env(os.Environ()); err != nil {
		cancel()
		return withExit(exitFailure, err)
	}
	command.WaitDelay = 2 * time.Second
	stdin, err := command.StdinPipe()
	if err != nil {
		cancel()
		return err
	}
	reader, writer := io.Pipe()
	command.Stdout, command.Stderr = writer, writer
	if err := command.Start(); err != nil {
		cancel()
		return withExit(exitFailure, fmt.Errorf("start %s: %w", provider.binary, err))
	}
	run := &loginRun{stdin: stdin, cancel: cancel, view: loginView{
		ID: randomID(8), Provider: provider.name, Title: provider.title, State: loginStarting,
		NeedsCode: provider.needsCode, At: time.Now().UTC().Format(time.RFC3339),
	}}
	if sender != nil {
		run.view.Seat = sender.name
	}
	if d.logins.runs == nil {
		d.logins.runs = map[string]*loginRun{}
	}
	d.logins.runs[provider.name] = run
	d.logf("login %s for %s started", run.view.ID, provider.name)

	read := make(chan string, 1)
	go func() { read <- d.readLogin(provider, run, sender, reader) }()
	go func() {
		err := command.Wait()
		_ = writer.Close()
		output := <-read
		timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
		cancel()
		d.endLogin(run, err, timedOut, output)
	}()
	return nil
}

// loginEnv keeps the CLI from opening a browser on the host or asking about a key file.
func loginEnv(environ []string) []string {
	kept := slices.DeleteFunc(slices.Clone(environ), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		return key == "BROWSER" || key == "GOOGLE_APPLICATION_CREDENTIALS"
	})
	return append(kept, "PYTHONUNBUFFERED=1")
}

// readLogin watches the output for the link, then keeps draining it. Nothing is logged.
func (d *daemon) readLogin(provider loginProvider, run *loginRun, sender *ptySession, from io.Reader) string {
	output, chunk, found := []byte{}, make([]byte, 4096), false
	for {
		n, err := from.Read(chunk)
		output = append(output, chunk[:n]...)
		if over := len(output) - loginOutputMax; over > 0 {
			output = output[over:]
		}
		if !found {
			link, userCode, ready := provider.read(string(output))
			if ready {
				found = true
				d.changeLogin(run, func(view *loginView) {
					view.State, view.URL, view.UserCode = loginWaiting, link, userCode
				})
				d.pingLogin(provider, sender)
			}
		}
		if err != nil {
			return string(output)
		}
	}
}

// pingLogin is the one tap: a push, and a notify frame for an attached app. It skips the
// coordinator gate, since the words are the daemon's own.
func (d *daemon) pingLogin(provider loginProvider, sender *ptySession) {
	payload := pushPayload{
		// The broker closes the daemon's link on a notify with no session, so a job has one.
		Kind: "notify", Session: "login-" + provider.name,
		Title: provider.title + " sign-in needed",
		Body:  "Open Treehouse to renew it.",
		Tag:   "treehouse-login-" + provider.name,
	}
	// Only a seat's ask is a notify frame too. A job's login is a push only.
	if sender != nil {
		payload.Session, payload.Role, payload.Identity = sender.name, sender.role, sender.identity
		event := notifyEvent{
			ID: randomID(8), Session: sender.name, Role: sender.role, Identity: sender.identity,
			Title: payload.Title, Body: payload.Body, At: time.Now().UTC().Format(time.RFC3339), Needs: true,
		}
		if err := d.keepAndShowNotice(event); err != nil {
			d.logf("login notify %s was not kept: %v", event.ID, err)
		}
	}
	d.users.NotifyPush(payload)
}

func (d *daemon) endLogin(run *loginRun, err error, timedOut bool, output string) {
	d.changeLogin(run, func(view *loginView) {
		view.URL, view.UserCode = "", ""
		switch {
		case err == nil:
			view.State = loginDone
		case timedOut:
			view.State, view.Error = loginFailed, "nobody finished the sign-in in time"
		case view.Error != "":
			view.State = loginFailed
		default:
			view.State, view.Error = loginFailed, loginFailure(output)
		}
		run.ended = time.Now()
		d.logf("login %s for %s ended %s", view.ID, view.Provider, view.State)
	})
}

// changeLogin edits a run under the lock and tells every client what now stands.
func (d *daemon) changeLogin(run *loginRun, change func(*loginView)) {
	d.logins.mu.Lock()
	change(&run.view)
	d.logins.mu.Unlock()
	views, under := d.loginViews(), d.descender(d.sessionRoots())
	d.fanout(func(cl *client) frame {
		return frame{Type: "logins", Logins: d.loginsFor(cl, views, under)}
	})
}

// loginViews is each provider's live or last finished login.
func (d *daemon) loginViews() []loginView {
	d.logins.mu.Lock()
	defer d.logins.mu.Unlock()
	views := []loginView{}
	for _, run := range d.logins.runs {
		views = append(views, run.view)
	}
	slices.SortFunc(views, func(a, b loginView) int { return strings.Compare(a.Provider, b.Provider) })
	return views
}

// loginsFor cuts the link and the code from what anyone but the person reads, so
// neither lands in a seat's transcript.
func (d *daemon) loginsFor(cl *client, views []loginView, under func(pid int) bool) []loginView {
	if d.typingRefusalVia(cl, "", under) == nil {
		return views
	}
	cut := slices.Clone(views)
	for i := range cut {
		cut[i].URL, cut[i].UserCode = "", ""
	}
	return cut
}

func (d *daemon) writeLogins(cl *client, id string) error {
	views := d.loginsFor(cl, d.loginViews(), d.descender(d.sessionRoots()))
	return cl.c.write(frame{Type: "logins", ID: id, Logins: views})
}

// loginByID is the live login with that id, or nil.
func (d *daemon) loginByID(id string) *loginRun {
	d.logins.mu.Lock()
	defer d.logins.mu.Unlock()
	for _, run := range d.logins.runs {
		if run.view.ID == id && !run.view.over() {
			return run
		}
	}
	return nil
}

// loginAnswer takes the person's code, or their cancel, for a live login.
func (d *daemon) loginAnswer(cl *client, message frame) error {
	// Only the person answers or ends a sign-in.
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot answer a sign-in"); err != nil {
		return err
	}
	run := d.loginByID(message.LoginID)
	if run == nil {
		return withExit(exitUsage, errors.New("that sign-in is over, so start it again"))
	}
	if message.Type == "login_cancel" {
		d.logins.mu.Lock()
		run.view.Error = "cancelled"
		d.logins.mu.Unlock()
		run.cancel()
	} else if err := d.answerLogin(run, strings.TrimSpace(message.LoginCode)); err != nil {
		return err
	}
	return d.writeLogins(cl, message.ID)
}

// answerLogin writes the pasted code to the CLI's stdin, once. It is never logged.
func (d *daemon) answerLogin(run *loginRun, code string) error {
	if !loginCodePattern.MatchString(code) {
		return withReason(reasonBadText, withExit(exitUsage, errors.New("that does not read as a sign-in code")))
	}
	taken := false
	d.changeLogin(run, func(view *loginView) {
		if view.NeedsCode && view.State == loginWaiting {
			view.State, taken = loginFinishing, true
		}
	})
	if !taken {
		return withExit(exitUsage, errors.New("that sign-in is not waiting for a code"))
	}
	if _, err := io.WriteString(run.stdin, code+"\n"); err != nil {
		return withExit(exitFailure, errors.New("the sign-in command is no longer reading"))
	}
	// The command may already have exited and closed it, which is not the person's error.
	_ = run.stdin.Close()
	return nil
}
