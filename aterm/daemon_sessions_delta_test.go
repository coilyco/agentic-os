package main

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// rosterOf is n seats shaped like live ones, with the fields a client reads filled.
func rosterOf(n int) []sessionView {
	views := make([]sessionView, n)
	start := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	for i := range views {
		since, quiet := start, start.Add(time.Duration(i)*time.Second)
		inState := 30
		views[i] = sessionView{
			Name: fmt.Sprintf("eng-platform-seat-%03d", i), Role: "eng-platform", Identity: fmt.Sprintf("Seat %d", i),
			Seat: "claude", PID: 1000 + i, Started: start, State: "idle", TUI: "idle", Ready: true,
			QuietSeconds: 30, StateSeconds: &inState, StateSince: &since, QuietSince: &quiet,
			LastReply: "Landed the change and pushed the branch, CI is green", Activity: "Working the roster deltas",
		}
	}
	return views
}

func frameBytes(t *testing.T, f frame) int {
	t.Helper()
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	return len(raw)
}

func TestADeltaSubscriberGetsOnlyTheSeatThatChangedAtSixtySeats(t *testing.T) {
	views := rosterOf(60)
	cl := &client{}
	cl.remember(views, nil, nil)
	full := frame{Type: "sessions", Channel: "sessions", Sessions: views}

	next := rosterOf(60)
	next[7].State, next[7].TUI = "busy", "busy"
	delta := cl.sessionsFrameFor(next, nil, nil)
	if delta.Type != "sessions_delta" || len(delta.Sessions) != 1 || delta.Sessions[0].Name != next[7].Name || delta.Now == nil {
		t.Fatalf("one changed seat should travel alone: %+v", delta)
	}
	fullBytes, deltaBytes := frameBytes(t, full), frameBytes(t, delta)
	t.Logf("at 60 seats a full roster push is %d bytes and a one-seat delta %d", fullBytes, deltaBytes)
	if deltaBytes*20 > fullBytes {
		t.Fatalf("a one-seat delta should be a small fraction of the roster: %d vs %d", deltaBytes, fullBytes)
	}
}

func TestOnlyTheClockMovingSendsNothing(t *testing.T) {
	views := rosterOf(60)
	cl := &client{}
	cl.remember(views, nil, nil)
	next := rosterOf(60)
	for i := range next {
		later := 95
		next[i].QuietSeconds, next[i].StateSeconds = 95, &later
		moved := next[i].QuietSince.Add(time.Minute)
		next[i].QuietSince = &moved
	}
	if f := cl.sessionsFrameFor(next, nil, nil); f.Type != "" {
		t.Fatalf("counters and output time alone should push nothing: %s with %d seats", f.Type, len(f.Sessions))
	}
}

func TestAnEndedSeatIsRemovedByNameAndATerminalChangeSendsTheWholeRoster(t *testing.T) {
	views := rosterOf(5)
	cl := &client{}
	cl.remember(views, nil, nil)
	if f := cl.sessionsFrameFor(views[:4], nil, nil); f.Type != "sessions_delta" || len(f.Removed) != 1 || f.Removed[0] != views[4].Name || len(f.Sessions) != 0 {
		t.Fatalf("an ended seat should go by name: %+v", f)
	}
	terminals := []terminalView{{Name: "terminal-ab12"}}
	if f := cl.sessionsFrameFor(views[:4], terminals, nil); f.Type != "sessions" || len(f.Sessions) != 4 || len(f.Terminals) != 1 {
		t.Fatalf("a terminal change should send the whole roster: %+v", f)
	}
	if f := cl.sessionsFrameFor(views[:4], terminals, nil); f.Type != "" {
		t.Fatalf("after the whole roster, nothing changed: %+v", f)
	}
}

func TestAFullRosterClientStillGetsEveryPushWhole(t *testing.T) {
	views := rosterOf(3)
	cl := &client{}
	if f := cl.sessionsFrameFor(views, nil, nil); f.Type != "sessions" || len(f.Sessions) != 3 {
		t.Fatalf("a client that never asked for deltas gets the whole roster: %+v", f)
	}
}

// Over the protocol: a delta subscriber's first frame is the whole roster, and a seat's
// activity change arrives as a delta naming that seat.
func TestTheDaemonSendsADeltaSubscriberOnlyWhatChanged(t *testing.T) {
	d, _ := wsDaemon(t)
	wsSession(t, d, false)
	watcher := pipeClient(t, d, peerStanding{web: true, remote: true})
	if welcome := nextFrame(t, watcher, "welcome"); !containsString(welcome.Features, sessionsDeltaFeature) {
		t.Fatalf("the welcome should offer %s", sessionsDeltaFeature)
	}
	first, err := watcher.request(frame{Type: "subscribe", Channel: "sessions", Delta: true})
	if err != nil || first.Type != "sessions" || len(first.Sessions) != 1 {
		t.Fatalf("a delta subscriber starts from the whole roster: %+v, %v", first, err)
	}
	d.mu.Lock()
	for _, s := range d.sessions {
		s.mu.Lock()
		s.activity, s.activityAt = "measuring roster bytes", time.Now()
		s.mu.Unlock()
	}
	d.mu.Unlock()
	d.pushSessions()
	if delta := nextFrame(t, watcher, "sessions_delta"); len(delta.Sessions) != 1 || delta.Sessions[0].Activity != "measuring roster bytes" {
		t.Fatalf("the changed seat should arrive as a delta: %+v", delta)
	}
}

// A busy seat going quiet past quietStep, or printing again, is a change a client shows.
func TestASeatCrossingTheQuietStepEitherWaySendsADelta(t *testing.T) {
	views := rosterOf(3)
	for i := range views {
		views[i].QuietSeconds = 2
	}
	cl := &client{}
	cl.remember(views, nil, nil)
	quiet := rosterOf(3)
	for i := range quiet {
		quiet[i].QuietSeconds = 2
	}
	quiet[1].QuietSeconds = quietStep + 5
	if f := cl.sessionsFrameFor(quiet, nil, nil); len(f.Sessions) != 1 || f.Sessions[0].Name != quiet[1].Name {
		t.Fatalf("going quiet past the step should send that seat: %+v", f)
	}
	printing := rosterOf(3)
	for i := range printing {
		printing[i].QuietSeconds = 2
	}
	if f := cl.sessionsFrameFor(printing, nil, nil); len(f.Sessions) != 1 || f.Sessions[0].Name != printing[1].Name {
		t.Fatalf("printing again should send that seat with its fresh quiet_since: %+v", f)
	}
	if f := cl.sessionsFrameFor(printing, nil, nil); f.Type != "" {
		t.Fatalf("no crossing, no delta: %+v", f)
	}
}

// A probe costs a pong, not the roster, and lands after the input sent before it.
func TestAPingIsAnsweredWithAPongAndNoRoster(t *testing.T) {
	d, _ := wsDaemon(t)
	wsSession(t, d, false)
	device := pipeClient(t, d, peerStanding{web: true, remote: true})
	if welcome := nextFrame(t, device, "welcome"); !containsString(welcome.Features, pingFeature) {
		t.Fatalf("the welcome should offer %s", pingFeature)
	}
	reply, err := device.request(frame{Type: "ping"})
	if err != nil || reply.Type != "pong" || len(reply.Sessions) != 0 {
		t.Fatalf("ping should answer a bare pong: %+v, %v", reply, err)
	}
	if raw, _ := json.Marshal(reply); len(raw) > 64 {
		t.Fatalf("a pong should be tiny: %s", raw)
	}
}
