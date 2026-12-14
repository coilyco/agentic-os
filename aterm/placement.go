package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// A seat started with no host goes to a host the client picks by weight (COI-4101).
// The rule: .agents/skills/tooling-aterm-client/references/placement.md.
const (
	placementFeature   = "placement"
	daemonPlacementEnv = "ATERM_DAEMON_PLACEMENT"
	maxPlacement       = 100
)

// parsePlacement reads --placement. Empty leaves the weight to the host kind.
func parsePlacement(value string) (*int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	weight, err := strconv.Atoi(value)
	if err != nil || weight < 0 || weight > maxPlacement {
		return nil, fmt.Errorf("placement %q should be a whole number from 0 to %d", value, maxPlacement)
	}
	return &weight, nil
}

// placementWeight is the configured weight, else 0 on an ephemeral host, whose
// work ends with it, and 1 on any other.
func (d *daemon) placementWeight() int {
	if d.placement != nil {
		return *d.placement
	}
	if d.hostKind() == hostEphemeral {
		return 0
	}
	return 1
}

// placementPointer is the weight as the welcome carries it, where 0 must still be sent.
func (d *daemon) placementPointer() *int {
	weight := d.placementWeight()
	return &weight
}

// hostSlot is one host a hostless seat may go to. host is "" for this one.
type hostSlot struct {
	host, name    string
	weight, seats int
}

// rankPlacement orders the hosts that take a hostless seat as the client does: higher
// weight, then fewest running seats, then name. A weight of 0 takes none.
func rankPlacement(slots []hostSlot) []hostSlot {
	ranked := slices.DeleteFunc(slices.Clone(slots), func(s hostSlot) bool { return s.weight <= 0 })
	slices.SortFunc(ranked, func(a, b hostSlot) int {
		return cmp.Or(cmp.Compare(b.weight, a.weight), cmp.Compare(a.seats, b.seats), strings.Compare(a.name, b.name))
	})
	return ranked
}

// hostSlots is this host and every linked one that answers.
func (d *daemon) hostSlots() []hostSlot {
	d.mu.Lock()
	local := hostSlot{seats: len(d.sessions)}
	d.mu.Unlock()
	local.weight = d.placementWeight()
	if d.mesh.self != nil {
		if self, err := d.mesh.self(); err == nil {
			local.name = shortName(self)
		}
	}
	if len(d.mesh.links()) == 0 {
		d.sweepMesh(func(string, string) {})
	}
	slots := []hostSlot{local}
	for _, peer := range d.meshPeers() {
		slots = append(slots, hostSlot{host: peer.host, name: peer.host, weight: peer.weight, seats: len(peer.seats)})
	}
	return slots
}

// sendPlaced sends a launch that named no host where placement puts it (COI-4750). It
// reports false when that is this host, which the ordinary local path then serves.
func (d *daemon) sendPlaced(c *conn, message frame, sender *ptySession) (bool, error) {
	role := message.Target
	if message.New {
		if d.session(role) != nil {
			return false, nil
		}
	} else {
		if len(d.resolve(role)) > 0 {
			return false, nil
		}
		name, host, err := d.remoteTarget(role)
		switch {
		case err == nil:
			message.Target = name
			return true, d.sendRemote(c, message, sender, name, host)
		case !errors.Is(err, errMeshTargetNotFound):
			return true, err
		}
	}
	ahead := rankPlacement(d.hostSlots())
	// A host that does not run the role takes no turn. A peer's refusal moves on by itself.
	refusal := seatRoleError(role, d.seatRoles)
	if refusal != nil {
		ahead = slices.DeleteFunc(ahead, func(s hostSlot) bool { return s.host == "" })
	}
	if len(ahead) == 0 && refusal != nil {
		return true, refusal
	}
	if len(ahead) == 0 {
		return true, withExit(exitOffRoster, fmt.Errorf(
			"no host takes a seat started with no host, since every placement weight is 0. Name one: %s@host", role))
	}
	here := false
	if at := slices.IndexFunc(ahead, func(s hostSlot) bool { return s.host == "" }); at >= 0 {
		ahead, here = ahead[:at], true
	}
	if len(ahead) == 0 {
		return false, nil
	}
	go d.sendFirst(c, message, sender, ahead, here)
	return true, nil
}

// sendFirst tries each host ranked ahead of this one, then this one. Only a refusal
// moves on, so a launch that merely went unanswered is never repeated elsewhere.
func (d *daemon) sendFirst(c *conn, message frame, sender *ptySession, ahead []hostSlot, here bool) {
	defer d.guard("placed send")
	failed := []error{}
	for _, slot := range ahead {
		link := d.mesh.link(slot.host)
		if link == nil {
			continue
		}
		refused, err := d.relaySend(c, message, sender, message.Target, link)
		if err == nil {
			return
		}
		failed = append(failed, err)
		if !refused {
			here = false
			break
		}
	}
	err := errors.Join(failed...)
	if here {
		if err = d.sendLocal(c, message, sender); err == nil {
			return
		}
	}
	if err == nil {
		err = withExit(exitOffRoster, fmt.Errorf("no linked host could be reached to open %s", message.Target))
	}
	_ = c.write(frame{Type: "error", ID: message.ID, Error: err.Error(), Code: exitCodeFor(err)})
}
