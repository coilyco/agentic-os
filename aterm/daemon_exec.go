package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/charmbracelet/x/term"
)

// daemonExecEnv is a command prefix that reaches a daemon running where no socket here
// can, a container for one. docs/aterm-daemon.md, COI-3949
const daemonExecEnv = "ATERM_DAEMON_EXEC"

// daemonExecTTY in the prefix becomes -t when stdin is a terminal and drops otherwise,
// since a forced -t breaks every non-interactive caller.
const daemonExecTTY = "{tty}"

// execProcess replaces this process, and stdinTerminal reads stdin. A test swaps both.
var (
	execProcess   = syscall.Exec
	stdinTerminal = func() bool { return term.IsTerminal(os.Stdin.Fd()) }
)

// daemonExecPrefix is the prefix split on whitespace. An explicit socket wins, so a
// prefix setting one cannot loop, and a session holds its terminal here, so never moves.
func daemonExecPrefix() []string {
	if os.Getenv(daemonSocketEnv) != "" || (len(os.Args) > 1 && os.Args[1] == sessionCommand) {
		return nil
	}
	var prefix []string
	for _, field := range strings.Fields(os.Getenv(daemonExecEnv)) {
		if field == daemonExecTTY {
			if !stdinTerminal() {
				continue
			}
			field = "-t"
		}
		prefix = append(prefix, field)
	}
	return prefix
}

// execThroughDaemon re-runs this whole command through the prefix, and returns only
// when it could not.
func execThroughDaemon(prefix []string) error {
	bin, err := exec.LookPath(prefix[0])
	if err != nil {
		return fmt.Errorf("%s names %q, which is not on PATH here: %w", daemonExecEnv, prefix[0], err)
	}
	// The far side runs the alias, which old and new images both carry, until the image
	// carries treehouse. env is on every image, so the marker needs nothing else there.
	argv := append(append(append([]string{}, prefix...), "env", execHopEnv+"=1", aliasName), os.Args[1:]...)
	if err := execProcess(bin, argv, os.Environ()); err != nil {
		return fmt.Errorf("run %s through %s: %w", filepath.Base(os.Args[0]), daemonExecEnv, err)
	}
	return nil
}

// dialFailure says what a failed dial means. A socket that is not there is a host with
// no daemon, so it names the seams that reach one elsewhere.
func dialFailure(socket string, err error) error {
	if errors.Is(err, syscall.ENOENT) {
		return fmt.Errorf("no treehouse daemon runs at %s, since that socket does not exist. "+
			"If this host's daemon runs somewhere else, such as a container, set %s to its socket "+
			"or %s to the command that reaches it: %w", socket, daemonSocketEnv, daemonExecEnv, err)
	}
	return fmt.Errorf("the treehouse daemon at %s is not answering: %w", socket, err)
}
