package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A seat's queue and inbox, written beside its holder so a daemon restart loses
// neither (COI-4266). Design: references/dead-seats.md in tooling-aterm-client.

// durableMailFeature tells the restart guard that queued mail outlives this daemon.
const durableMailFeature = "durable-mail"

const (
	mailFormat  = "aterm.mail.v1"
	mailSuffix  = ".mail"
	orphanMail  = "launching" + mailSuffix
	typedReason = " was being typed into when the daemon restarted, so read its screen before sending again"
)

// savedMail is one session's file, matched back to the same run by Started.
type savedMail struct {
	Format  string         `json:"format"`
	Session string         `json:"session,omitempty"`
	Started time.Time      `json:"started"`
	Inbox   []inboxMessage `json:"inbox,omitempty"`
	Pending []savedSend    `json:"pending,omitempty"`
	// Composed keeps the ids of settled composer sends, so a retry after a restart is
	// still recognised (daemon_compose.go).
	Composed []keptCompose `json:"composed,omitempty"`
	// Typed dates composer sends in the transcript (composer_sent.go).
	Typed []typedSend `json:"typed,omitempty"`
	// Echoes keeps a quoted card from holding the seat again (card_echo.go).
	Echoes []string `json:"echoes,omitempty"`
	// Draft keeps the age and keys of an unsent draft (draft_stash.go).
	Draft *savedDraft `json:"draft,omitempty"`
	// Activity and ActivityAt keep the seat's line over a restart, with its original
	// time so a client can still judge it stale (daemon_activity.go).
	Activity   string     `json:"activity,omitempty"`
	ActivityAt *time.Time `json:"activity_at,omitempty"`
	// AutoResume and ResumedFor keep the resume opt-in and the limit reset it last fired
	// for, so a restart drops neither and resumes no event twice (auto_resume.go).
	AutoResume bool       `json:"auto_resume,omitempty"`
	ResumedFor *time.Time `json:"resumed_for,omitempty"`
}

// savedSend is a message not yet final. Typing marks one the daemon was writing,
// which is never typed twice, and Parked one already waiting in a busy seat's box.
type savedSend struct {
	Msg           peerMessage `json:"message"`
	Text          string      `json:"text"`
	Shown         string      `json:"shown,omitempty"`
	Cut           bool        `json:"cut,omitempty"`
	Target        string      `json:"target,omitempty"`
	Fresh         bool        `json:"fresh,omitempty"`
	Sender        string      `json:"sender,omitempty"`
	SenderStarted time.Time   `json:"sender_started"`
	NotifyIdle    bool        `json:"notify_idle,omitempty"`
	Typing        bool        `json:"typing,omitempty"`
	Parked        bool        `json:"parked,omitempty"`
	ParkedBefore  int         `json:"parked_before,omitempty"`
	Human         bool        `json:"human,omitempty"`
	Paths         []string    `json:"paths,omitempty"`
	RemoteHost    string      `json:"remote_host,omitempty"`
}

// mailBeside is the mail file of the holder at socket, so one run's mail is its own.
func mailBeside(socket string) string { return strings.TrimSuffix(socket, ".sock") + mailSuffix }

func saveSend(p *pendingSend) savedSend {
	p.mu.Lock()
	defer p.mu.Unlock()
	saved := savedSend{
		Msg: p.msg, Text: p.text, Shown: p.shown, Cut: p.cut,
		Target: p.target, Fresh: p.fresh, NotifyIdle: p.notifyIdle,
		Human: p.human, Paths: p.paths,
	}
	if p.sender != nil {
		saved.Sender, saved.SenderStarted = p.sender.name, p.sender.started
	}
	if p.remote != nil {
		saved.RemoteHost = p.remote.host
	}
	return saved
}

