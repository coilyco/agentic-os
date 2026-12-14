package main

import "fmt"

// seatLimitEnv sets the most live seats a host runs. It is operator-local, from the
// environment or daemon.env, and unset means no limit (COI-4110, docs/aterm-daemon.md).
const seatLimitEnv = "ATERM_SEAT_LIMIT"

// seatLimitError says why no seat starts: the limit and the live count. It never names a
// seat to end, since the daemon makes no room by closing one.
func seatLimitError(limit, live int) error {
	return withExit(exitSeatLimit, fmt.Errorf(
		"this host's seat limit is %d and %d seats are live, so no seat starts here. Close a seat to start another",
		limit, live))
}

// seatRoom refuses a role this host does not run, and a start at the limit. Terminals
// never count, as they live in d.terminals. A caller that starts holds d.seatMu for both.
func (d *daemon) seatRoom(role string) error {
	if err := seatRoleError(role, d.seatRoles); err != nil {
		return err
	}
	if d.seatLimit <= 0 {
		return nil
	}
	d.mu.Lock()
	live := len(d.sessions)
	d.mu.Unlock()
	if live < d.seatLimit {
		return nil
	}
	return seatLimitError(d.seatLimit, live)
}

// seatRoomOnDaemon is the launcher's check, so `treehouse <role>` exits non-zero before
// a window opens. No daemon answering means no limit to hold. The daemon checks again.
var seatRoomOnDaemon = func(role string) error {
	c, err := dialDaemon(false)
	if err != nil {
		return nil
	}
	defer c.Close()
	reply, err := c.request(frame{Type: "list"})
	if err != nil {
		return nil
	}
	if err := seatRoleError(role, reply.SeatRoles); err != nil {
		return err
	}
	if reply.SeatLimit <= 0 || len(reply.Sessions) < reply.SeatLimit {
		return nil
	}
	return seatLimitError(reply.SeatLimit, len(reply.Sessions))
}
