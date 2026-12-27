package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/urfave/cli/v3"
)

// daemonHostSocketEnv names the socket of the daemon that started a seat. Unlike
// daemonSocketEnv, nothing sets it to point a test elsewhere.
const daemonHostSocketEnv = "ATERM_HOST_DAEMON_SOCKET"

// daemonHostStateEnv names the ledger directory of the daemon that started a seat.
const daemonHostStateEnv = "ATERM_HOST_STATE_DIR"

// besideHostDaemon reports a daemon started from inside a seat on a socket other than the
// host daemon's: a throwaway that must not take over this host's broker link.
func besideHostDaemon(socket string) bool {
	if os.Getenv(sessionTokenEnv) == "" {
		return false
	}
	host := hostDaemonSocket()
	return host != "" && socket != host
}

func hostDaemonSocket() string {
	if host := os.Getenv(daemonHostSocketEnv); host != "" {
		return host
	}
	return os.Getenv(daemonSocketEnv) // a seat an older daemon started
}

// isolateBesideHost moves a daemon beside the host's off the host's ledger, which it
// would rewrite (COI-5110). It returns the directory it moved to, empty for no move.
func isolateBesideHost(socket string) (string, error) {
	if !besideHostDaemon(socket) {
		return "", nil
	}
	socket, err := filepath.Abs(socket)
	if err != nil {
		return "", err
	}
	// Holders are found beside the socket, so sharing its directory shares live sessions.
	if filepath.Dir(socket) == filepath.Dir(filepath.Clean(hostDaemonSocket())) {
		return "", fmt.Errorf("%s is in the host daemon's socket directory, so give it its own", socket)
	}
	ledger := filepath.Clean(ledgerDir())
	// Another directory was chosen on purpose. The host's own is only ever inherited.
	if ledger != defaultLedgerDir() && ledger != filepath.Clean(os.Getenv(daemonHostStateEnv)) {
		return "", nil
	}
	own := filepath.Join(filepath.Dir(socket), "state", "sessions")
	return own, os.Setenv(stateDirEnv, own)
}

// hostIdentityEnv is an environment source for the host's broker and mesh settings, which
// a daemon beside the host's does not read. A command line flag still works.
type hostIdentityEnv struct {
	name   string
	socket func() string
}

func (s hostIdentityEnv) Lookup() (string, bool) {
	if besideHostDaemon(s.socket()) {
		return "", false
	}
	return os.LookupEnv(s.name)
}

// IsFromEnv and Key keep the variable named in --help.
func (s hostIdentityEnv) IsFromEnv() bool  { return true }
func (s hostIdentityEnv) Key() string      { return s.name }
func (s hostIdentityEnv) String() string   { return fmt.Sprintf("environment variable %q", s.name) }
func (s hostIdentityEnv) GoString() string { return fmt.Sprintf("hostIdentityEnv{%q}", s.name) }

// meshChoice reads --mesh. Beside the host's daemon only a flag links peers, since the
// tailnet identity it would dial from is the host daemon's (COI-5124).
func meshChoice(cmd *cli.Command) (string, error) {
	mesh := cmd.String("mesh")
	if mesh != "on" && mesh != "off" {
		return "", fmt.Errorf("--mesh is on or off, not %q", mesh)
	}
	if besideHostDaemon(cmd.String("socket")) && !cmd.IsSet("mesh") {
		return "off", nil
	}
	return mesh, nil
}
