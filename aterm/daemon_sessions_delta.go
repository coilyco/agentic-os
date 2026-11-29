package main

import (
	"encoding/json"
	"time"
)

// sessionsDeltaFeature sends a subscriber that asks with delta only what changed, and
// one that does not the whole roster. COI-3992, references/seat-state.md
const sessionsDeltaFeature = "sessions-delta"

// rosterSent is what one delta subscriber last received: each seat's change key, and
// the terminals and dead lists as sent.
type rosterSent struct {
	seats     map[string]string
	terminals string
	dead      string
}

// deltaKey is a view as a change, leaving out what moves with the clock or with every
// byte a busy seat prints. A delta still carries their current values.
func deltaKey(view sessionView) string {
	view.QuietSeconds, view.StateSeconds, view.QuietSince = 0, nil, nil
	raw, _ := json.Marshal(view)
	return string(raw)
}

func marshaled(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

// remember records a full roster as sent to cl, so the next delta starts from it.
func (cl *client) remember(views []sessionView, terminals []terminalView, dead []deadSeat) {
	sent := &rosterSent{seats: make(map[string]string, len(views)), terminals: marshaled(terminals), dead: marshaled(dead)}
	for _, view := range views {
		sent.seats[view.Name] = deltaKey(view)
	}
	cl.rosterSent = sent
}

// sessionsFrameFor is cl's next roster frame: whole for a full-roster client or a changed
// terminal or dead list, else the changed and removed seats, else nothing.
func (cl *client) sessionsFrameFor(views []sessionView, terminals []terminalView, dead []deadSeat) frame {
	full := frame{Type: "sessions", Channel: "sessions", Sessions: views, Terminals: terminals, Dead: dead}
	if cl.rosterSent == nil {
		return full
	}
	if marshaled(terminals) != cl.rosterSent.terminals || marshaled(dead) != cl.rosterSent.dead {
		cl.remember(views, terminals, dead)
		return full
	}
	now := time.Now().UTC()
	delta := frame{Type: "sessions_delta", Channel: "sessions", Now: &now}
	live := make(map[string]bool, len(views))
	for _, view := range views {
		live[view.Name] = true
		if key := deltaKey(view); cl.rosterSent.seats[view.Name] != key {
			cl.rosterSent.seats[view.Name] = key
			delta.Sessions = append(delta.Sessions, view)
		}
	}
	for name := range cl.rosterSent.seats {
		if !live[name] {
			delete(cl.rosterSent.seats, name)
			delta.Removed = append(delta.Removed, name)
		}
	}
	if len(delta.Sessions) == 0 && len(delta.Removed) == 0 {
		return frame{}
	}
	return delta
}
