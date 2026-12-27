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

// newSessionSizeCommand is what a native shadow's helper runs to report its own root.
// It prints "over" once the seat is past the host's mark and has heard, else "under".
func newSessionSizeCommand() *cli.Command {
	return &cli.Command{
		Name:   "session-size",
		Hidden: true,
		Usage:  "report this seat's session root size to the daemon",
		Flags: []cli.Flag{
			&cli.Int64Flag{Name: "bytes", Usage: "what the session root holds", Required: true},
			&cli.StringFlag{Name: "root", Usage: "the session root"},
			&cli.StringFlag{Name: "largest", Usage: "its largest directories, as one line"},
			&cli.BoolFlag{Name: "told", Usage: "the seat has already heard"},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			over, err := reportSessionSize(frame{
				Type: sessionSizeFrame, Size: cmd.Int64("bytes"), Path: cmd.String("root"),
				Body: cmd.String("largest"), Told: cmd.Bool("told"),
			})
			if err != nil {
				return err
			}
			word := "under"
			if over {
				word = "over"
			}
			_, err = fmt.Fprintln(cmd.Root().Writer, word)
			return err
		},
	}
}

// reportSessionSize sends the report under the caller's own session token.
func reportSessionSize(report frame) (bool, error) {
	report.Token = strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if report.Token == "" {
		return false, withExit(exitUsage, fmt.Errorf("treehouse session-size runs inside a seat, and %s is not set here", sessionTokenEnv))
	}
	c, err := dialDaemon(false)
	if err != nil {
		return false, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, sessionSizeFeature) {
		return false, errors.New("the running treehouse daemon predates the session size warning")
	}
	reply, err := c.request(report)
	if err != nil {
		if reply.Code != 0 {
			return false, withExit(reply.Code, err)
		}
		return false, err
	}
	return reply.Told, nil
}
