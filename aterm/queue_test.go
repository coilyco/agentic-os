package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// COI-5354: four seats sat at claude's usage-limit menu for days, each holding messages
// that kept `treehouse close` from ending it, and nothing could read or move them.
func TestADirectorReadsAndRedirectsAStuckSeatsQueueThenClosesIt(t *testing.T) {
	rig := newClearRig(t)
	menu, err := filepath.Abs(filepath.Join(claudeScreens, "usage-limit.txt"))
	if err != nil {
		t.Fatal(err)
	}
	rig.target("stuck-seat", "claude", `printf 'READY\033[?2004h\n'; cat `+menu+`; exec cat`).until("Switch to usage credits")
	mate := rig.target("mate-seat", "claude", rawEcho)
	rig.settle("mate-seat")
	for _, body := range []string{"first ask", "second ask"} {
		if state := sendAs(t, rig.peer, "stuck-seat", body); state.State != "held" {
			t.Fatalf("%q was %s %q, want held behind the menu", body, state.State, state.Reason)
		}
	}

	roster, err := rig.tc.c.request(frame{Type: "list", Token: rig.director})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, view := range roster.Sessions {
		if view.Name == "stuck-seat" && (view.Limit == nil || !view.Limit.Card || view.Limit.Until == nil) {
			t.Fatalf("the stuck seat's limit = %+v, want the menu with its reset time", view.Limit)
		}
	}

	if _, err := rig.tc.c.request(frame{Type: "queue", Token: rig.peer, Target: "stuck-seat"}); err == nil || !strings.Contains(err.Error(), "may not read") {
		t.Fatalf("a peer's read = %v, want refused", err)
	}
	read, err := rig.tc.c.request(frame{Type: "queue", Token: rig.director, Target: "stuck-seat"})
	if err != nil || len(read.Queued) != 2 || !strings.Contains(read.Queued[0].Text, "first ask") || !strings.HasPrefix(read.Queued[0].From, "eng-platform") {
		t.Fatalf("the director's read = %+v %v, want both messages with their senders", read.Queued, err)
	}

	if _, err := rig.tc.c.request(frame{Type: "redirect", Token: rig.director, Target: "stuck-seat", To: "clear-peer"}); err == nil || !strings.Contains(err.Error(), "same role") {
		t.Fatalf("a redirect across roles = %v, want refused", err)
	}
	if _, err := rig.tc.c.request(frame{Type: "redirect", Token: rig.peer, Target: "stuck-seat", To: "mate-seat"}); err == nil || !strings.Contains(err.Error(), "may not redirect") {
		t.Fatalf("a peer's redirect = %v, want refused", err)
	}
	moved, err := rig.tc.c.request(frame{Type: "redirect", Token: rig.director, Target: "stuck-seat", To: "mate-seat"})
	if err != nil || moved.Type != "redirected" || !strings.HasPrefix(moved.Text, "moved 2 message(s) to mate-seat") {
		t.Fatalf("the director's redirect = %+v %v", moved, err)
	}
	mate.until("second ask")
	if out := mate.output.String(); !strings.Contains(out, "moved to you by clear-director") || !strings.Contains(out, "first ask") {
		t.Fatalf("the mate was typed:\n%q\nwant both asks under the daemon's line", out)
	}

	if after, err := rig.tc.c.request(frame{Type: "queue", Token: rig.director, Target: "stuck-seat"}); err != nil || len(after.Queued) != 0 {
		t.Fatalf("the stuck seat still holds %+v %v", after.Queued, err)
	}
	if _, err := rig.tc.c.request(frame{Type: "close", Target: "stuck-seat"}); err != nil {
		t.Fatalf("close after the redirect: %v", err)
	}
}

