package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

// loginPoll is how often a waiting `treehouse login` asks how the sign-in stands.
const loginPoll = 2 * time.Second

func newLoginCommand() *cli.Command {
	return &cli.Command{
		Name:      "login",
		Usage:     "renew an AWS SSO, gcloud or Claude Code login, approved by the person from any device",
		ArgsUsage: "<aws|gcloud|claude>",
		Description: "Run it when a command fails on an expired login, or before a Claude Code sign-in ends. The daemon runs the CLI's own sign-in,\n" +
			"pings the person, and shows a sign-in card. This waits until they finish, then exits 0.\n" +
			"A sign-in already running is joined, so many seats ping once. No link or code is printed\n" +
			"inside a seat. A terminal outside every seat is shown the link too.",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "sso-session", Usage: "the sso-session in the AWS config, needed when it names several"},
			&cli.BoolFlag{Name: "no-wait", Usage: "start the sign-in and return without waiting for it"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			provider := cmd.Args().First()
			if _, ok := loginProviders[provider]; cmd.Args().Len() != 1 || !ok {
				return withExit(exitUsage, errors.New("treectl login needs one of aws, gcloud or claude"))
			}
			c, err := dialDaemon(false)
			if err != nil {
				return withExit(exitMissing, err)
			}
			defer c.Close()
			return runLogin(ctx, c, frame{
				Type: "login_start", Provider: provider, SSOSession: cmd.String("sso-session"),
				Token: strings.TrimSpace(os.Getenv(sessionTokenEnv)),
			}, !cmd.Bool("no-wait"), loginPoll, cmd.Root().Writer)
		},
	}
}

// runLogin starts or joins the sign-in start names, then follows it to its end.
func runLogin(ctx context.Context, c *conn, start frame, wait bool, every time.Duration, out io.Writer) error {
	if !slices.Contains(c.features, loginFeature) {
		return withExit(exitFailure, errors.New("the running treehouse daemon predates login. "+
			"It restarts on the upgraded binary after five idle minutes"))
	}
	reply, err := c.request(start)
	if err != nil {
		if reply.Code != 0 {
			return withExit(reply.Code, withReason(reply.Reason, err))
		}
		return withReason(reply.Reason, err)
	}
	view, ok := loginOf(reply.Logins, start.Provider)
	if !ok {
		return withExit(exitFailure, errors.New("the daemon started a sign-in and listed none"))
	}
	fmt.Fprintf(out, "%s sign-in asked for. It is on a card in Treehouse.\n", view.Title)
	id, shown := view.ID, false
	for {
		switch {
		case view.State == loginDone:
			fmt.Fprintf(out, "%s is signed in.\n", view.Title)
			return nil
		case view.State == loginFailed:
			return withExit(exitFailure, errors.New(view.Error))
		case view.URL != "" && !shown:
			shown = true
			fmt.Fprintf(out, "Or open this: %s\n", view.URL)
			if view.UserCode != "" {
				fmt.Fprintf(out, "Confirm the code: %s\n", view.UserCode)
			}
		}
		if !wait {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(every):
		}
		reply, err := c.request(frame{Type: "logins"})
		if err != nil {
			return withExit(exitFailure, err)
		}
		if view, ok = loginOf(reply.Logins, start.Provider); !ok || view.ID != id {
			return withExit(exitFailure, errors.New("the daemon no longer holds that sign-in, so run it again"))
		}
	}
}

func loginOf(views []loginView, provider string) (loginView, bool) {
	at := slices.IndexFunc(views, func(v loginView) bool { return v.Provider == provider })
	if at < 0 {
		return loginView{}, false
	}
	return views[at], true
}
