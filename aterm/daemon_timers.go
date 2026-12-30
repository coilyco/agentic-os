package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Seat timers the daemon holds, so a reload, a restart or a relaunch keeps them
// (COI-4886). Design: references/seat-timers.md in tooling-aterm-client.

// timersFeature is the daemon's `timer_add`, `timer_list` and `timer_cancel` frames.
const timersFeature = "seat-timers"

const (
	timersFile    = "timers.json"
	timersFormat  = "aterm.timers.v1"
	timerIDPrefix = "timer-"
	maxTimerBody  = 4 << 10
	maxSeatTimers = 50
	maxTimerAhead = 30 * 24 * time.Hour
)

var (
	// timerEvery is how often due timers are looked for, on the wall clock, so a
	// host that slept fires what it missed on its first tick awake.
	timerEvery = time.Second
	// timerLate is how far past due an undelivered timer goes before Kai is told.
	timerLate = 5 * time.Minute
	// timerRetry holds off a timer whose delivery failed.
	timerRetry = 30 * time.Second
	// timerDrop is how long past due a timer no seat takes is kept.
	timerDrop = 7 * 24 * time.Hour
)

// seatTimer is one armed timer. Conversation is what it follows across a relaunch,
// and role, identity and seat stand in for a harness that names none.
type seatTimer struct {
	ID           string    `json:"id"`
	Prompt       string    `json:"prompt"`
	Due          time.Time `json:"due"`
	Created      time.Time `json:"created"`
	Role         string    `json:"role"`
	Identity     string    `json:"identity"`
	Seat         string    `json:"seat"`
	Session      string    `json:"session"`
	Started      time.Time `json:"session_started"`
	Conversation string    `json:"conversation,omitempty"`
	// Alerted is that Kai has been told it is overdue, once per timer.
	Alerted bool `json:"alerted,omitempty"`
	// Answer is the ask id on a late answer to a question, which the daemon arms
	// itself and no listing shows. See daemon_ask_store.go.
	Answer string `json:"answer,omitempty"`
	// Event is the watch id when the daemon arms this timer for a fired watch.
	Event string `json:"event,omitempty"`
}

// internal is a timer the daemon arms for itself, which no listing shows.
func (t seatTimer) internal() bool { return t.Answer != "" || t.Event != "" }

// seatRef is where something kept for s belongs, across a relaunch and a restart.
func seatRef(s *ptySession) seatTimer {
	s.mu.Lock()
	conversation := s.conversation
	s.mu.Unlock()
	return seatTimer{Role: s.role, Identity: s.identity, Seat: s.seat, Session: s.name,
		Started: s.started, Conversation: conversation}
}

// timerView is a timer as a listing shows it, the prompt cut to its first line.
type timerView struct {
	ID       string    `json:"id"`
	Due      time.Time `json:"due"`
	Note     string    `json:"note"`
	Role     string    `json:"role,omitempty"`
	Identity string    `json:"identity,omitempty"`
	// Session is the live seat that will get it, absent when none will right now.
	Session string `json:"session,omitempty"`
}

func (t seatTimer) view(session string) timerView {
	first, _, _ := strings.Cut(t.Prompt, "\n")
	return timerView{ID: t.ID, Due: t.Due.UTC(), Note: cleanLine(first, maxActivityRunes),
		Role: t.Role, Identity: t.Identity, Session: session}
}

// follows is whether s is where this timer belongs. A known conversation never
// falls back to identity, which the pool hands to a later, unrelated seat.
func (t seatTimer) follows(s *ptySession) bool {
	s.mu.Lock()
	conversation := s.conversation
	s.mu.Unlock()
	switch {
	case s.name == t.Session && s.started.Equal(t.Started):
		return true
	case t.Conversation != "":
		return conversation == t.Conversation
	}
	return s.role == t.Role && s.identity == t.Identity && s.seat == t.Seat
}

type timersRecord struct {
	Format string      `json:"format"`
	Timers []seatTimer `json:"timers"`
}

