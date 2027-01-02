package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

func newPasskeyCommand() *cli.Command {
	return &cli.Command{
		Name:  "passkey",
		Usage: "enroll or revoke the passkey a remote tailnet device asserts to type",
		Description: "A device on the tailnet reads sessions but types only after a passkey assertion\n" +
			"with user verification, from the client at " + passkeyOrigin + ", or a device key\n" +
			"from the Android app. One code enrolls either, and revoke forgets both. Both verbs refuse\n" +
			"from inside a session, since only Kai's own terminal may change who can type.",
		Commands: []*cli.Command{
			newPasskeyCheckCommand(),
			{
				Name:  "enroll",
				Usage: "print a one-time code that lets one device enroll a passkey, publishing it only to a --passkeys-ssm parameter named",
				Flags: []cli.Flag{passkeysSSMFlag(), &cli.BoolFlag{Name: "no-publish", Usage: "print the code and return, without waiting to publish"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					before := storeStamp()
					out := cmd.Root().Writer
					reply, _, err := passkeyAdmin("passkey_mint", out)
					if err != nil {
						return err
					}
					fmt.Fprintf(out, "enrollment code %s, good for %d minutes and one enrollment.\n"+
						"Enter it in the treehouse client at %s, or in the treehouse Android app.\n", reply.EnrollCode, reply.ExpiresIn/60, passkeyOrigin)
					name := publishTarget(cmd)
					if name == "" {
						return nil
					}
					fmt.Fprintf(out, "Waiting for the enrollment, then publishing to %s for the other daemons. Ctrl-C skips it.\n", name)
					if !waitForEnrollment(before, time.Duration(reply.ExpiresIn)*time.Second) {
						fmt.Fprintln(out, "No enrollment arrived, so nothing was published.")
						return nil
					}
					if err := publishPasskeys(name); err != nil {
						return withExit(exitSpawn, fmt.Errorf("enrolled, but not published: %w", err))
					}
					_, err = fmt.Fprintf(out, "Published. Other daemons that follow %s pick it up on their next refresh.\n", name)
					return err
				},
			},
			{
				Name:  "publish",
				Usage: "publish this host's passkeys to SSM, where other daemons follow them",
				Flags: []cli.Flag{passkeysSSMFlag()},
				Action: func(_ context.Context, cmd *cli.Command) error {
					name := publishTarget(cmd)
					if name == "" {
						return withExit(exitUsage, errors.New("name the parameter with --passkeys-ssm, since nothing is published by default"))
					}
					if err := publishPasskeys(name); err != nil {
						return withExit(exitSpawn, err)
					}
					_, err := fmt.Fprintf(cmd.Root().Writer, "published to %s\n", name)
					return err
				},
			},
			{
				Name:  "list",
				Usage: "show each enrolled credential: its kind, key_id, when it enrolled, and when it last asserted",
				Flags: []cli.Flag{&cli.BoolFlag{Name: "sudo-keys", Usage: "print the hardware-backed device keys as sudo trusted-keys lines, key_id then public key"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					out := cmd.Root().Writer
					if cmd.Bool("sudo-keys") {
						return printSudoKeys(out)
					}
					reply, _, err := passkeyAdmin("passkey_list", io.Discard)
					if err != nil {
						return err
					}
					if len(reply.Passkeys) == 0 {
						_, err = fmt.Fprintln(out, "no passkey or device key is enrolled")
						return err
					}
					for _, entry := range reply.Passkeys {
						fmt.Fprintf(out, "%-10s %s  enrolled %s  last used %s\n", entry.Kind, entry.KeyID, stampOrNever(entry.Enrolled, "unknown"), stampOrNever(entry.LastUsed, "never"))
					}
					return nil
				},
			},
			{
				Name:      "revoke",
				ArgsUsage: "[key_id]",
				Usage:     "forget every enrolled passkey here, or only the one key_id named, and on followers of a --passkeys-ssm parameter named",
				Flags:     []cli.Flag{passkeysSSMFlag(), &cli.BoolFlag{Name: "no-publish", Usage: "revoke here only, leaving the published passkeys"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					out := cmd.Root().Writer
					keyID := cmd.Args().First()
					if _, _, err := passkeyAdmin("passkey_revoke", out, keyID); err != nil {
						return err
					}
					if keyID != "" {
						fmt.Fprintf(out, "%s is revoked here, and the other credentials stay enrolled\n", keyID)
					} else {
						fmt.Fprintln(out, "every passkey is revoked here")
					}
					name := publishTarget(cmd)
					if name == "" {
						return nil
					}
					if err := publishPasskeys(name); err != nil {
						return withExit(exitSpawn, fmt.Errorf("revoked here, but the published passkeys remain: %w", err))
					}
					_, err := fmt.Fprintf(out, "Published the revoke to %s. Followers drop the passkeys on their next refresh.\n", name)
					return err
				},
			},
		},
	}
}

// passkeyAdmin sends kind and reports whether the daemon is a personal host, which asks
// Touch ID first.
func passkeyAdmin(kind string, notice io.Writer, keyID ...string) (frame, bool, error) {
	c, err := dialDaemon(false)
	if err != nil {
		return frame{}, false, withExit(exitMissing, err)
	}
	defer c.Close()
	personal := c.peerKind == string(hostPersonal)
	if !slices.Contains(c.features, passkeyFeature) {
		return frame{}, personal, fmt.Errorf("the running treehouse daemon predates passkeys. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	if personal {
		fmt.Fprintln(notice, "This is a personal host, so it asks for Touch ID on it now.")
	}
	reply, err := c.request(frame{Type: kind, KeyID: strings.Join(keyID, "")})
	if err != nil && reply.Code != 0 {
		return reply, personal, withExit(reply.Code, err)
	}
	return reply, personal, err
}

func stampOrNever(t time.Time, absent string) string {
	if t.IsZero() {
		return absent
	}
	return t.Local().Format("2006-01-02 15:04")
}

// publishTarget is where an enroll or revoke publishes, empty for nowhere. Nothing is
// published unless a parameter is named, since SSM replication is cut.
func publishTarget(cmd *cli.Command) string {
	name := cmd.String("passkeys-ssm")
	if cmd.Bool("no-publish") || name == "off" {
		return ""
	}
	return name
}

func passkeysSSMFlag() cli.Flag {
	return &cli.StringFlag{
		Name:    "passkeys-ssm",
		Usage:   "an SSM parameter to publish this host's passkeys to for other daemons. Unset or off publishes nowhere",
		Sources: cli.EnvVars("ATERM_PASSKEYS_SSM"),
	}
}

// printSudoKeys writes the trusted-keys lines a root sudo approver reads, for every
// device key attested by secure hardware. A software key is never listed.
func printSudoKeys(out io.Writer) error {
	reply, _, err := passkeyAdmin("passkey_list", io.Discard)
	if err != nil {
		return err
	}
	lines := sudoKeyLines(reply.Passkeys)
	if len(lines) == 0 {
		return withExit(exitMissing, errors.New("no hardware-backed phone key is enrolled on this host"))
	}
	_, err = fmt.Fprintln(out, strings.Join(lines, "\n"))
	return err
}

// sudoKeyLines is one `key_id public_key` line per hardware-backed device key.
func sudoKeyLines(entries []passkeyEntry) []string {
	var lines []string
	for _, entry := range entries {
		if entry.Kind == "device_key" && hardwareKey(entry.Level) && entry.PublicKey != "" {
			lines = append(lines, entry.KeyID+" "+entry.PublicKey)
		}
	}
	return lines
}