func TestARedirectLeavesTheSeatsOwnTimersAndTheOperatorsWords(t *testing.T) {
	timer := &pendingSend{msg: peerMessage{ID: timerIDPrefix + "ab12"}}
	composed := &pendingSend{msg: peerMessage{ID: "composed"}, human: true}
	peer := &pendingSend{msg: peerMessage{ID: "peer"}}
	s := &ptySession{pending: []*pendingSend{timer, composed, peer}}
	got := s.takeUnless(func(p *pendingSend) bool { return p.human || ownMessage(p) })
	if !slices.Equal(got, []*pendingSend{peer}) || !slices.Equal(s.pending, []*pendingSend{timer, composed}) {
		t.Fatalf("took %d and left %d, want the peer's message alone to move", len(got), len(s.pending))
	}
	held := s.queuedMessages(false)
	if !held[0].Own || held[1].Text != "" || !held[1].Operator {
		t.Fatalf("the queue read %+v, want the timer marked own and Kai's words withheld", held)
	}
}

func TestAQueueReadsOutWhoSentEachMessageAndHowLongAgo(t *testing.T) {
	now := time.Date(2026, 12, 19, 19, 0, 0, 0, time.UTC)
	text := queueText("stuck-seat", []heldMessage{{
		ID: "a1", From: "prod-director Someone", SentAt: now.Add(-92 * time.Hour), State: "held", Text: "line one\nline two",
	}, {ID: timerIDPrefix + "x", From: "treehouse timer", SentAt: now, State: "queued", Own: true, Text: "poll"}}, now)
	for _, want := range []string{"2 undelivered", "a1 from prod-director Someone", "(92h0m0s ago), held", "   line two", ", own"} {
		if !strings.Contains(text, want) {
			t.Errorf("queue text lacks %q:\n%s", want, text)
		}
	}
}

func TestClaudesUsageLimitMenuIsReadOffTheScreen(t *testing.T) {
	screen := []string{
		"  ⎿  You've hit your weekly limit · resets Dec 18, 10pm (UTC)",
		"  ❯ 1. Stop and wait for limit to reset",
		"    2. Wait here, then continue automatically shortly",
	}
	since := time.Date(2026, 12, 18, 21, 0, 0, 0, time.UTC)
	reading := claudeLimitCard(screen, since)
	want := time.Date(2026, 12, 18, 22, 0, 0, 0, time.UTC)
	if reading == nil || !reading.card || !reading.until.Equal(want) {
		t.Fatalf("reading = %+v, want the menu resetting at %s", reading, want)
	}
	view := reading.view(want.Add(time.Hour))
	if !view.Over || limitWords(view, time.UTC) != "at the usage-limit menu, limit over at 10:00PM" {
		t.Fatalf("view = %+v, words %q", view, limitWords(view, time.UTC))
	}
	if claudeLimitCard([]string{"❯ 1. Yes", "  2. No"}, since) != nil {
		t.Fatal("an ordinary menu read as the usage-limit menu")
	}
}

func TestAResetWithNoDateCountsForwardFromWhenTheSeatReachedTheMenu(t *testing.T) {
	since := time.Date(2026, 12, 18, 16, 30, 0, 0, time.UTC)
	for line, want := range map[string]time.Time{
		"resets 3pm (UTC)":       time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC),
		"resets 6:45pm (UTC)":    time.Date(2026, 12, 18, 18, 45, 0, 0, time.UTC),
		"resets 12am (UTC)":      time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC),
		"resets 5pm (Nowhere/X)": {},
	} {
		got := claudeLimitCard([]string{line, claudeLimitMenu}, since)
		if got == nil || !got.until.Equal(want) {
			t.Errorf("%q read as %+v, want %s", line, got, want)
		}
	}
}

// Seen live on a seat at 136 columns: the harness wrapped the reset line after "Dec".
func TestAResetLineTheScreenWrappedIsStillRead(t *testing.T) {
	screen := []string{"  \u23bf  You've hit your weekly limit \u00b7 resets Dec", "     18, 10pm (UTC)", "", "  \u276f 1. Stop and wait for limit to reset"}
	got := claudeLimitCard(screen, time.Date(2026, 12, 18, 21, 0, 0, 0, time.UTC))
	if want := time.Date(2026, 12, 18, 22, 0, 0, 0, time.UTC); got == nil || !got.until.Equal(want) {
		t.Fatalf("reading = %+v, want the reset at %s", got, want)
	}
}
