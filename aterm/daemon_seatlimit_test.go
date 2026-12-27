package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// COI-4110: a seat limit refuses a seat at the limit, and never ends one to make room.

func spawnSeat(t *testing.T, tc *testClient, name, script string) (frame, error) {
	t.Helper()
	return tc.c.request(frame{
		Type: "spawn", Session: name, Role: "eng-platform", Identity: name, Seat: "claude",
		Argv: []string{"/bin/sh", "-c", script}, Env: os.Environ(), Cwd: "/", Rows: 24, Cols: 80,
	})
}

func TestASeatPastTheLimitRefusesAndAPlainTerminalDoesNotCount(t *testing.T) {
	testDaemonWith(t, daemonOptions{SeatLimit: 2})
	tc := dialTest(t)
	if _, err := spawnSeat(t, tc, "seat-short", "sleep 2"); err != nil {
		t.Fatal(err)
	}
	if _, err := spawnSeat(t, tc, "seat-long", "sleep 30"); err != nil {
		t.Fatal(err)
	}
	reply, err := spawnSeat(t, tc, "seat-third", "sleep 30")
	if err == nil || reply.Code != exitSeatLimit {
		t.Fatalf("a third seat at a limit of 2: code %d, err %v", reply.Code, err)
	}
	if !strings.Contains(err.Error(), "seat limit is 2 and 2 seats are live") {
		t.Fatalf("the refusal names neither the limit nor the live count: %v", err)
	}
	if _, err := tc.c.request(frame{Type: "spawn", Kind: kindTerminal, Cwd: "/", Rows: 24, Cols: 80}); err != nil {
		t.Fatalf("a plain terminal counted against the seat limit: %v", err)
	}
	if reply, err := tc.c.request(frame{Type: "launch", Role: "eng-platform", Seat: "claude"}); err == nil || reply.Code != exitSeatLimit {
		t.Fatalf("a launch at the limit was not refused before it started: code %d, err %v", reply.Code, err)
	}
	list, err := tc.c.request(frame{Type: "list"})
	if err != nil || list.SeatLimit != 2 || len(list.Sessions) != 2 {
		t.Fatalf("the list reply carries the limit and the two live seats: limit %d, %d seats, %v", list.SeatLimit, len(list.Sessions), err)
	}
	waitFor(t, "the short seat to end", 10*time.Second, func() bool {
		list, err := tc.c.request(frame{Type: "list"})
		return err == nil && len(list.Sessions) == 1
	})
	if _, err := spawnSeat(t, tc, "seat-third", "sleep 30"); err != nil {
		t.Fatalf("a seat ending did not make room: %v", err)
	}
}

func TestTheLauncherRefusesBeforeAWindowAtTheLimit(t *testing.T) {
	testDaemonWith(t, daemonOptions{SeatLimit: 1})
	if err := seatRoomOnDaemon("eng-platform"); err != nil {
		t.Fatalf("an empty host refused: %v", err)
	}
	tc := dialTest(t)
	if _, err := spawnSeat(t, tc, "seat-only", "sleep 30"); err != nil {
		t.Fatal(err)
	}
	err := seatRoomOnDaemon("eng-platform")
	if err == nil || exitCodeFor(err) != exitSeatLimit {
		t.Fatalf("the launcher's check at the limit: %v", err)
	}
}

func TestNoLimitIsTheDefaultAndRidesNoFrame(t *testing.T) {
	testDaemon(t)
	tc := dialTest(t)
	list, err := tc.c.request(frame{Type: "list"})
	if err != nil || list.SeatLimit != 0 {
		t.Fatalf("an unset limit: %d, %v", list.SeatLimit, err)
	}
	if err := seatRoomOnDaemon("eng-platform"); err != nil {
		t.Fatalf("no limit refused a launch: %v", err)
	}
}

func TestDoctorReadsSeatsAgainstTheLimit(t *testing.T) {
	for _, c := range []struct {
		live, limit  int
		status, text string
	}{
		{3, 0, doctorOK, "3 live, no limit set"},
		{1, 2, doctorOK, "1 of 2"},
		{2, 2, doctorWarn, "2 of 2, at the limit"},
	} {
		status, detail := seatsLine(c.live, c.limit)
		if status != c.status || !strings.HasPrefix(detail, c.text) {
			t.Errorf("%d live, limit %d: %s %q", c.live, c.limit, status, detail)
		}
	}
}
