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

// quietStep is where a seat's silence starts to show on a client: it reads "working,
// quiet" past it. Crossing it either way changes a view's key (COI-4030 asked).
const quietStep = 30

// deltaTick is how often a delta subscriber is checked for a seat crossing quietStep,
// which no event marks.
const deltaTick = 5 * time.Second

// deltaKey is a view as a change: whether the seat has been quiet past quietStep, but not
// the clock or each byte a busy seat prints. A delta still carries their current values.
func deltaKey(view sessionView) string {
	quiet := view.QuietSeconds >= quietStep
	view.QuietSeconds, view.StateSeconds, view.QuietSince = 0, nil, nil
	raw, _ := json.Marshal(struct {
		View  sessionView `json:"view"`
		Quiet bool        `json:"quiet"`
	}{view, quiet})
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

// pushDeltas offers each delta subscriber what changed, and a full-roster client nothing,
// so the tick that catches quietStep crossings never resends a whole roster.
func (d *daemon) pushDeltas() {
	d.mu.Lock()
	any := false
	for _, cl := range d.subscribers {
		any = any || cl.rosterSent != nil
	}
	d.mu.Unlock()
	if !any {
		return
	}
	d.pushMu.Lock()
	defer d.pushMu.Unlock()
	views, terminals, dead := d.views(), d.terminalViews(), d.deadList()
	d.fanout(func(cl *client) frame {
		if cl.rosterSent == nil {
			return frame{}
		}
		return cl.sessionsFrameFor(views, terminals, dead)
	})
}

// watchDeltas runs pushDeltas every deltaTick until done closes.
func (d *daemon) watchDeltas(done <-chan struct{}) {
	defer d.guard("delta watcher")
	ticker := time.NewTicker(deltaTick)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			d.pushDeltas()
		}
	}
}

// pingFeature answers ping with pong, so a client's liveness probe costs no roster.
const pingFeature = "ping"
