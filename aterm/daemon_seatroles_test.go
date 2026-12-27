package main

import (
	"os"
	"strings"
	"testing"
)

// COI-4764: a host with a role list starts seats of those roles only.

func TestARoleOffTheHostListStartsNoSeat(t *testing.T) {
	testDaemonWith(t, daemonOptions{SeatRoles: []string{"eng-platform"}})
	tc := dialTest(t)
	spawn := func(role string) (frame, error) {
		return tc.c.request(frame{
			Type: "spawn", Session: role + "-one", Role: role, Identity: role, Seat: "claude",
			Argv: []string{"/bin/sh", "-c", "sleep 30"}, Env: os.Environ(), Cwd: "/", Rows: 24, Cols: 80,
		})
	}
	if _, err := spawn("eng-platform"); err != nil {
		t.Fatalf("a listed role was refused: %v", err)
	}
	reply, err := spawn("eng-frontend")
	if err == nil || reply.Code != exitOffRoster || !strings.Contains(err.Error(), "runs seats of eng-platform only") {
		t.Fatalf("an unlisted role: code %d, err %v", reply.Code, err)
	}
	if reply, err := tc.c.request(frame{Type: "launch", Role: "eng-frontend", Seat: "claude"}); err == nil || reply.Code != exitOffRoster {
		t.Fatalf("a launch of an unlisted role was not refused: code %d, err %v", reply.Code, err)
	}
	if err := seatRoomOnDaemon("eng-frontend"); err == nil || exitCodeFor(err) != exitOffRoster {
		t.Fatalf("the launcher's check: %v", err)
	}
	if err := seatRoomOnDaemon("eng-platform"); err != nil {
		t.Fatalf("the launcher refused a listed role: %v", err)
	}
	if _, err := tc.c.request(frame{Type: "spawn", Kind: kindTerminal, Cwd: "/", Rows: 24, Cols: 80}); err != nil {
		t.Fatalf("the role list reached a plain terminal: %v", err)
	}
}

func TestParseSeatRolesRefusesAMisspelledEntry(t *testing.T) {
	roles, err := parseSeatRoles([]string{" eng-platform ", "", "eng-frontend"})
	if err != nil || strings.Join(roles, ",") != "eng-platform,eng-frontend" {
		t.Fatalf("roles = %v, %v", roles, err)
	}
	if _, err := parseSeatRoles([]string{"eng platform"}); err == nil {
		t.Fatal("an entry that is no role slug was accepted")
	}
}
