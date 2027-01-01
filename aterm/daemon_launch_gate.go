package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

// The cross-role launch gate (COI-1123, COI-6487), which names who steered the turn.
// See .agents/skills/tooling-aterm-client/references/cross-role-launch.md

// noteInput records who the latest input to the seat came from.
func (s *ptySession) noteInput(direct bool) {
	s.mu.Lock()
	s.turnDirect = direct
	s.mu.Unlock()
}

// directTurn is whether the seat's latest input was Kai's own.
func (s *ptySession) directTurn() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.turnDirect
}

// crossRoleRefusal is nil when sender may open a seat of role, else the refusal worded as
// `aos _launch-agent` words it.
func crossRoleRefusal(sender *ptySession, role string) error {
	switch {
	case sender == nil, sender.role == role, sender.origin != originHeadless, sender.role == directorRole:
		return nil
	case sender.directTurn():
		return nil
	}
	return withExit(exitCrossRole, fmt.Errorf(
		"a %s seat running a turn a peer message started cannot launch a %s seat. "+
			"Message a live %s seat, or ask Kai to request the launch directly",
		sender.role, role, role))
}

// launchCheck answers a seat that is about to open a seat of another role itself.
func (d *daemon) launchCheck(c *conn, message frame) error {
	sender := d.byToken(message.Token)
	if sender == nil {
		return withExit(exitUsage, fmt.Errorf("launch_check speaks for a session treehouse launched, and this token names no live one"))
	}
	if !safeRoleSlug(message.Role) {
		return withExit(exitUsage, fmt.Errorf("launch_check needs a role slug"))
	}
	if err := crossRoleRefusal(sender, message.Role); err != nil {
		return err
	}
	return c.write(frame{Type: "launch_ok", ID: message.ID, Role: message.Role})
}

// launchAuthorizedEnv tells `aos _launch-agent` the daemon allowed this role, so its own
// environment check stands down.
const launchAuthorizedEnv = "AOS_LAUNCH_AUTHORIZED"

// authorizeLaunch asks the daemon, as this seat, whether it may open role. Outside a seat
// or with a gateless daemon it asks nothing, and aos keeps its own check.
func authorizeLaunch(role string) error {
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if token == "" || os.Getenv(sessionOriginEnv) != originHeadless {
		return nil
	}
	c, err := dialDaemon(false)
	if err != nil {
		return nil
	}
	defer c.Close()
	if !slices.Contains(c.features, launchGateFeature) {
		return nil
	}
	reply, err := c.request(frame{Type: "launch_check", Token: token, Role: role})
	if err != nil {
		if reply.Code != 0 {
			return withExit(reply.Code, err)
		}
		return err
	}
	return os.Setenv(launchAuthorizedEnv, role)
}
