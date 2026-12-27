package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/urfave/cli/v3"
)

// keepSeatsEnv names the roles this host keeps one live seat of, comma-separated. It is
// operator-local, and unset keeps none (COI-5052, references/kept-seats.md).
const keepSeatsEnv = "ATERM_KEEP_SEATS"

const hostKeepFeature = "host-keep"

// Vars, for tests. keepGrace holds off a first launch until held sessions are adopted and
// mesh links are up.
var (
	keepEvery      = 15 * time.Second
	keepGrace      = time.Minute
	keepBackoff    = 30 * time.Second
	keepBackoffMax = 30 * time.Minute
	keepSettled    = 10 * time.Minute
)

// keptSeat is a kept role as `host_keep` answers it: its seat, or why it has none.
type keptSeat struct {
	Role    string `json:"role"`
	Session string `json:"session,omitempty"`
	Why     string `json:"why,omitempty"`
}

type seatKeeper struct {
	roles []string
	// neighbor names a seat of a role another daemon on this machine runs, or "".
	neighbor func(role string) string

	mu    sync.Mutex
	slots map[string]*keepSlot
	held  map[string]int
}

type keepSlot struct {
	// up is since when a seat has filled the role, zero for none.
	up      time.Time
	away    bool
	session string

	wait time.Duration
	next time.Time

	launching bool
	// launched is a finished launch the next tick has not read.
	launched *error

	failed, why string
}

func newSeatKeeper(roles []string, neighbor func(string) string, now time.Time) *seatKeeper {
	k := &seatKeeper{roles: roles, neighbor: neighbor, slots: map[string]*keepSlot{}, held: map[string]int{}}
	for _, role := range roles {
		k.slots[role] = &keepSlot{next: now.Add(keepGrace), why: "the daemon has just started"}
	}
	return k
}

// hold keeps a role from being launched while something else is replacing its seat.
func (k *seatKeeper) hold(role string) (release func()) {
	if k == nil {
		return func() {}
	}
	k.mu.Lock()
	k.held[role]++
	k.mu.Unlock()
	return func() {
		k.mu.Lock()
		k.held[role]--
		k.mu.Unlock()
	}
}

func (k *seatKeeper) report() []keptSeat {
	if k == nil {
		return nil
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	kept := make([]keptSeat, 0, len(k.roles))
	for _, role := range k.roles {
		slot := k.slots[role]
		kept = append(kept, keptSeat{Role: role, Session: slot.session, Why: slot.why})
	}
	return kept
}

func (slot *keepSlot) short(now time.Time, why string) {
	slot.wait = min(max(2*slot.wait, keepBackoff), keepBackoffMax)
	slot.next = now.Add(slot.wait)
	slot.failed = why
}

// startKeeper keeps the roles until stop, which returns once no further launch can begin.
func (d *daemon) startKeeper() (stop func()) {
	if d.keeper == nil {
		return func() {}
	}
	done, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		defer d.guard("seat keeper")
		tick := time.NewTicker(keepEvery)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case now := <-tick.C:
				for _, role := range d.keeper.roles {
					d.keepRole(role, now)
				}
			}
		}
	}()
	return func() {
		close(done)
		<-finished
	}
}

