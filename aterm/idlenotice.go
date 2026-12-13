package main

import (
	"fmt"
	"time"
)

const (
	// idleWatchMax bounds how long a delivered message's sender is kept waiting.
	idleWatchMax = 30 * time.Minute
	// idleGrace is how long a target that never showed work may sit idle before the
	// sender is told, so a message it ignored does not leave the sender waiting.
	idleGrace = 15 * time.Second
	idlePoll  = 500 * time.Millisecond
)

// idleDue is whether a watched target has gone idle after the message. It must
// have shown work or a prompt since delivery, unless idleGrace has passed.
func idleDue(state string, sawWork bool, since time.Duration) bool {
	return state == stateIdle && (sawWork || since > idleGrace)
}

// promptDue is whether to tell the sender its target is held at a card, once.
func promptDue(state string, told bool) bool { return state == statePrompt && !told }

// idleText is the line a watched target's event reads as, at whichever end tells it.
func idleText(kind, where string) string {
	switch kind {
	case eventEnded:
		return where + " ended"
	case eventExpired:
		return fmt.Sprintf("idle watch on %s expired after %s", where, idleWatchMax)
	case eventPrompt:
		return where + " is held at a prompt"
	}
	return where + " is idle"
}

// watchIdle types a daemon-stamped line into the sender when its target next goes idle,
// ends, or the watch runs out, and once if it stops at a card. See docs/aterm-daemon.md.
func (p *pendingSend) watchIdle() {
	snapshot, sender, remote, d := p.snapshot(), p.sender, p.remote, p.d
	if (sender == nil && remote == nil) || d == nil || snapshot.Session == "" {
		return
	}
	var gone <-chan struct{}
	tell := func(kind string) {
		if remote != nil {
			d.tellRemote(remote, kind, snapshot)
			return
		}
		tellSender(sender, idleText(kind, snapshot.Session))
	}
	if sender != nil {
		gone = sender.done
	}
	go func() {
		start := time.Now()
		sawWork, toldPrompt := false, false
		ticker := time.NewTicker(idlePoll)
		defer ticker.Stop()
		for range ticker.C {
			select {
			case <-gone:
				return
			default:
			}
			target := d.session(snapshot.Session)
			since := time.Since(start)
			switch {
			case target == nil:
				tell(eventEnded)
				return
			case since > idleWatchMax:
				tell(eventExpired)
				return
			}
			state := target.view().State
			sawWork = sawWork || state == stateBusy || state == statePrompt
			if promptDue(state, toldPrompt) {
				toldPrompt = true
				tell(eventPrompt)
			}
			if idleDue(state, sawWork, since) {
				tell(eventIdle)
				return
			}
		}
	}()
}
