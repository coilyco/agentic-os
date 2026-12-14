package main

import (
	"fmt"
	"os"
)

// daemonHostSocketEnv names the socket of the daemon that started a seat. Unlike
// daemonSocketEnv, nothing sets it to point a test elsewhere.
const daemonHostSocketEnv = "ATERM_HOST_DAEMON_SOCKET"

// besideHostDaemon reports a daemon started from inside a seat on a socket other than the
// host daemon's: a throwaway that must not take over this host's broker link (COI-4851).
func besideHostDaemon(socket string) bool {
	if os.Getenv(sessionTokenEnv) == "" {
		return false
	}
	host := os.Getenv(daemonHostSocketEnv)
	if host == "" {
		host = os.Getenv(daemonSocketEnv) // a seat an older daemon started
	}
	return host != "" && socket != host
}

// hostIdentityEnv is an environment source for the host's broker identity, which a daemon
// beside the host's does not read. A flag on the command line still works.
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