// keepRole is one look at one kept role. Only the keeper's goroutine calls it.
func (d *daemon) keepRole(role string, now time.Time) {
	k := d.keeper
	k.mu.Lock()
	busy := k.held[role] > 0 || k.slots[role].launching
	k.mu.Unlock()
	if busy {
		return
	}
	// Asked with no lock held, since a neighbor is asked over the mesh.
	seat, away := d.localSeatOf(role), false
	if seat == "" {
		seat = k.neighbor(role)
		away = seat != ""
	}
	refused := d.seatRoom(role)
	awaited := d.awaitsSeat(role)

	k.mu.Lock()
	defer k.mu.Unlock()
	slot := k.slots[role]
	if k.held[role] > 0 {
		return
	}
	if result := slot.launched; result != nil {
		slot.launched = nil
		if *result != nil {
			slot.short(now, "launching it failed: "+clipTo((*result).Error(), maxReason))
		} else if slot.up.IsZero() {
			// So a seat that ended before this look still counts as a short life.
			slot.up = now
		}
	}
	if seat != "" {
		if slot.up.IsZero() {
			slot.up = now
		}
		slot.session, slot.away, slot.why = seat, away, ""
		if !away && now.Sub(slot.up) >= keepSettled {
			slot.wait, slot.failed = 0, ""
		}
		return
	}
	if !slot.up.IsZero() {
		switch {
		case slot.away:
			// A neighbor restarting drops its link for a moment, which is no reason to
			// open a second seat.
			slot.next = now.Add(keepGrace)
		case now.Sub(slot.up) < keepSettled:
			slot.short(now, "its last seat ended within "+keepSettled.String())
		default:
			slot.wait, slot.failed, slot.next = 0, "", now
		}
		slot.up, slot.session, slot.away = time.Time{}, "", false
	}
	switch {
	case refused != nil:
		slot.why = refused.Error()
	case awaited:
		slot.why = "a send is already opening one"
	case now.Before(slot.next):
		slot.why = fmt.Sprintf("next launch at %s", slot.next.Format(time.TimeOnly))
		if slot.failed != "" {
			slot.why = slot.failed + ", " + slot.why
		}
	default:
		slot.launching, slot.why = true, "launching"
		d.logf("opening a %s seat, which this host keeps", role)
		go d.launchKept(role)
	}
}

func (d *daemon) launchKept(role string) {
	defer d.guard("seat keeper launch")
	err := d.launch(role, "")
	if err != nil {
		d.logf("could not open the kept %s seat: %v", role, err)
	}
	d.keeper.mu.Lock()
	defer d.keeper.mu.Unlock()
	d.keeper.slots[role].launching, d.keeper.slots[role].launched = false, &err
}

// localSeatOf is this daemon's first live seat of role by name, or "".
func (d *daemon) localSeatOf(role string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	names := []string{}
	for name, s := range d.sessions {
		if s.role == role {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return slices.Min(names)
}

// neighborSeatOf is a seat of role on a linked daemon of this same machine, as name@host.
func (d *daemon) neighborSeatOf(role string) string {
	if d.node == "" {
		return ""
	}
	near := slices.DeleteFunc(d.mesh.links(), func(link *meshLink) bool { return link.node != d.node })
	for _, peer := range d.meshPeersOf(near) {
		for _, seat := range peer.seats {
			if seat.Role == role {
				return seat.To
			}
		}
	}
	return ""
}

// awaitsSeat is a send that asked for a seat of role and has not been taken by one.
func (d *daemon) awaitsSeat(role string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(d.orphans, func(p *pendingSend) bool { return p.target == role })
}

func newHostKeepCommand() *cli.Command {
	return &cli.Command{
		Name:  "keep",
		Usage: "print the roles this host keeps a seat of, and what fills each",
		Description: "The list is the daemon's --keep-seats or " + keepSeatsEnv + ". A kept role with no live seat\n" +
			"gets a headless one, so closing it opens another. To stop, take the role off the list and\n" +
			"restart the daemon.",
		Action: func(_ context.Context, cmd *cli.Command) error {
			c, err := dialDaemon(true)
			if err != nil {
				return withExit(exitMissing, err)
			}
			defer c.Close()
			if !slices.Contains(c.features, hostKeepFeature) {
				return errors.New("the running treehouse daemon predates kept seats. Restart it on the installed build")
			}
			reply, err := c.request(frame{Type: "host_keep"})
			if err != nil {
				return err
			}
			writer := cmd.Root().Writer
			if len(reply.Kept) == 0 {
				_, err = fmt.Fprintln(writer, "this host keeps no seat")
				return err
			}
			for _, kept := range reply.Kept {
				state := kept.Session
				if state == "" {
					state = "no seat: " + kept.Why
				}
				if _, err := fmt.Fprintf(writer, "%-20s %s\n", kept.Role, state); err != nil {
					return err
				}
			}
			return nil
		},
	}
}
