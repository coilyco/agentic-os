package main

import (
	"slices"
	"sort"
)

// reconcileCanonicalPins pins one live seat per configured role while this host holds
// the pin, else none (COI-6524, COI-6559). Call it with no lock held. See pins.md.
func (d *daemon) reconcileCanonicalPins(ended ...*ptySession) {
	if len(d.canonicalPinRoles) == 0 {
		return
	}
	d.mu.Lock()
	seats := map[string][]*ptySession{}
	for _, s := range d.sessions {
		if slices.Contains(d.canonicalPinRoles, s.role) {
			seats[s.role] = append(seats[s.role], s)
		}
	}
	d.mu.Unlock()
	held := d.pinsHeld()
	change := func(set *pinSet) {
		for _, gone := range ended {
			if slices.Contains(d.canonicalPinRoles, gone.role) {
				set.Pinned, set.Unpinned = without(set.Pinned, gone.name), without(set.Unpinned, gone.name)
			}
		}
		for _, live := range seats {
			keep := ""
			if held {
				keep = canonicalSeat(set, live)
			}
			for _, s := range live {
				*set = withCanonicalPin(*set, s.name, s.name == keep)
			}
		}
	}
	before := d.pins.snapshot()
	preview := pinSet{Pinned: slices.Clone(before.Pinned), Unpinned: slices.Clone(before.Unpinned)}
	change(&preview)
	if slices.Equal(preview.Pinned, before.Pinned) && slices.Equal(preview.Unpinned, before.Unpinned) {
		return
	}
	set, err := d.pins.apply(change)
	if err != nil {
		d.logf("canonical pins were not kept: %v", err)
		return
	}
	d.logf("canonical pins are now %v", set.Pinned)
	d.broadcast(frame{Type: "pins", Pins: &set})
}

// canonicalSeat is the last of live the person pinned by name, else the newest of them.
func canonicalSeat(set *pinSet, live []*ptySession) string {
	best, at := "", -1
	for _, s := range live {
		if i := slices.Index(set.Pinned, s.name); i > at {
			best, at = s.name, i
		}
	}
	if best != "" {
		return best
	}
	sort.Slice(live, func(i, j int) bool {
		if !live[i].started.Equal(live[j].started) {
			return live[i].started.After(live[j].started)
		}
		return live[i].name < live[j].name
	})
	return live[0].name
}

// withCanonicalPin puts name in the pins when keep, else in the unpins. It leaves a set
// that already says so alone, so the order a pin was made in survives.
func withCanonicalPin(set pinSet, name string, keep bool) pinSet {
	pinned, unpinned := slices.Contains(set.Pinned, name), slices.Contains(set.Unpinned, name)
	if keep && pinned && !unpinned || !keep && unpinned && !pinned {
		return set
	}
	set.Pinned, set.Unpinned = without(slices.Clone(set.Pinned), name), without(slices.Clone(set.Unpinned), name)
	if keep {
		set.Pinned = append(set.Pinned, name)
	} else {
		set.Unpinned = append(set.Unpinned, name)
	}
	return set
}