// timerStore holds the timers and their file. An empty path keeps them in memory.
type timerStore struct {
	mu     sync.Mutex
	path   string
	timers []seatTimer
	// sending is each due timer's message on its way, and failed when the last one failed.
	sending map[string]*pendingSend
	failed  map[string]time.Time
	// changed runs after the held set changes, so peers hear of it (COI-5809).
	changed func()
}

// load reads path. A file it cannot read is set aside, never written over.
func (ts *timerStore) load(path string) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.path, ts.timers = path, nil
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		ts.path = ""
		return err
	}
	var record timersRecord
	if err := json.Unmarshal(raw, &record); err != nil || record.Format != timersFormat {
		aside := path + ".unreadable"
		if err := os.Rename(path, aside); err != nil {
			ts.path = ""
			return err
		}
		return fmt.Errorf("%s was not an %s record, so it is kept at %s", path, timersFormat, aside)
	}
	ts.timers = record.Timers
	return nil
}

// keep replaces the file whole. Caller holds mu.
func (ts *timerStore) keep(timers []seatTimer) error {
	if ts.path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(timersRecord{Format: timersFormat, Timers: timers}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(ts.path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(ts.path+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(ts.path+".tmp", ts.path)
}

// add keeps t, and holds it in memory only once it is on disk.
func (ts *timerStore) add(t seatTimer) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	next := append(slices.Clone(ts.timers), t)
	if err := ts.keep(next); err != nil {
		return err
	}
	ts.timers = next
	ts.nudge()
	return nil
}

func (ts *timerStore) nudge() {
	if ts.changed != nil {
		ts.changed()
	}
}

// remove forgets a timer, saying whether it was held.
func (ts *timerStore) remove(id string) (bool, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	next := slices.DeleteFunc(slices.Clone(ts.timers), func(t seatTimer) bool { return t.ID == id })
	if len(next) == len(ts.timers) {
		return false, nil
	}
	ts.timers = next
	delete(ts.sending, id)
	delete(ts.failed, id)
	ts.nudge()
	return true, ts.keep(next)
}

func (ts *timerStore) markAlerted(ids []string) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	for i := range ts.timers {
		if slices.Contains(ids, ts.timers[i].ID) {
			ts.timers[i].Alerted = true
		}
	}
	return ts.keep(ts.timers)
}

// snapshot is every timer, soonest first.
func (ts *timerStore) snapshot() []seatTimer {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	out := slices.Clone(ts.timers)
	slices.SortStableFunc(out, func(a, b seatTimer) int { return a.Due.Compare(b.Due) })
	return out
}

func (ts *timerStore) count() int {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return len(ts.timers)
}

// track records the message carrying a due timer, so it is not typed twice.
func (ts *timerStore) track(id string, p *pendingSend) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.sending == nil {
		ts.sending = map[string]*pendingSend{}
	}
	ts.sending[id] = p
}

