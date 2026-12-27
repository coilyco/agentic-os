package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/urfave/cli/v3"
)

// The host name is a label Treehouse accounts keeps per daemon id, read by no identity,
// key or route. See .agents/skills/tooling-aterm-client/references/host-name.md.
const (
	hostNameFeature = "host-name"
	hostNameMax     = 64
	hostNameTimeout = 20 * time.Second
)

var errNoTreehouse = errors.New("this daemon is not enrolled with Treehouse, so it has no host name. " +
	"Enroll it with `treehouse treehouse enroll`")

// checkHostName matches the contract's host_name, so a bad name fails before accounts.
// The contract counts characters, so this counts runes and not bytes.
func checkHostName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > hostNameMax {
		return fmt.Errorf("a host name is 1 to %d characters", hostNameMax)
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return errors.New("a host name has no control characters")
	}
	if strings.TrimSpace(name) != name {
		return errors.New("a host name has no space at either end")
	}
	return nil
}

// hostName reads or sets the name at accounts and adopts the fresh certificate, which
// the broker is handed at once so its list shows the name now.
func (l *brokerLink) hostName(ctx context.Context, name string) (string, error) {
	var extra map[string]string
	if name != "" {
		extra = map[string]string{"name": name}
	}
	if err := l.reissue(ctx, "/v1/daemons/name", extra); err != nil {
		return "", err
	}
	l.mu.Lock()
	s := l.cur
	l.mu.Unlock()
	if s != nil {
		if err := s.send(ctx, brokerMsg{Type: "treehouse.reg.cert.v1", Cert: l.currentCert()}); err != nil {
			l.d.logf("could not hand the broker the renamed certificate, it takes the name on the next dial: %v", err)
		}
	}
	return certName(l.currentCert()), nil
}

// hostNameFrame answers host_name: a read without host_name, a change with it. Only the
// local socket may ask. A client renames through accounts, which needs no daemon at all.
func (d *daemon) hostNameFrame(cl *client, message frame) error {
	if cl.web || cl.remote {
		return withExit(exitUsage, errors.New("a host is renamed from the Treehouse client's host list, or with `treehouse host name` on the host"))
	}
	if message.HostName != "" {
		if err := checkHostName(message.HostName); err != nil {
			return withExit(exitUsage, err)
		}
	}
	link := d.treehouse.Load()
	if link == nil {
		return withExit(exitMissing, errNoTreehouse)
	}
	ctx, cancel := context.WithTimeout(context.Background(), hostNameTimeout)
	defer cancel()
	name, err := link.hostName(ctx, message.HostName)
	if err != nil {
		return fmt.Errorf("Treehouse accounts: %w", err)
	}
	if message.HostName != "" {
		d.logf("host name is now %s", name)
	}
	return cl.c.write(frame{Type: "host_name", ID: message.ID, HostName: name})
}

func newHostNameCommand() *cli.Command {
	return &cli.Command{
		Name:      "name",
		Usage:     "print this host's Treehouse name, or set it",
		ArgsUsage: "[new name]",
		Description: "The name is the label every Treehouse client shows for this host. Treehouse accounts\n" +
			"stores it, so a rename here or in a client's host list reaches every device. It is a label\n" +
			"only: the daemon's identity, certificate, passkeys and seat addresses do not change.",
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 1 {
				return withExit(exitUsage, errors.New("treehouse host name takes one name or none. Quote a name with spaces"))
			}
			request := frame{Type: "host_name"}
			if cmd.Args().Len() == 1 {
				if err := checkHostName(cmd.Args().First()); err != nil {
					return withExit(exitUsage, err)
				}
				request.HostName = cmd.Args().First()
			}
			c, err := dialDaemon(true)
			if err != nil {
				return withExit(exitMissing, err)
			}
			defer c.Close()
			if !slices.Contains(c.features, hostNameFeature) {
				return errors.New("the running treehouse daemon predates host names. " +
					"It restarts on the upgraded binary after five idle minutes")
			}
			reply, err := c.request(request)
			if err != nil {
				if reply.Code != 0 {
					return withExit(reply.Code, err)
				}
				return err
			}
			_, err = fmt.Fprintln(cmd.Root().Writer, reply.HostName)
			return err
		},
	}
}
