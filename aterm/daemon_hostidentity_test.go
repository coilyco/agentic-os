package main

import (
	"context"
	"io"
	"testing"

	"github.com/urfave/cli/v3"
)

func TestADaemonBesideTheHostsDoesNotReadItsBrokerIdentity(t *testing.T) {
	const host, own = "/tmp/host/daemon.sock", "/tmp/own/daemon.sock"
	names := []string{"treehouse-broker", "treehouse-dir", "treehouse-provision-secret-file"}
	for _, test := range []struct {
		name                         string
		token, hostSocket, socketEnv string
		args                         []string
		broker, dir, secret          string
	}{
		{name: "the host's own service", args: []string{"--socket", own}, broker: "wss://env", dir: "/env/dir", secret: "/env/secret"},
		{name: "a seat restarting the host daemon", token: "t", hostSocket: host, socketEnv: host, args: []string{"--socket", host}, broker: "wss://env", dir: "/env/dir", secret: "/env/secret"},
		{name: "a seat's own socket flag", token: "t", hostSocket: host, socketEnv: host, args: []string{"--socket", own}},
		{name: "a seat's own socket variable", token: "t", hostSocket: host, socketEnv: own},
		{name: "a seat an older daemon started", token: "t", socketEnv: host, args: []string{"--socket", own}},
		{name: "asked to by flag", token: "t", hostSocket: host, socketEnv: host, args: []string{"--socket", own, "--treehouse-broker", "wss://flag"}, broker: "wss://flag"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(sessionTokenEnv, test.token)
			t.Setenv(daemonHostSocketEnv, test.hostSocket)
			t.Setenv(daemonSocketEnv, test.socketEnv)
			t.Setenv("ATERM_TREEHOUSE_BROKER", "wss://env")
			t.Setenv("ATERM_TREEHOUSE_DIR", "/env/dir")
			t.Setenv("ATERM_TREEHOUSE_PROVISION_SECRET_FILE", "/env/secret")
			command := newDaemonCommand()
			var got []string
			command.Action = func(_ context.Context, cmd *cli.Command) error {
				for _, name := range names {
					got = append(got, cmd.String(name))
				}
				return nil
			}
			command.Writer, command.ErrWriter = io.Discard, io.Discard
			if err := command.Run(context.Background(), append([]string{"daemon"}, test.args...)); err != nil {
				t.Fatal(err)
			}
			want := []string{test.broker, test.dir, test.secret}
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("--%s = %q, want %q", names[i], got[i], want[i])
				}
			}
		})
	}
}
