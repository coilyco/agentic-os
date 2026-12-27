package main

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// ackFeature is how a client knows the daemon reads a send's `ack` seconds (COI-5985).
const ackFeature = "ack"

const (
	// defaultAckWithin is how long a dispatch waits for its target to answer.
	defaultAckWithin = 5 * time.Minute
	maxAckWithin     = 24 * time.Hour
)

// ackEntry is one dispatch waiting on its target. Any later message from that seat to
// the sender is the answer. Memory only, so a daemon restart forgets the open ones.
type ackEntry struct {
	id       string
	sender   *ptySession
	host     string
	typed    string
	role     string
	identity string
	within   time.Duration
	state    func() string
	timer    *time.Timer
}

// ackTable holds the dispatches whose target has not answered yet.
type ackTable struct {
	mu      sync.Mutex
	entries map[string]*ackEntry
}

// trackAck starts a dispatch's clock. host is empty for a seat on this host, and role and
// identity are known only then, so a remote target is matched by the name it was sent to.
func (d *daemon) trackAck(sender *ptySession, id, typed, host, role, identity string, within time.Duration, state func() string) {
	if within <= 0 {
		return
	}
	entry := &ackEntry{id: id, sender: sender, host: host, typed: typed, role: role, identity: identity, within: within, state: state}
	d.acks.mu.Lock()
	if d.acks.entries == nil {
		d.acks.entries = map[string]*ackEntry{}
	}
	d.acks.entries[id] = entry
	entry.timer = time.AfterFunc(within, func() { d.ackMissed(entry) })
	d.acks.mu.Unlock()
}

// clearAcks ends the clocks of dispatches that `to` sent to the seat now writing back.
func (d *daemon) clearAcks(to *ptySession, host, role, identity string) {
	d.acks.mu.Lock()
	defer d.acks.mu.Unlock()
	for id, entry := range d.acks.entries {
		if entry.sender == to && entry.answeredBy(host, role, identity) {
			entry.timer.Stop()
			delete(d.acks.entries, id)
		}
	}
}

func (e *ackEntry) answeredBy(host, role, identity string) bool {
	if e.host != host {
		return false
	}
	if e.identity != "" {
		return e.role == role && e.identity == identity
	}
	return e.typed == role || e.typed == sessionName(identity, role, "") || slugify(e.typed) == slugify(identity)
}

// ackMissed tells the sender its dispatch went unanswered, or a live prod-director when
// the sender has ended.
func (d *daemon) ackMissed(entry *ackEntry) {
	defer d.guard("ack deadline")
	d.acks.mu.Lock()
	if d.acks.entries[entry.id] != entry {
		d.acks.mu.Unlock()
		return
	}
	delete(d.acks.entries, entry.id)
	d.acks.mu.Unlock()
	target := entry.typed
	if entry.host != "" {
		target += "@" + entry.host
	}
	line := fmt.Sprintf("message %s to %s was not acknowledged within %s (%s)", entry.id, target, entry.within, entry.state())
	select {
	case <-entry.sender.done:
		if director := d.liveDirector(); director != nil {
			tellSender(director, fmt.Sprintf("%s, and its sender %s has ended", line, entry.sender.name))
		}
	default:
		tellSender(entry.sender, line)
	}
}

// liveDirector is the first prod-director seat by name, so one seat is alerted.
func (d *daemon) liveDirector() *ptySession {
	d.mu.Lock()
	defer d.mu.Unlock()
	var found []*ptySession
	for _, s := range d.sessions {
		select {
		case <-s.done:
		default:
			if s.role == "prod-director" {
				found = append(found, s)
			}
		}
	}
	if len(found) == 0 {
		return nil
	}
	sort.Slice(found, func(i, j int) bool { return found[i].name < found[j].name })
	return found[0]
}

// ackWithin is a send's ack deadline, zero for none, cut to maxAckWithin.
func ackWithin(seconds int) time.Duration {
	return min(time.Duration(seconds)*time.Second, maxAckWithin)
}

// stateLine is where a message stands, for a notice about it.
func (p *pendingSend) stateLine() string {
	snapshot := p.snapshot()
	if snapshot.Reason != "" {
		return snapshot.State + ": " + snapshot.Reason
	}
	return snapshot.State
}
