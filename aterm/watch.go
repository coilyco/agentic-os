package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

func newWatchCommand() *cli.Command {
	return &cli.Command{
		Name:  "watch",
		Usage: "register for an event the daemon watches, and be woken when it fires",
		Description: "`add` names an event. The daemon polls it and types one message into this seat\n" +
			"when it happens, stamped `[from treehouse watch-<id>]`, so the seat waits with no timer\n" +
			"ticking. A watch follows the seat's conversation through a reload and a daemon restart,\n" +
			"and one that has not fired after 7 days wakes the seat to say so. Keep a timer armed\n" +
			"beside a watch the work cannot do without. See references/seat-watches.md in tooling-aterm-client.",
		Commands: []*cli.Command{
			{
				Name:      "add",
				Usage:     "register a watch on this seat",
				ArgsUsage: "<kind> <target> [note...]",
				Description: "Kinds:\n" +
					"  " + kindPRMerged + " OWNER/REPO#N    the pull request merges, or closes unmerged\n" +
					"  " + kindRunsDone + " OWNER/REPO@SHA  every workflow run for the full 40 character commit completes\n" +
					"The note, when given, comes back with the wake as the step to take.",
				Action: func(_ context.Context, cmd *cli.Command) error {
					args := cmd.Args().Slice()
					if len(args) < 2 {
						return withExit(exitUsage, errors.New("treehouse watch add needs a kind and a target"))
					}
					reply, err := watchRequest(frame{Type: "watch_add", Event: args[0], Target: args[1],
						Body: strings.Join(args[2:], " "), WatchToken: seatGithubToken()})
					if err != nil {
						return err
					}
					for _, w := range reply.Watches {
						_, err = fmt.Fprintf(cmd.Root().Writer, "%s watching %s, expires %s\n",
							w.ID, w.Subject, w.Expires.UTC().Format("2006-01-02T15:04Z"))
					}
					return err
				},
			},
			{
				Name:  "list",
				Usage: "list every registered watch on this host",
				Flags: []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "machine-readable"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					reply, err := watchRequest(frame{Type: "watch_list"})
					if err != nil {
						return err
					}
					writer := cmd.Root().Writer
					if cmd.Bool("json") {
						encoded, _ := json.MarshalIndent(reply.Watches, "", "  ")
						_, err = fmt.Fprintf(writer, "%s\n", encoded)
						return err
					}
					if len(reply.Watches) == 0 {
						_, err = fmt.Fprintln(writer, "no registered watch")
						return err
					}
					for _, w := range reply.Watches {
						fmt.Fprintln(writer, formatWatchRow(w))
					}
					return nil
				},
			},
			{
				Name:      "cancel",
				Usage:     "drop a registered watch",
				ArgsUsage: "<id>",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() != 1 {
						return withExit(exitUsage, errors.New("treehouse watch cancel needs one id. `treectl watch list` shows them"))
					}
					reply, err := watchRequest(frame{Type: "watch_cancel", Target: cmd.Args().First()})
					if err != nil {
						return err
					}
					_, err = fmt.Fprintln(cmd.Root().Writer, reply.Text)
					return err
				},
			},
		},
	}
}

// seatGithubToken is the login this seat already holds, which a watch reads GitHub with.
// A seat logged in through gh's hosts.yml has no variable set, so gh is asked last.
func seatGithubToken() string {
	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if token := strings.TrimSpace(os.Getenv(name)); token != "" {
			return token
		}
	}
	gh, err := exec.LookPath("gh")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, gh, "auth", "token").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// watchRequest sends one watch frame with this session's token. It starts a daemon,
// since a watch is held by one and listed from its file.
func watchRequest(message frame) (frame, error) {
	c, err := dialDaemon(true)
	if err != nil {
		return frame{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, watchesFeature) {
		return frame{}, errors.New("the running treehouse daemon predates seat watches, so nothing was registered. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	message.Token = strings.TrimSpace(os.Getenv(sessionTokenEnv))
	reply, err := c.request(message)
	if err != nil && reply.Code != 0 {
		return reply, withExit(reply.Code, err)
	}
	return reply, err
}
