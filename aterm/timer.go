package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

func newTimerCommand() *cli.Command {
	return &cli.Command{
		Name:  "timer",
		Usage: "arm a timer the daemon holds, which survives a reload and a daemon restart",
		Description: "`add` types the prompt back into this seat when it is due, stamped\n" +
			"`[from treehouse timer-<id>]`. The timer follows the seat's conversation through a\n" +
			"reload, a reopen and a daemon restart. One missed while the host slept or the seat was\n" +
			"gone fires as soon as both are back, and the operator is told once it is 5 minutes late.\n" +
			"Use it for anything another seat or a ship waits on, where a harness's own scheduler\n" +
			"would be lost with its process. See references/seat-timers.md in tooling-aterm-client.",
		Commands: []*cli.Command{
			{
				Name:      "add",
				Usage:     "arm a timer on this seat",
				ArgsUsage: "<when> <prompt...>",
				Description: "<when> is a delay such as 15m or 1h30m, a UTC time of day such as 17:31Z,\n" +
					"or a full time such as 2026-12-14T17:31:00Z. A prompt of `-` reads stdin.",
				Action: func(_ context.Context, cmd *cli.Command) error {
					args := cmd.Args().Slice()
					if len(args) < 2 {
						return withExit(exitUsage, errors.New("treehouse timer add needs a time and a prompt"))
					}
					prompt := strings.Join(args[1:], " ")
					if prompt == "-" {
						raw, err := io.ReadAll(io.LimitReader(os.Stdin, maxTimerBody+1))
						if err != nil {
							return err
						}
						prompt = string(raw)
					}
					now := time.Now()
					due, err := parseDue(now, args[0])
					if err != nil {
						return withExit(exitUsage, err)
					}
					reply, err := timerRequest(frame{Type: "timer_add", Body: prompt, Due: &due})
					if err != nil {
						return err
					}
					for _, t := range reply.Timers {
						_, err = fmt.Fprintf(cmd.Root().Writer, "%s armed for %s, in %s\n",
							t.ID, t.Due.UTC().Format(time.RFC3339), t.Due.Sub(now).Round(time.Second))
					}
					return err
				},
			},
			{
				Name:  "list",
				Usage: "list every pending timer on this host",
				Flags: []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "machine-readable"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					reply, err := timerRequest(frame{Type: "timer_list"})
					if err != nil {
						return err
					}
					writer := cmd.Root().Writer
					if cmd.Bool("json") {
						encoded, _ := json.MarshalIndent(reply.Timers, "", "  ")
						_, err = fmt.Fprintf(writer, "%s\n", encoded)
						return err
					}
					if len(reply.Timers) == 0 {
						_, err = fmt.Fprintln(writer, "no pending timer")
						return err
					}
					for _, t := range reply.Timers {
						seat := t.Session
						if seat == "" {
							seat = t.Identity + " (no live seat)"
						}
						fmt.Fprintf(writer, "%s  %s  %-32s %s\n", t.ID, t.Due.UTC().Format(time.RFC3339), seat, t.Note)
					}
					return nil
				},
			},
			{
				Name:      "cancel",
				Usage:     "drop a pending timer",
				ArgsUsage: "<id>",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() != 1 {
						return withExit(exitUsage, errors.New("treehouse timer cancel needs one id. `treehouse timer list` shows them"))
					}
					reply, err := timerRequest(frame{Type: "timer_cancel", Target: cmd.Args().First()})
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

// timerRequest sends one timer frame with this session's token. It starts a daemon,
// since a timer is held by one and listed from its file.
func timerRequest(message frame) (frame, error) {
	c, err := dialDaemon(true)
	if err != nil {
		return frame{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, timersFeature) {
		return frame{}, errors.New("the running treehouse daemon predates seat timers, so nothing was armed. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	message.Token = strings.TrimSpace(os.Getenv(sessionTokenEnv))
	reply, err := c.request(message)
	if err != nil && reply.Code != 0 {
		return reply, withExit(reply.Code, err)
	}
	return reply, err
}

// parseDue reads a delay, a UTC time of day, or a full time. A time of day just
// passed is refused, since reading it as tomorrow would miss a window by a day.
func parseDue(now time.Time, text string) (time.Time, error) {
	now = now.UTC()
	if delay, err := time.ParseDuration(text); err == nil {
		if delay <= 0 {
			return time.Time{}, fmt.Errorf("%q is not a delay into the future", text)
		}
		return now.Add(delay), nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00"} {
		if at, err := time.Parse(layout, text); err == nil {
			if !at.After(now) {
				return time.Time{}, fmt.Errorf("%s has passed, it is %s", text, now.Format(time.RFC3339))
			}
			return at.UTC(), nil
		}
	}
	clock, err := time.Parse("15:04Z", text)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a delay (15m), a UTC time (17:31Z) or a full time (2026-12-14T17:31:00Z)", text)
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, time.UTC)
	if !at.After(now) {
		if now.Sub(at) < 12*time.Hour {
			return time.Time{}, fmt.Errorf("%s passed %s ago. Name the date to mean tomorrow", text, now.Sub(at).Round(time.Second))
		}
		at = at.Add(24 * time.Hour)
	}
	return at, nil
}
