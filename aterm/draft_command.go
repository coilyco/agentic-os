package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"
)

func newDraftCommand() *cli.Command {
	return &cli.Command{
		Name:  "draft",
		Usage: "act on the unsent draft in a seat's box",
		Commands: []*cli.Command{{
			Name:          "stash",
			ShellComplete: completeSessionName,
			Usage:         "move a seat's unsent draft into its host's stash, so its queued messages deliver",
			ArgsUsage:     "<role|identity|seat|session>[@host]",
			Description: "Nothing is deleted: the operator restores or discards it in the treehouse client, and the\n" +
				"caller is told its size and age, never its words. A seat may stash a draft untouched for the\n" +
				"daemon's --draft-stash-after, and a coordinator or director at any age. It refuses a seat on\n" +
				"a prompt or typed in during the last 30s. `name@host` is for the director and the operator.",
			Action: func(_ context.Context, cmd *cli.Command) error {
				if cmd.Args().Len() != 1 {
					return withExit(exitUsage, fmt.Errorf("treehouse draft stash needs one target. `treehouse agents` lists them"))
				}
				name, text, err := stashDraftTarget(cmd.Args().First())
				if err != nil {
					return err
				}
				_, err = fmt.Fprintf(cmd.Root().Writer, "%s: %s\n", name, text)
				return err
			},
		}},
	}
}

// stashDraftTarget is the one path the CLI and the MCP tool share. The token, when
// the caller runs in a session, is how the daemon learns its role.
func stashDraftTarget(target string) (string, string, error) {
	c, err := dialDaemon(false)
	if err != nil {
		return "", "", withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, draftStashFeature) {
		return "", "", fmt.Errorf("the running treehouse daemon predates draft stash. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	reply, err := c.request(frame{Type: "draft_stash", Token: token, Target: target})
	if err != nil {
		if reply.Code != 0 {
			return "", "", withExit(reply.Code, err)
		}
		return "", "", err
	}
	return reply.Session, reply.Text, nil
}
