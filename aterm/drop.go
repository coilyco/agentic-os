package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"
)

// dropFeature is how a client knows the daemon answers a drop frame.
const dropFeature = "drop"

func newDropCommand() *cli.Command {
	return &cli.Command{
		Name:          "drop",
		ShellComplete: completeSessionName,
		Usage:         "discard a session's undelivered messages, for the operator and the director",
		ArgsUsage:     "<role|identity|seat|session>",
		Description: "Targets resolve as `treehouse close`'s do. Every message not yet being typed fails,\n" +
			"and its sender is told who dropped it. It stays in the target's inbox. `treehouse close`\n" +
			"refuses a session holding one, so this is the way out of a hold that will not clear.\n" +
			"Only the director role or the operator's client may ask, and only the operator's\n" +
			"client drops what the operator composed. `name@host` reaches a linked host.",
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 1 {
				return withExit(exitUsage, fmt.Errorf("treehouse drop needs one target. `treehouse agents` lists them"))
			}
			name, dropped, err := dropTarget(cmd.Args().First())
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.Root().Writer, "%s: %s\n", name, dropped)
			return err
		},
	}
}

// dropTarget sends the drop. The token, when the caller runs in a session, is how
// the daemon learns whether its role may.
func dropTarget(target string) (string, string, error) {
	c, err := dialDaemon(false)
	if err != nil {
		return "", "", withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, dropFeature) {
		return "", "", fmt.Errorf("the running treehouse daemon predates drop. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	if _, host := splitHost(target); host != "" && !slices.Contains(c.features, remoteEndFeature) {
		return "", "", errNoRemoteEnd
	}
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	reply, err := c.request(frame{Type: "drop", Token: token, Target: target})
	if err != nil {
		if reply.Code != 0 {
			return "", "", withExit(reply.Code, err)
		}
		return "", "", err
	}
	return reply.Session, reply.Text, nil
}

// dropSession fails a session's undelivered messages, for the callers who may
// clear it (COI-4426).
func (d *daemon) dropSession(cl *client, message frame) error {
	if relayed, err := d.relayEnd(cl, &message, meshDrop); relayed || err != nil {
		return err
	}
	target, ref := splitRef(message.Target)
	s, err := d.oneTarget(target)
	if err != nil {
		return err
	}
	caller := d.byToken(message.Token)
	switch {
	case caller != nil && !clearRoles[caller.role]:
		return withExit(exitUsage, fmt.Errorf("the %s role may not drop messages, only the operator and the director do", caller.role))
	case caller == nil && d.clientDescendsFrom(cl, d.sessionRoots()):
		return withExit(exitUsage, errors.New("a process inside a session must present its session token to drop messages"))
	}
	if err := d.staleTarget(caller, ref, s); err != nil {
		return err
	}
	by := "the operator's client"
	if caller != nil {
		by = caller.name
	}
	return cl.c.write(frame{Type: "dropped", ID: message.ID, Session: s.name, Text: d.dropPending(s, by, caller == nil)})
}

// dropPending fails s's queued messages for by and says which. Only the operator drops
// what the operator composed.
func (d *daemon) dropPending(s *ptySession, by string, operator bool) string {
	dropped := s.takePending(operator)
	from := make([]string, 0, len(dropped))
	for _, p := range dropped {
		p.setState("failed", by+" dropped it before it was typed")
		// A dropped timer is cancelled, or it would only be sent again.
		d.timerDone(p.snapshot().ID)
		sent := p.snapshot()
		from = append(from, fmt.Sprintf("%s from %s", sent.ID, sent.From))
	}
	text := "no undelivered messages to drop"
	if len(dropped) > 0 {
		text = fmt.Sprintf("dropped %d undelivered message(s): %s", len(dropped), strings.Join(from, ", "))
		s.saveMail()
		s.nudge()
		d.pushSessions()
	}
	d.logf("drop on session %s for %s: %s", s.name, by, text)
	return text
}

// takePending removes the queued messages no write has started on. Without
// operator, what the operator composed stays.
func (s *ptySession) takePending(operator bool) []*pendingSend {
	s.mu.Lock()
	defer s.mu.Unlock()
	var taken, kept []*pendingSend
	for _, p := range s.pending {
		if p == s.sending || (p.human && !operator) {
			kept = append(kept, p)
		} else {
			taken = append(taken, p)
		}
	}
	s.pending = kept
	return taken
}
