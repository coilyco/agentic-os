package main

import (
	"slices"
	"sync"
	"time"
)

// The fleet pin budget (COI-6559): one pin while a person types at the anchor host,
// else one per other host. See references/pins.md.
const (
	pinBudgetFeature = "pin-budget"
	meshPinPresence  = "mesh_pin_presence"
	// inputCheckGap paces judging input as a person's, which walks the process table.
	inputCheckGap = 2 * time.Second
)

// pinBudgetPace is how long a person counts present, how often the anchor speaks, and
// how long a peer believes it. The lease ending gives pins back. Tests shorten it.
var pinBudgetPace = struct{ window, tick, lease time.Duration }{5 * time.Minute, 15 * time.Second, 45 * time.Second}

type pinBudget struct {
	mu      sync.Mutex
	input   time.Time
	checked time.Time
	// leases is when each anchor's word to this host ends, by the host that sent it.
	leases map[string]time.Time
	poke   chan struct{}
}

// hereAt says a person typed at this anchor within the window.
func (b *pinBudget) hereAt(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.input.IsZero() && now.Sub(b.input) < pinBudgetPace.window
}

// pinsHeld says whether this host keeps its canonical seats pinned right now.
func (d *daemon) pinsHeld() bool {
	now := time.Now()
	if d.pinAnchor {
		return d.budget.hereAt(now)
	}
	d.budget.mu.Lock()
	defer d.budget.mu.Unlock()
	for _, until := range d.budget.leases {
		if until.After(now) {
			return false
		}
	}
	return true
}

// notePerson records a person typing at this anchor. A tailnet device or a process
// inside a seat does not count.
func (d *daemon) notePerson(cl *client) {
	if !d.pinAnchor || cl.remote {
		return
	}
	now := time.Now()
	b := &d.budget
	b.mu.Lock()
	if now.Sub(b.checked) < inputCheckGap {
		b.mu.Unlock()
		return
	}
	b.checked = now
	b.mu.Unlock()
	if d.typingRefusal(cl, "") != nil {
		return
	}
	b.mu.Lock()
	arrived := b.input.IsZero() || now.Sub(b.input) >= pinBudgetPace.window
	b.input = now
	poke := b.poke
	b.mu.Unlock()
	if arrived && poke != nil {
		select {
		case poke <- struct{}{}:
		default:
		}
	}
}

// keepPinBudget tells the links whether a person is here and settles this host's pins,
// each tick and when a person arrives.
func (d *daemon) keepPinBudget(done <-chan struct{}) {
	defer d.guard("pin budget")
	d.budget.mu.Lock()
	d.budget.poke = make(chan struct{}, 1)
	poke := d.budget.poke
	d.budget.mu.Unlock()
	ticker := time.NewTicker(pinBudgetPace.tick)
	defer ticker.Stop()
	told := false
	for {
		if d.pinAnchor {
			here := d.budget.hereAt(time.Now())
			if here || told {
				d.tellPinPresence(here)
			}
			told = here
		}
		d.reconcileCanonicalPins()
		select {
		case <-done:
			return
		case <-ticker.C:
		case <-poke:
		}
	}
}

// tellPinPresence sends each link a lease while a person is here, and none once gone.
func (d *daemon) tellPinPresence(here bool) {
	var due *time.Time
	if here {
		until := time.Now().Add(pinBudgetPace.lease)
		due = &until
	}
	for _, link := range d.mesh.links() {
		if !link.has(pinBudgetFeature) {
			continue
		}
		go func() {
			if _, err := link.call(frame{Type: meshPinPresence, Due: due}, meshPace.call); err != nil {
				d.logf("could not tell %s about the pins: %v", link.host, err)
			}
		}()
	}
}

// meshPinPresent takes a linked anchor's word. An anchor holds by its own typing alone.
func (d *daemon) meshPinPresent(link *meshLink, message frame) frame {
	if d.pinAnchor {
		return frame{}
	}
	d.budget.mu.Lock()
	if d.budget.leases == nil {
		d.budget.leases = map[string]time.Time{}
	}
	if message.Due == nil {
		delete(d.budget.leases, link.host)
	} else {
		// A peer cannot hold the pins down longer than one lease, whatever it says.
		until := *message.Due
		if most := time.Now().Add(pinBudgetPace.lease); until.After(most) {
			until = most
		}
		d.budget.leases[link.host] = until
	}
	d.budget.mu.Unlock()
	d.reconcileCanonicalPins()
	return frame{}
}

// attachPinned marks each seat as this daemon's pins show it, for a client elsewhere.
func (d *daemon) attachPinned(views []sessionView) {
	set := d.pins.snapshot()
	roster, ok := d.cachedRoster()
	for i := range views {
		name := views[i].Name
		pinned := slices.Contains(set.Pinned, name) ||
			(ok && coordinatorRole(roster, views[i].Role) && !slices.Contains(set.Unpinned, name))
		views[i].Pinned = &pinned
	}
}