// busy is whether a timer's message is on its way, or failed too lately to retry.
func (ts *timerStore) busy(id string, now time.Time) bool {
	ts.mu.Lock()
	p := ts.sending[id]
	ts.mu.Unlock()
	if p != nil && p.snapshot().State != "failed" {
		return true
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if p != nil {
		delete(ts.sending, id)
		if ts.failed == nil {
			ts.failed = map[string]time.Time{}
		}
		ts.failed[id] = now
	}
	at, failed := ts.failed[id]
	return failed && now.Sub(at) < timerRetry
}

// loadConversations gives adopted seats the conversation their ledger record names,
// which a timer follows across a relaunch.
func (d *daemon) loadConversations() {
	entries := d.entries()
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, s := range d.sessions {
		for _, entry := range entries {
			if entry.Name == s.name && entry.Started.Equal(s.started) {
				s.mu.Lock()
				s.conversation = entry.Conversation
				s.mu.Unlock()
			}
		}
	}
}

// liveSeats is the live sessions, the latest launch first.
func (d *daemon) liveSeats() []*ptySession {
	d.mu.Lock()
	seats := make([]*ptySession, 0, len(d.sessions))
	for _, s := range d.sessions {
		seats = append(seats, s)
	}
	d.mu.Unlock()
	slices.SortFunc(seats, func(a, b *ptySession) int { return b.started.Compare(a.started) })
	return seats
}

func timerSeat(t seatTimer, seats []*ptySession) *ptySession {
	for _, s := range seats {
		if t.follows(s) {
			return s
		}
	}
	return nil
}

// attachTimers lists each seat's pending timers on its view.
func (d *daemon) attachTimers(views []sessionView) {
	timers := d.timers.snapshot()
	if len(timers) == 0 {
		return
	}
	seats := d.liveSeats()
	for _, t := range timers {
		s := timerSeat(t, seats)
		if s == nil || t.internal() {
			continue
		}
		for i := range views {
			if views[i].Name == s.name {
				views[i].Timers = append(views[i].Timers, t.view(""))
			}
		}
	}
}

// timerMessage is what the seat reads, stamped so it cannot pass for Kai or a peer.
func timerMessage(t seatTimer, now time.Time) string {
	if t.Event != "" {
		return envelope("treehouse", t.Event, t.Prompt)
	}
	if t.Answer != "" {
		return envelope("treehouse", "answer-"+t.Answer, t.Prompt)
	}
	head := fmt.Sprintf("Your own timer, armed %s, due %s.",
		t.Created.UTC().Format(time.RFC3339), t.Due.UTC().Format(time.RFC3339))
	if late := now.Sub(t.Due); late > time.Minute {
		head += fmt.Sprintf(" It fired %s after it was due, so check its window has not passed.", late.Round(time.Second))
	}
	return envelope("treehouse", t.ID, head+"\n"+t.Prompt)
}

// fireTimers hands every due timer to its seat. A timer leaves the store only once
// its message is delivered, so one a reload or an exit cuts off is sent again.
func (d *daemon) fireTimers(now time.Time) {
	now = now.Round(0)
	seats := d.liveSeats()
	var overdue []seatTimer
	changed := false
	for _, t := range d.timers.snapshot() {
		if t.Due.After(now) {
			continue
		}
		late := now.Sub(t.Due)
		// A peer may have taken it over while this host was away, and it says so once
		// the link is back, so a long-late timer waits for that first (COI-5809).
		if late > timerLate && d.timersUnsettled(now) {
			continue
		}
		s := timerSeat(t, seats)
		if late > timerDrop && s == nil {
			if _, err := d.timers.remove(t.ID); err != nil {
				d.logf("could not drop %s: %v", t.ID, err)
			}
			d.logf("dropped %s for %s, due %s and taken by no seat", t.ID, t.Identity, t.Due.UTC().Format(time.RFC3339))
			changed = true
			continue
		}
		if late > timerLate && !t.Alerted {
			overdue = append(overdue, t)
		}
		if s == nil || d.timers.busy(t.ID, now) {
			continue
		}
		from := "treehouse timer"
		if t.Answer != "" {
			from = "treehouse answer"
		}
		if t.Event != "" {
			from = "treehouse watch"
		}
		p := &pendingSend{
			msg:   peerMessage{ID: t.ID, From: from, Target: s.name, Accepted: now.UTC(), SentAt: t.Due.UTC()},
			text:  timerMessage(t, now),
			shown: cleanLine(t.Prompt, maxNotifyBody),
			done:  make(chan struct{}),
			d:     d,
		}
		d.timers.track(t.ID, p)
		d.logf("%s is due, sending it to %s", t.ID, s.name)
		s.enqueue(p)
	}
	if len(overdue) > 0 {
		d.alertOverdue(overdue)
	}
	if changed {
		d.pushSessions()
	}
}

// alertOverdue tells Kai once. It carries no prompt text, so a seat cannot use an
// overdue timer to put its own words in a push.
func (d *daemon) alertOverdue(overdue []seatTimer) {
	first := overdue[0]
	body := fmt.Sprintf("%s's timer due %s has not reached the seat.",
		cmp.Or(first.Identity, first.Session), first.Due.UTC().Format("15:04Z"))
	if len(overdue) > 1 {
		body = fmt.Sprintf("%d seat timers are overdue, the first %s's, due %s.",
			len(overdue), cmp.Or(first.Identity, first.Session), first.Due.UTC().Format("15:04Z"))
	}
	ids := make([]string, 0, len(overdue))
	for _, t := range overdue {
		ids = append(ids, t.ID)
		d.logf("%s for %s is overdue, due %s", t.ID, t.Identity, t.Due.UTC().Format(time.RFC3339))
	}
	title := "Seat timer overdue"
	if first.Answer != "" && len(overdue) == 1 {
		title = "Answer not delivered"
		body = fmt.Sprintf("Your answer to %s has not reached the seat.", cmp.Or(first.Identity, first.Session))
	}
	answered := first.Answer != "" && len(overdue) == 1
	d.ping(&ptySession{name: first.Session, role: first.Role, identity: first.Identity},
		title, cleanLine(body, maxNotifyBody), "", notifyAsk{Needs: answered, Quiet: !answered})
	if err := d.timers.markAlerted(ids); err != nil {
		d.logf("could not record the overdue alert: %v", err)
	}
}

func (d *daemon) watchTimers(done <-chan struct{}, every time.Duration) {
	defer d.guard("timers")
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	last := time.Now()
	d.holdLateTimers(last.Add(timerSettle))
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			// A gap this long is a sleep, and the links are down until the next sweep.
			if now := time.Now(); now.Sub(last) > 30*time.Second {
				d.holdLateTimers(now.Add(timerSettle))
			}
			last = time.Now()
			d.fireTimers(time.Now())
			d.takeOverTimers(time.Now())
			d.fireDeadlines(time.Now())
		}
	}
}

