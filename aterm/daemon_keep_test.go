package main

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type keepRig struct {
	t        *testing.T
	d        *daemon
	now      time.Time
	launches atomic.Int32
	// result is what the next launch returns, and neighbor the seat a peer runs.
	result   error
	neighbor string
}

func newKeepRig(t *testing.T) *keepRig {
	t.Helper()
	r := &keepRig{t: t, d: newDaemon(func(string, ...any) {}), now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	r.d.launch = func(string, string) error {
		r.launches.Add(1)
		return r.result
	}
	r.d.keeper = newSeatKeeper([]string{"lead"}, func(string) string { return r.neighbor }, r.now)
	return r
}

// look moves the clock, looks once, waits out a launch, and returns the launch count.
func (r *keepRig) look(later time.Duration) int {
	r.t.Helper()
	r.now = r.now.Add(later)
	r.d.keepRole("lead", r.now)
	for waited := 0; ; waited++ {
		r.d.keeper.mu.Lock()
		launching := r.d.keeper.slots["lead"].launching
		r.d.keeper.mu.Unlock()
		if !launching {
			return int(r.launches.Load())
		}
		if waited > 500 {
			r.t.Fatal("the launch never finished")
		}
		time.Sleep(time.Millisecond)
	}
}

func (r *keepRig) seat(name string) { r.d.sessions[name] = &ptySession{name: name, role: "lead"} }
func (r *keepRig) end(name string)  { delete(r.d.sessions, name) }
func (r *keepRig) report() keptSeat { return r.d.keeper.report()[0] }
func (r *keepRig) want(launches int, got int, when string) {
	r.t.Helper()
	if got != launches {
		r.t.Fatalf("%s: %d launches, want %d (%q)", when, got, launches, r.report().Why)
	}
}

func TestKeeperOpensAMissingSeatAfterItsGrace(t *testing.T) {
	r := newKeepRig(t)
	r.want(0, r.look(keepGrace/2), "inside the grace")
	r.want(1, r.look(keepGrace), "past it")
	r.seat("lead-a")
	r.want(1, r.look(keepEvery), "with a seat up")
	if got := r.report(); got.Session != "lead-a" || got.Why != "" {
		t.Fatalf("report = %+v", got)
	}
}

func TestKeeperBacksOffAFailingLaunch(t *testing.T) {
	r := newKeepRig(t)
	r.result = errors.New("no such role")
	r.want(1, r.look(keepGrace), "first try")
	r.want(1, r.look(keepEvery), "reading the failure")
	if why := r.report().Why; !strings.Contains(why, "no such role") || !strings.Contains(why, "next launch at") {
		t.Fatalf("why = %q", why)
	}
	r.want(2, r.look(keepBackoff), "after the first wait")
	r.want(2, r.look(keepEvery), "reading the second failure")
	r.want(2, r.look(keepBackoff), "the wait has doubled")
	r.want(3, r.look(keepBackoff), "after the second wait")
}

func TestKeeperBacksOffASeatThatDiesYoung(t *testing.T) {
	r := newKeepRig(t)
	r.want(1, r.look(keepGrace), "first launch")
	// It ended before the keeper ever saw it.
	r.want(1, r.look(keepEvery), "reading the launch")
	r.want(1, r.look(keepEvery), "a young death waits")
	r.want(2, r.look(keepBackoff), "after the wait")
}

func TestKeeperReopensASettledSeatAtOnce(t *testing.T) {
	r := newKeepRig(t)
	r.seat("lead-a")
	r.want(0, r.look(keepGrace), "a seat is already up")
	r.want(0, r.look(keepSettled), "it settles")
	r.end("lead-a")
	r.want(1, r.look(keepEvery), "closing it opens another")
}

func TestKeeperCountsANeighborsSeat(t *testing.T) {
	r := newKeepRig(t)
	r.neighbor = "lead-b@pod"
	r.want(0, r.look(keepGrace), "the neighbor runs it")
	if got := r.report().Session; got != "lead-b@pod" {
		t.Fatalf("session = %q", got)
	}
	r.neighbor = ""
	r.want(0, r.look(keepEvery), "a dropped link waits")
	r.want(1, r.look(keepGrace), "and then fills the role")
}

func TestKeeperLeavesARoleBeingReplaced(t *testing.T) {
	r := newKeepRig(t)
	release := r.d.keeper.hold("lead")
	r.want(0, r.look(keepGrace), "held")
	release()
	r.want(1, r.look(keepEvery), "released")
}

func TestKeeperLeavesARoleASendIsOpening(t *testing.T) {
	r := newKeepRig(t)
	r.d.orphans = []*pendingSend{{target: "lead"}}
	r.want(0, r.look(keepGrace), "a send is opening it")
	r.d.orphans = nil
	r.want(1, r.look(keepEvery), "the send gave up")
}

func TestKeeperHoldsToTheHostsRoleListAndLimit(t *testing.T) {
	r := newKeepRig(t)
	r.d.seatRoles = []string{"other"}
	r.want(0, r.look(keepGrace), "not a role this host runs")
	if why := r.report().Why; !strings.Contains(why, "this host runs seats of other only") {
		t.Fatalf("why = %q", why)
	}
	r.d.seatRoles, r.d.seatLimit = nil, 1
	r.d.sessions["other-a"] = &ptySession{name: "other-a", role: "other"}
	r.want(0, r.look(keepEvery), "at the seat limit")
	r.end("other-a")
	r.want(1, r.look(keepEvery), "room again")
}

func TestHostKeepAnswersTheKeptRoles(t *testing.T) {
	testDaemonWith(t, daemonOptions{KeepSeats: []string{"lead"}})
	c, err := dialDaemon(false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	reply, err := c.request(frame{Type: "host_keep"})
	if err != nil {
		t.Fatal(err)
	}
	if len(reply.Kept) != 1 || reply.Kept[0].Role != "lead" || reply.Kept[0].Why == "" {
		t.Fatalf("kept = %+v", reply.Kept)
	}
}
