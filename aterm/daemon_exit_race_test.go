package main

import (
	"os"
	"testing"
	"time"
)

func endedSeat(script string) frame {
	return frame{
		Session: "scientist-evie", Role: "scientist", Identity: "Evie", Seat: "codex",
		Argv: []string{"/bin/sh", "-c", script}, Env: os.Environ(), Cwd: "/",
	}
}

func waitingSend(d *daemon) *pendingSend {
	return &pendingSend{
		msg:    peerMessage{ID: randomID(6), Target: "scientist"},
		target: "scientist", done: make(chan struct{}), d: d,
	}
}

func wantFailed(t *testing.T, p *pendingSend) {
	t.Helper()
	select {
	case <-p.done:
	case <-time.After(10 * time.Second):
		t.Fatalf("the message was left %q for a seat that ended", p.snapshot().State)
	}
	if state := p.snapshot().State; state != "failed" {
		t.Fatalf("state = %q, want failed", state)
	}
}

// A send resolves its seat and then queues, and the seat can end in between (COI-4771).
func TestAMessageQueuedOnAnEndedSeatFails(t *testing.T) {
	d, _ := wsDaemon(t)
	s, err := startPTYSession(d, "scientist-evie", endedSeat("exit 1"))
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	s.watch()
	receive(t, s.done, "session end")
	p := waitingSend(d)
	s.enqueue(p)
	wantFailed(t, p)
}

// A launcher that refuses can exit before spawn has named its seat (COI-4771). The
// window is small, so this walks into it many times.
func TestASeatThatExitsAsItSpawnsFailsItsMessageAndFreesItsName(t *testing.T) {
	d, _ := wsDaemon(t)
	for round := range 200 {
		p := waitingSend(d)
		d.mu.Lock()
		d.orphans = append(d.orphans, p)
		d.mu.Unlock()
		s, err := d.spawn(endedSeat("exit 1"))
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		wantFailed(t, p)
		receive(t, s.forgotten, "forgotten session")
		if d.session(s.name) != nil {
			t.Fatalf("round %d: the daemon still holds the name of an ended seat", round)
		}
	}
}