// timerDone forgets a timer whose message is settled for good.
func (d *daemon) timerDone(id string) {
	if claimed, ok := strings.CutPrefix(id, takeoverPrefix); ok {
		d.finishTakeover(claimed)
		return
	}
	if !strings.HasPrefix(id, timerIDPrefix) {
		return
	}
	held, err := d.timers.remove(id)
	if err != nil {
		d.logf("could not forget %s, so it may fire again after a restart: %v", id, err)
	}
	if held {
		d.pushSessions()
	}
}

// timerTyped settles a timer typed into a seat but never confirmed, since typing it
// again acts twice (COI-5022). Kai is told once.
func (d *daemon) timerTyped(id, reason string) {
	if !strings.HasPrefix(id, timerIDPrefix) {
		return
	}
	index := slices.IndexFunc(d.timers.snapshot(), func(t seatTimer) bool { return t.ID == id })
	if index < 0 {
		return
	}
	t := d.timers.snapshot()[index]
	held, err := d.timers.remove(id)
	if err != nil {
		d.logf("could not forget %s, so it may fire again after a restart: %v", id, err)
	}
	if !held {
		return
	}
	d.logf("%s was typed into %s without confirmation (%s), so it is not typed again", id, t.Session, reason)
	body := fmt.Sprintf("%s's timer due %s was typed but not confirmed, and is not sent again.",
		cmp.Or(t.Identity, t.Session), t.Due.UTC().Format("15:04Z"))
	d.ping(&ptySession{name: t.Session, role: t.Role, identity: t.Identity},
		"Seat timer unconfirmed", cleanLine(body, maxNotifyBody), "", notifyAsk{Quiet: true})
	d.pushSessions()
}

