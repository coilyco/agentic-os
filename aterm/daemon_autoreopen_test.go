package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// autoRig is a daemon whose ledger is the given records and whose relaunch only records
// which seats it was asked for. A name in fail errors instead.
func autoRig(t *testing.T, entries []ledgerEntry, fail ...string) (*daemon, *[]ledgerEntry) {
	t.Helper()
	d := newDaemon(t.Logf)
	d.ledgerDir = t.TempDir()
	var reopened []ledgerEntry
	d.entries = func() []ledgerEntry { return entries }
	d.reopen = func(entry ledgerEntry) error {
		reopened = append(reopened, entry)
		for _, name := range fail {
			if entry.Name == name {
				return errors.New("no holder could be started")
			}
		}
		return nil
	}
	return d, &reopened
}

func lostSeat(name string, start time.Time, endedAfter time.Duration) ledgerEntry {
	ended := start.Add(endedAfter)
	return ledgerEntry{
		Name: name, Role: "eng-platform", Identity: "Bright " + name, Seat: "claude",
		Conversation: "conv-" + name, Started: start, Ended: &ended, Lost: true,
	}
}

func reopenedNames(reopened []ledgerEntry) string {
	names := make([]string, 0, len(reopened))
	for _, entry := range reopened {
		names = append(names, entry.Name)
	}
	return strings.Join(names, ",")
}

func TestAutoReopenTakesOnlyTheLostSeatAndKeepsItsRoleAndIdentity(t *testing.T) {
	start := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	begun := start.Add(-time.Hour)
	closed := lostSeat("closed-by-hand", begun, 59*time.Minute)
	closed.Lost = false
	code := 0
	closed.Code = &code
	dismissed := lostSeat("dismissed", begun.Add(time.Minute), time.Hour)
	stamp := start.Add(-time.Minute)
	dismissed.Dismissed = &stamp
	lost := lostSeat("lost", begun.Add(2*time.Minute), time.Hour)
	lost.Role = "sysadmin-senior"
	entries := []ledgerEntry{closed, dismissed, lost}
	d, reopened := autoRig(t, entries)

	queue := autoReopenQueue(entries, nil, start, defaultAutoReopenWindow)
	rest := d.autoReopenBatch(queue, 3)
	rest = d.autoReopenBatch(rest, 3)

	if len(*reopened) != 1 || len(rest) != 0 {
		t.Fatalf("reopened %q with %d left, want only lost, once", reopenedNames(*reopened), len(rest))
	}
	got := (*reopened)[0]
	if got.Role != "sysadmin-senior" || got.Identity != "Bright lost" || got.Seat != "claude" || got.Conversation != "conv-lost" {
		t.Fatalf("reopened %+v, want its own role, identity, seat and conversation", got)
	}
}

func TestAutoReopenLeavesASeatThatEndedBeforeTheWindow(t *testing.T) {
	start := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	stale := lostSeat("lost-yesterday", start.Add(-30*time.Hour), time.Hour)
	recent := lostSeat("lost-just-now", start.Add(-time.Hour), time.Hour-time.Minute)
	got := autoReopenQueue([]ledgerEntry{stale, recent}, nil, start, defaultAutoReopenWindow)
	if reopenedNames(got) != "lost-just-now" {
		t.Fatalf("queue = %q, want only lost-just-now", reopenedNames(got))
	}
}

func TestAutoReopenIsRateLimitedPerBatch(t *testing.T) {
	start := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	var entries []ledgerEntry
	for index := range 5 {
		entries = append(entries, lostSeat("seat-"+string(rune('a'+index)), start.Add(time.Duration(index-90)*time.Minute), 89*time.Minute))
	}
	d, reopened := autoRig(t, entries)
	queue := autoReopenQueue(entries, nil, start, defaultAutoReopenWindow)
	if len(queue) != 5 {
		t.Fatalf("queue = %q, want all five", reopenedNames(queue))
	}
	queue = d.autoReopenBatch(queue, 3)
	if len(*reopened) != 3 || len(queue) != 2 {
		t.Fatalf("first batch reopened %d with %d left, want 3 and 2", len(*reopened), len(queue))
	}
	queue = d.autoReopenBatch(queue, 3)
	if len(*reopened) != 5 || len(queue) != 0 {
		t.Fatalf("second batch reopened %d in all with %d left, want 5 and 0", len(*reopened), len(queue))
	}
}

func TestAutoReopenNeverRetriesAFailedSeat(t *testing.T) {
	start := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	entries := []ledgerEntry{
		lostSeat("broken", start.Add(-time.Hour), 59*time.Minute),
		lostSeat("fine", start.Add(-30*time.Minute), 59*time.Minute),
	}
	d, reopened := autoRig(t, entries, "broken")
	queue := autoReopenQueue(entries, nil, start, defaultAutoReopenWindow)
	queue = d.autoReopenBatch(queue, 1)
	queue = d.autoReopenBatch(queue, 3)
	queue = d.autoReopenBatch(queue, 3)
	attempts := map[string]int{}
	for _, entry := range *reopened {
		attempts[entry.Name]++
	}
	if attempts["broken"] != 1 || attempts["fine"] != 1 {
		t.Fatalf("attempts = %v, want each seat tried once", attempts)
	}
}

func TestAutoReopenSwitchOffReopensNothing(t *testing.T) {
	start := time.Now().UTC()
	entries := []ledgerEntry{lostSeat("lost-a", start.Add(-time.Hour), 59*time.Minute), lostSeat("lost-b", start.Add(-time.Hour), 59*time.Minute+time.Second)}
	for _, tc := range []struct {
		enabled bool
		want    int
	}{{false, 0}, {true, 2}} {
		d, reopened := autoRig(t, entries)
		done := make(chan struct{})
		d.watchAutoReopen(done, autoReopenSettings{Enabled: tc.enabled, Window: time.Hour, PerMinute: 1}, start, time.Millisecond)
		if len(*reopened) != tc.want {
			t.Fatalf("enabled=%v reopened %d, want %d", tc.enabled, len(*reopened), tc.want)
		}
	}
}