// writeMail replaces path whole, or removes it when there is nothing to keep. It
// holds message bodies, so only the owner may read it.
func writeMail(path string, mail savedMail) error {
	if len(mail.Inbox) == 0 && len(mail.Pending) == 0 && len(mail.Composed) == 0 && len(mail.Typed) == 0 && len(mail.Echoes) == 0 && mail.Draft == nil && mail.Activity == "" && !mail.AutoResume && mail.ResumedFor == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	mail.Format = mailFormat
	raw, err := json.Marshal(mail)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func readMail(path string) (savedMail, error) {
	var mail savedMail
	raw, err := os.ReadFile(path)
	if err != nil {
		return mail, err
	}
	if err := json.Unmarshal(raw, &mail); err != nil {
		return mail, err
	}
	if mail.Format != mailFormat {
		return mail, errors.New("it is not " + mailFormat)
	}
	return mail, nil
}

// saveMail writes what the session holds now. It does nothing before an adopted
// session's own file is read back, or once the daemon has let go or the session ended.
func (s *ptySession) saveMail() {
	s.mailMu.Lock()
	defer s.mailMu.Unlock()
	s.writeMailLocked()
}

// writeMailLocked is saveMail for a caller holding mailMu.
func (s *ptySession) writeMailLocked() {
	if !s.mailReady || s.mailShut || s.mailFile == "" || s.kind == kindTerminal {
		return
	}
	s.mu.Lock()
	queue := slices.Clone(s.pending)
	typed, echoes := slices.Clone(s.composerSends), slices.Clone(s.echoes)
	sending, parked := s.sending, s.parked
	draft := s.savedDraftLocked()
	activity, activityAt := s.activity, s.activityAt
	autoResume, resumedFor := s.autoResume, s.resumedFor
	var before int
	if parked != nil {
		before = parked.before
		queue = append([]*pendingSend{parked.p}, queue...)
	}
	s.mu.Unlock()
	mail := savedMail{Session: s.name, Started: s.started, Inbox: s.inbox.all(), Composed: s.d.composedFor(s.name), Typed: typed, Echoes: echoes, Draft: draft}
	if activity != "" {
		at := activityAt.UTC()
		mail.Activity, mail.ActivityAt = activity, &at
	}
	mail.AutoResume = autoResume
	if !resumedFor.IsZero() {
		at := resumedFor.UTC()
		mail.ResumedFor = &at
	}
	for _, p := range queue {
		saved := saveSend(p)
		if finalState(saved.Msg.State) || saved.Msg.From == feedbackFrom {
			continue
		}
		saved.Typing = p == sending
		if parked != nil && p == parked.p {
			saved.Parked, saved.ParkedBefore = true, before
		}
		mail.Pending = append(mail.Pending, saved)
	}
	if err := writeMail(s.mailFile, mail); err != nil {
		s.d.logf("could not keep %s's messages over a restart: %v", s.name, err)
	}
}

// shutMail writes the last state and ends writing, as a daemon letting go does.
func (s *ptySession) shutMail() {
	s.mailMu.Lock()
	defer s.mailMu.Unlock()
	s.writeMailLocked()
	s.mailShut = true
}

// dropMail removes the file of a session that ended.
func (s *ptySession) dropMail() {
	s.mailMu.Lock()
	defer s.mailMu.Unlock()
	s.mailShut = true
	if s.mailFile != "" {
		_ = os.Remove(s.mailFile)
	}
}

// saveOrphans keeps the messages waiting for a session that is still launching.
func (d *daemon) saveOrphans() {
	if d.holdDir == "" {
		return
	}
	d.orphanMu.Lock()
	defer d.orphanMu.Unlock()
	d.mu.Lock()
	orphans := slices.Clone(d.orphans)
	d.mu.Unlock()
	mail := savedMail{}
	for _, orphan := range orphans {
		if saved := saveSend(orphan); saved.Msg.From != feedbackFrom {
			mail.Pending = append(mail.Pending, saved)
		}
	}
	if err := writeMail(filepath.Join(d.holdDir, orphanMail), mail); err != nil {
		d.logf("could not keep launching messages over a restart: %v", err)
	}
}

// restoreSend rebuilds a message. Its sender's connection is gone, so a receipt is
// armed: it is the one way that sender still learns where the message landed.
func (d *daemon) restoreSend(saved savedSend) *pendingSend {
	p := &pendingSend{
		msg: saved.Msg, text: saved.Text, shown: saved.Shown, cut: saved.Cut,
		target: saved.Target, fresh: saved.Fresh, notifyIdle: saved.NotifyIdle,
		human: saved.Human, paths: saved.Paths,
		done: make(chan struct{}), d: d,
	}
	if sender := d.session(saved.Sender); sender != nil && sender.started.Equal(saved.SenderStarted) {
		p.sender, p.armed = sender, true
	}
	if saved.RemoteHost != "" {
		p.remote, p.armed = &remoteSender{host: saved.RemoteHost}, true
	}
	if strings.HasPrefix(saved.Msg.ID, timerIDPrefix) {
		d.timers.track(saved.Msg.ID, p)
	}
	return p
}

// restoreMail gives each adopted session back its inbox and queue, then clears
// files whose holder is gone. It runs after every holder is adopted.
func (d *daemon) restoreMail() {
	if d.holdDir == "" {
		return
	}
	d.mu.Lock()
	sessions := make([]*ptySession, 0, len(d.sessions))
	for _, s := range d.sessions {
		sessions = append(sessions, s)
	}
	d.mu.Unlock()
	var failed []*pendingSend
	for _, s := range sessions {
		failed = append(failed, d.restoreSession(s)...)
	}
	// After every inbox is back, so a receipt does not land in one about to be replaced.
	for _, p := range failed {
		p.markTyped()
		p.setState("failed", p.snapshot().Session+typedReason)
	}
	d.restoreOrphans()
	files, _ := filepath.Glob(filepath.Join(d.holdDir, "*"+mailSuffix))
	for _, path := range files {
		if filepath.Base(path) == orphanMail {
			continue
		}
		if _, err := os.Stat(strings.TrimSuffix(path, mailSuffix) + ".sock"); errors.Is(err, os.ErrNotExist) {
			mail, _ := readMail(path)
			d.logf("dropped %d undelivered message(s) for %s, whose holder is gone", len(mail.Pending), mail.Session)
			_ = os.Remove(path)
		}
	}
}

// restoreSession returns the messages it will not type again, for the caller to fail.
func (d *daemon) restoreSession(s *ptySession) []*pendingSend {
	mail, err := readMail(s.mailFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		d.logf("could not read %s's kept messages: %v", s.name, err)
	}
	// Until the kept record or an empty box says otherwise (draft_stash.go).
	s.mu.Lock()
	s.life.blind = true
	s.mu.Unlock()
	var queue, typed []*pendingSend
	var parked *parkedSend
	if err == nil && mail.Started.Equal(s.started) {
		s.inbox.load(mail.Inbox)
		d.restoreComposed(s.name, mail.Composed)
		s.mu.Lock()
		s.composerSends, s.echoes = mail.Typed, mail.Echoes
		s.restoreDraftLocked(mail.Draft)
		// A line the seat set since the adoption is newer than the kept one.
		if line := cleanActivity(mail.Activity); line != "" && s.activity == "" && mail.ActivityAt != nil {
			s.activity, s.activityAt = line, *mail.ActivityAt
		}
		// The switch was off on a fresh adoption, so a kept one is the only source.
		s.autoResume = mail.AutoResume
		if mail.ResumedFor != nil {
			s.resumedFor = *mail.ResumedFor
		}
		s.mu.Unlock()
		now := time.Now()
		for _, saved := range mail.Pending {
			p := d.restoreSend(saved)
			if saved.Human {
				d.rememberComposed(s.name, p)
			}
			switch {
			case saved.Typing:
				typed = append(typed, p)
			case saved.Parked:
				parked = &parkedSend{p: p, text: p.text, before: saved.ParkedBefore, since: now, lastEnter: now}
			default:
				queue = append(queue, p)
			}
		}
	}
	s.mu.Lock()
	s.pending = append(queue, s.pending...)
	if parked != nil {
		s.parked = parked
	}
	s.mu.Unlock()
	s.mailMu.Lock()
	s.mailReady = true
	s.writeMailLocked()
	s.mailMu.Unlock()
	if len(mail.Pending) > 0 {
		d.logf("%s had %d undelivered message(s) at the restart, %d of them cut mid-typing", s.name, len(mail.Pending), len(typed))
	}
	s.nudge()
	return typed
}

func (d *daemon) restoreOrphans() {
	mail, err := readMail(filepath.Join(d.holdDir, orphanMail))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			d.logf("could not read the kept launching messages: %v", err)
		}
		return
	}
	for _, saved := range mail.Pending {
		p := d.restoreSend(saved)
		d.mu.Lock()
		d.orphans = append(d.orphans, p)
		d.mu.Unlock()
	}
}
