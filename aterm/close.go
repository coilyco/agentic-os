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

func newCloseCommand() *cli.Command {
	return &cli.Command{
		Name:          "close",
		ShellComplete: completeSessionName,
		Usage:         "end a live session and drop it, which closing its window does not",
		ArgsUsage:     "<role|identity|seat|session|self> | --self",
		Description: "Targets resolve as `treehouse send`'s do, and one that matches several sessions\n" +
			"refuses. An idle claude gets its own /exit first, then SIGTERM, then SIGKILL after\n" +
			"a grace period. A session holding the operator's unsent draft, their typing in the last 30s, or\n" +
			"undelivered messages stays open, --force or not. --force overrides unpushed work only.\n" +
			"`treehouse queue` reads the messages, `treehouse redirect` moves them, `treehouse drop` discards them.\n" +
			"A seat closes a name only after listing it, since names are reused.\n" +
			"Use `name@ref`, the ref from `treehouse agents`, to name one session exactly.\n" +
			"`self`, or --self with no target, ends the caller's own session, found from its session token and never from a\n" +
			"name, with the same draft and undelivered-message guards. Outside a seat it refuses.\n" +
			"`self` is reserved, so `self@ref` is how a session actually named self is closed.\n" +
			"`name@host` closes a seat on a linked host, for the operator and the director only.",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "force", Usage: "close even a seat holding unpushed work, never one holding the operator's draft"},
			&cli.BoolFlag{Name: "self", Usage: "end the caller's own session, the same as the `self` target"},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			self := cmd.Bool("self")
			if self && cmd.Args().Len() > 0 {
				return withExit(exitUsage, fmt.Errorf("treehouse close takes --self or a target, not both"))
			}
			if !self && cmd.Args().Len() != 1 {
				return withExit(exitUsage, fmt.Errorf("treehouse close needs one target, or --self to end this seat. `treehouse agents` lists them"))
			}
			if self || cmd.Args().First() == closeSelfTarget {
				name, left, err := closeSelf(cmd.Bool("force"))
				if err != nil {
					return err
				}
				_, err = fmt.Fprintf(cmd.Root().Writer, "closing %s%s\n", name, left)
				return err
			}
			name, code, left, err := closeSession(cmd.Args().First(), cmd.Bool("force"))
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.Root().Writer, "closed %s (exit %d)%s\n", name, code, left)
			return err
		},
	}
}

var errNoRemoteEnd = errors.New("the running treehouse daemon cannot close or drop on another host. " +
	"It restarts on the upgraded binary after five idle minutes, and needs its mesh on")

// closeSession is the one path the CLI and the MCP tool share. The token, when
// the caller runs in a session, lets the daemon refuse closing that session.
func closeSession(target string, force bool) (string, int, string, error) {
	return closeRequest(closeFeature, frame{Target: target, Force: force})
}

// closeSelfTarget is the CLI word for the caller's own session. close_session takes
// self instead, so a name typed as `to` never reaches the caller's own session.
const closeSelfTarget = "self"

// closeSelf ends the caller's own session. The daemon resolves it from the token
// and the reply comes before the end, so the caller reads it while still alive.
func closeSelf(force bool) (string, string, error) {
	if strings.TrimSpace(os.Getenv(sessionTokenEnv)) == "" {
		return "", "", withExit(exitUsage, fmt.Errorf("treehouse close self needs a seat: %s is not set, "+
			"so this process is outside every session", sessionTokenEnv))
	}
	name, _, left, err := closeRequest(closeSelfFeature, frame{Self: true, Force: force})
	return name, left, err
}

// closeRequest answers the seat's name and exit code, and the sentence naming the armed
// timers the close left, which is empty for none.
func closeRequest(feature string, message frame) (string, int, string, error) {
	c, err := dialDaemon(false)
	if err != nil {
		return "", 0, "", withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, feature) {
		return "", 0, "", fmt.Errorf("the running treehouse daemon predates %s. "+
			"It restarts on the upgraded binary after five idle minutes", feature)
	}
	if _, host := splitHost(message.Target); host != "" && !slices.Contains(c.features, remoteEndFeature) {
		return "", 0, "", errNoRemoteEnd
	}
	message.Type = "close"
	message.Token = strings.TrimSpace(os.Getenv(sessionTokenEnv))
	reply, err := c.request(message)
	if err != nil {
		if reply.Code != 0 {
			return "", 0, "", withExit(reply.Code, err)
		}
		return "", 0, "", err
	}
	return reply.Session, reply.Code, reply.Text, nil
}
