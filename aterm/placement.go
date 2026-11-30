package main

import (
	"fmt"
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
