package main

import (
	"time"
)

// A seat a host or holder restart ended is reopened when the daemon starts (COI-6291).
// See .agents/skills/tooling-aterm-client/references/dead-seats.md.
const (
	// autoReopenEnv is the switch, 0 for off. Window and rate are read the same way.
	autoReopenEnv       = "ATERM_AUTO_REOPEN"
	autoReopenWindowEnv = "ATERM_AUTO_REOPEN_WINDOW"
	autoReopenRateEnv   = "ATERM_AUTO_REOPEN_PER_MINUTE"

	defaultAutoReopenWindow = 10 * time.Minute
	defaultAutoReopenRate   = 3
	autoReopenEvery         = time.Minute
)

// autoReopenSettings is the daemon's own. The zero value is off, so a test daemon never
// relaunches a seat unasked.
type autoReopenSettings struct {
	Enabled   bool
	Window    time.Duration
	PerMinute int
}

// autoReopenQueue is the lost, unclaimed records that ended within window of start,
// newest first. A close or reload writes an exit code and no `lost`, so none queue.
func autoReopenQueue(entries []ledgerEntry, liveRefs map[string]string, start time.Time, window time.Duration) []ledgerEntry {
	resumed := resumedAtOf(entries)
	var queue []ledgerEntry
	for index := len(entries) - 1; index >= 0; index-- {
		entry := entries[index]
		if entry.Ended == nil || entry.Ended.Before(start.Add(-window)) || !stillDead(entry, entries, resumed, liveRefs) {
			continue
		}
		queue = append(queue, entry)
	}
	return queue
}

// watchAutoReopen reopens the queue taken at start, PerMinute seats a batch. The batch
// size is the only stagger, so a restart's seats never all launch at once.
func (d *daemon) watchAutoReopen(done <-chan struct{}, settings autoReopenSettings, start time.Time, every time.Duration) {
	defer d.guard("auto reopen")
	if !settings.Enabled || settings.PerMinute <= 0 || d.ledgerDir == "" {
		return
	}
	queue := autoReopenQueue(d.entries(), d.liveRefs(), start, settings.Window)
	if len(queue) == 0 {
		return
	}
	d.logf("auto-reopen: %d seat(s) were lost within %s before this start, reopening %d a minute", len(queue), settings.Window, settings.PerMinute)
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for len(queue) > 0 {
		queue = d.autoReopenBatch(queue, settings.PerMinute)
		if len(queue) == 0 {
			return
		}
		select {
		case <-done:
			return
		case <-ticker.C:
		}
	}
}

// autoReopenBatch reopens up to limit seats and returns the rest. A seat that fails
// leaves the queue for the dead list, so this start never retries it.
func (d *daemon) autoReopenBatch(queue []ledgerEntry, limit int) []ledgerEntry {
	for ; limit > 0 && len(queue) > 0; queue = queue[1:] {
		entry := queue[0]
		if !d.stillOwed(entry) {
			continue
		}
		if err := d.seatRoom(entry.Role); err != nil {
			d.logf("auto-reopen of %s skipped, it stays on the dead list: %v", entry.Name, err)
			continue
		}
		limit--
		if err := d.reopen(entry); err != nil {
			d.logf("auto-reopen of %s failed, it stays on the dead list: %v", entry.Name, err)
			continue
		}
		d.stampReopened(entry)
		d.logf("auto-reopened %s as %s after its holder was lost", entry.Name, entry.Role)
	}
	return queue
}

// stillOwed rereads the ledger, since a person may have dismissed or reopened the seat
// in the minutes since the queue was taken.
func (d *daemon) stillOwed(entry ledgerEntry) bool {
	entries := d.entries()
	for _, held := range entries {
		if held.Name == entry.Name && held.Started.Equal(entry.Started) {
			return stillDead(held, entries, resumedAtOf(entries), d.liveRefs())
		}
	}
	return false
}

// liveRefs is each held seat's name and ref, the pair a dead record is compared with.
func (d *daemon) liveRefs() map[string]string {
	refs := map[string]string{}
	for name, started := range d.liveStarts() {
		refs[name] = sessionRef(name, started)
	}
	return refs
}