// addTimer arms a timer for the seat the token names, and no other.
func (d *daemon) addTimer(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, errors.New("the token names no live session, and a timer belongs to one"))
	}
	now := time.Now().Round(0)
	switch {
	case strings.TrimSpace(message.Body) == "":
		return withExit(exitUsage, errors.New("the timer's prompt is empty"))
	case len(message.Body) > maxTimerBody:
		return withExit(exitUsage, fmt.Errorf("a timer's prompt is at most %d bytes, so name a file or a record instead", maxTimerBody))
	case message.Due == nil || !message.Due.After(now):
		return withExit(exitUsage, errors.New("a timer is due in the future"))
	case message.Due.Sub(now) > maxTimerAhead:
		return withExit(exitUsage, fmt.Errorf("a timer is due within %d days", int(maxTimerAhead/(24*time.Hour))))
	}
	held := 0
	for _, t := range d.timers.snapshot() {
		if t.follows(s) && !t.internal() {
			held++
		}
	}
	if held >= maxSeatTimers {
		return withExit(exitUsage, fmt.Errorf("this seat already holds %d timers, so cancel one first", held))
	}
	t := seatRef(s)
	t.ID, t.Prompt, t.Due, t.Created = timerIDPrefix+randomID(4), message.Body, message.Due.UTC(), now.UTC()
	if err := d.timers.add(t); err != nil {
		return fmt.Errorf("the timer was not armed, since it could not be written to disk: %w", err)
	}
	d.logf("%s armed by %s, due %s", t.ID, s.name, t.Due.Format(time.RFC3339))
	d.pushSessions()
	view := t.view(s.name)
	return cl.c.write(frame{Type: "timer_added", ID: message.ID, Timers: []timerView{view}})
}

// listTimers is every timer on this host, including one whose seat is not live.
func (d *daemon) listTimers(cl *client, message frame) error {
	seats := d.liveSeats()
	views := []timerView{}
	for _, t := range d.timers.snapshot() {
		if t.internal() {
			continue
		}
		session := ""
		if s := timerSeat(t, seats); s != nil {
			session = s.name
		}
		views = append(views, t.view(session))
	}
	return cl.c.write(frame{Type: "timers", ID: message.ID, Timers: views})
}

// cancelTimer is for the timer's own seat, the operator, and the roles that may drop
// a message.
func (d *daemon) cancelTimer(cl *client, message frame) error {
	caller := d.byToken(message.Token)
	if caller == nil && d.clientDescendsFrom(cl, d.sessionRoots()) {
		return withExit(exitUsage, errors.New("a process inside a session must present its session token to cancel a timer"))
	}
	timers := d.timers.snapshot()
	index := slices.IndexFunc(timers, func(t seatTimer) bool { return t.ID == message.Target })
	if index < 0 {
		return withExit(exitUsage, fmt.Errorf("no timer %q is pending. `treectl timer list` shows them", message.Target))
	}
	t := timers[index]
	if caller != nil && !t.follows(caller) && !clearRoles[caller.role] {
		return withExit(exitUsage, fmt.Errorf("%s belongs to %s, and only that seat, the operator or the director cancels it", t.ID, t.Identity))
	}
	if _, err := d.timers.remove(t.ID); err != nil {
		return fmt.Errorf("could not cancel %s: %w", t.ID, err)
	}
	// A due timer may already be queued, and a cancel takes it back out.
	d.withdrawQueued(t.ID)
	d.pushSessions()
	return cl.c.write(frame{Type: "timer_cancelled", ID: message.ID, Text: t.ID + " cancelled"})
}

// withdrawQueued takes an untyped message out of whichever queue holds it.
func (d *daemon) withdrawQueued(id string) {
	for _, s := range d.liveSeats() {
		var taken *pendingSend
		s.mu.Lock()
		s.pending = slices.DeleteFunc(s.pending, func(p *pendingSend) bool {
			if p == s.sending || p.snapshot().ID != id {
				return false
			}
			taken = p
			return true
		})
		s.mu.Unlock()
		if taken != nil {
			taken.setState("failed", "its timer was cancelled before it was typed")
			s.saveMail()
			s.nudge()
		}
	}
}

// timersLeft is a sentence naming the armed timers a close of s leaves for its
// conversation, or "" for none (COI-5370).
func (d *daemon) timersLeft(s *ptySession) string {
	var left []string
	for _, t := range d.timers.snapshot() {
		if t.Answer == "" && t.follows(s) {
			left = append(left, fmt.Sprintf("%s due %s %q", t.ID, t.Due.UTC().Format("01-02 15:04Z"), cleanLine(t.Prompt, 48)))
		}
	}
	if len(left) == 0 {
		return ""
	}
	return fmt.Sprintf(". It left %d armed timer(s) for its conversation, which `treectl timer cancel <id>` cancels: %s",
		len(left), strings.Join(left, "; "))
}
