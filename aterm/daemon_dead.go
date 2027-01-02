package main

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// A dead seat is one whose holder went without an exit, seen or found by the sweep.
// See .agents/skills/tooling-aterm-client/references/dead-seats.md.
const (
	deadSweepEvery   = 30 * time.Second
	deadRefreshEvery = time.Hour
	// deadSeatWindow and deadSeatCap bound what the sessions frame offers to reopen.
	deadSeatWindow = 7 * 24 * time.Hour
	deadSeatCap    = 12
)

// deadSeat is one entry of the `dead` list beside a sessions frame's seats.
type deadSeat struct {
	Name     string    `json:"name"`
	Ref      string    `json:"ref"`
	Role     string    `json:"role"`
	Identity string    `json:"identity,omitempty"`
	Seat     string    `json:"seat"`
	Started  time.Time `json:"started"`
	Ended    time.Time `json:"ended"`
}

// watchDead sweeps until done, after runDaemon's startup sweep. The list is rebuilt on a
// mark or hourly, since finding a non-claude conversation reads that harness's files.
func (d *daemon) watchDead(done <-chan struct{}, every time.Duration) {
	defer d.guard("dead seat sweep")
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	refreshed := time.Now()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if d.sweepDead() > 0 || time.Since(refreshed) >= deadRefreshEvery {
				d.refreshDead()
				refreshed = time.Now()
			}
		}
	}
}

// sweepDead marks dead every open record whose session this daemon does not hold.
// It runs only after adoptHolders, so by then a holder still alive is a session here.
func (d *daemon) sweepDead() int {
	// A holder that answered but failed adoption still runs its seat, and its name
	// is unknown, so no record can be called dead until a restart adopts it.
	if d.ledgerDir == "" || d.unadopted.Load() > 0 {
		return 0
	}
	marked := 0
	d.ledgerMu.Lock()
	entries := readLedger(d.ledgerDir)
	live := d.liveStarts()
	now := time.Now().UTC()
	for _, entry := range entries {
		if entry.Ended != nil {
			continue
		}
		if started, ok := live[entry.Name]; ok && started.Equal(entry.Started) {
			continue
		}
		entry.Ended, entry.Lost = &now, true
		if err := writeLedger(d.ledgerDir, entry); err != nil {
			d.logf("could not mark %s dead: %v", entry.Name, err)
			continue
		}
		d.logf("marked %s dead: no holder answers for it", entry.Name)
		marked++
	}
	d.ledgerMu.Unlock()
	return marked
}

// liveStarts is each held seat's name and start, the pair a ledger record carries.
func (d *daemon) liveStarts() map[string]time.Time {
	d.mu.Lock()
	defer d.mu.Unlock()
	live := make(map[string]time.Time, len(d.sessions))
	for name, s := range d.sessions {
		live[name] = s.started
	}
	return live
}

// refreshDead rereads the ledger into the list the sessions frames carry, and
// pushes the roster when the list changed.
func (d *daemon) refreshDead() {
	if d.ledgerDir == "" {
		return
	}
	dead := deadSeats(readLedger(d.ledgerDir), d.liveRefs(), time.Now())
	d.mu.Lock()
	changed := !slices.Equal(dead, d.dead)
	d.dead = dead
	d.mu.Unlock()
	if changed {
		d.pushSessions()
	}
}

func (d *daemon) deadList() []deadSeat {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.dead
}

// deadSeats is the newest dead records that still have a conversation to resume,
// leaving out one reopened since, by Treehouse or by a later launch of its conversation.
func deadSeats(entries []ledgerEntry, liveRefs map[string]string, now time.Time) []deadSeat {
	resumed := resumedAtOf(entries)
	var dead []deadSeat
	for index := len(entries) - 1; index >= 0 && len(dead) < deadSeatCap; index-- {
		entry := entries[index]
		if now.Sub(entry.Started) > deadSeatWindow || !stillDead(entry, entries, resumed, liveRefs) {
			continue
		}
		dead = append(dead, deadSeat{
			Name: entry.Name, Ref: sessionRef(entry.Name, entry.Started), Role: entry.Role, Identity: entry.Identity, Seat: entry.Seat,
			Started: entry.Started.UTC(), Ended: entry.Ended.UTC(),
		})
	}
	return dead
}

// resumedAtOf is the newest start of each conversation, which tells a seat resumed since.
func resumedAtOf(entries []ledgerEntry) map[string]time.Time {
	resumed := map[string]time.Time{}
	for _, entry := range entries {
		if entry.Conversation != "" && entry.Started.After(resumed[entry.Conversation]) {
			resumed[entry.Conversation] = entry.Started
		}
	}
	return resumed
}

// stillDead is whether a record is a lost seat nobody brought back, by Treehouse, by a
// dismissal, or by a later launch of its conversation, and its harness can resume it.
func stillDead(entry ledgerEntry, entries []ledgerEntry, resumed map[string]time.Time, liveRefs map[string]string) bool {
	if !entry.Lost || entry.Ended == nil || entry.Reopened != nil || entry.Dismissed != nil {
		return false
	}
	if liveRefs[entry.Name] == sessionRef(entry.Name, entry.Started) {
		return false
	}
	if entry.Conversation != "" && resumed[entry.Conversation].After(entry.Started) {
		return false
	}
	_, err := resumeHarnessArgs(entry, entries)
	return err == nil
}

// stampReopened marks a record reopened, so it leaves the dead list for good.
func (d *daemon) stampReopened(entry ledgerEntry) {
	if err := d.stampRecord(entry.Name, entry.Started, func(held *ledgerEntry, now time.Time) { held.Reopened = &now }); err != nil {
		d.logf("could not mark %s reopened: %v", entry.Name, err)
	}
}

// stampRecord sets a time on the record of name and start, then pushes the dead list.
func (d *daemon) stampRecord(name string, started time.Time, stamp func(*ledgerEntry, time.Time)) error {
	if d.ledgerDir == "" {
		return nil
	}
	var failed error
	d.ledgerMu.Lock()
	for _, held := range readLedger(d.ledgerDir) {
		if held.Name != name || !held.Started.Equal(started) {
			continue
		}
		stamp(&held, time.Now().UTC())
		if err := writeLedger(d.ledgerDir, held); err != nil {
			failed = err
		}
	}
	d.ledgerMu.Unlock()
	d.refreshDead()
	return failed
}

// dismissSeat takes a dead seat off the dead list for good. Its ledger record stays, so
// `treectl resume` still finds the conversation (COI-4018). Target: `name` or `name@ref`.
func (d *daemon) dismissSeat(cl *client, message frame) error {
	if cl.web {
		if err := d.typingRefusal(cl, "a process inside an aterm session cannot dismiss a seat as the operator"); err != nil {
			return err
		}
	}
	target, ref := splitRef(message.Target)
	if target == "" {
		return withExit(exitUsage, errors.New("dismiss needs the name of a dead seat"))
	}
	d.refreshDead()
	for _, seat := range d.deadList() {
		if seat.Name != target || (ref != "" && seat.Ref != ref) {
			continue
		}
		if err := d.stampRecord(seat.Name, seat.Started, func(held *ledgerEntry, now time.Time) { held.Dismissed = &now }); err != nil {
			return fmt.Errorf("could not mark %s dismissed: %w", target, err)
		}
		return cl.c.write(frame{Type: "dismissed", ID: message.ID, Session: target})
	}
	return withExit(exitUsage, fmt.Errorf("%s is not on the dead list, so there is nothing to dismiss", target))
}
