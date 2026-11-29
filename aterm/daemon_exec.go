package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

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
	if hopDiagnosed() {
		return hopRunner(bin, argv)
	}
	if err := execProcess(bin, argv, os.Environ()); err != nil {
		return fmt.Errorf("run %s through %s: %w", filepath.Base(os.Args[0]), daemonExecEnv, err)
	}
	return nil
}

// startingWindow is how long after a boot a daemon that does not answer counts as still
// starting rather than down. kai-server's pod served about 80s after its node came back.
const startingWindow = 10 * time.Minute

// hostUptime reads how long this host has been up. A test swaps it.
var hostUptime = readHostUptime

// startingOrDown names which a daemon that does not answer is, from this host's uptime,
// and empty when the uptime cannot be read. COI-4003
func startingOrDown() string {
	up, ok := hostUptime()
	if !ok {
		return ""
	}
	if up < startingWindow {
		return fmt.Sprintf("This host booted %s ago, so the daemon is most likely still starting. Retry in a minute", up.Round(time.Second))
	}
	return fmt.Sprintf("This host has been up %s, so a boot does not explain it: the daemon is down, not starting", up.Round(time.Minute))
}

// dialFailure says what a failed dial means. A socket that is not there is a host with
// no daemon, so it names the seams that reach one elsewhere.
func dialFailure(socket string, err error) error {
	which := startingOrDown()
	if which != "" {
		which = " " + which + "."
	}
	if errors.Is(err, syscall.ENOENT) {
		return fmt.Errorf("no treehouse daemon runs at %s, since that socket does not exist.%s "+
			"If this host's daemon runs somewhere else, such as a container, set %s to its socket "+
			"or %s to the command that reaches it: %w", socket, which, daemonSocketEnv, daemonExecEnv, err)
	}
	return fmt.Errorf("the treehouse daemon at %s is not answering.%s %w", socket, which, err)
}

// hopDiagnosed are the verbs whose exec hop runs as a child, so a hop that fails before
// treehouse runs on the far side is told apart as starting or down. COI-4003
func hopDiagnosed() bool { return len(os.Args) > 1 && os.Args[1] == "passkey" }

// exitProcess ends this process with a child's code. A test swaps it.
var exitProcess = os.Exit

// hopRunner is runHop, swapped by a test that must not run the prefix.
var hopRunner = runHop

// runHop runs argv as a child on this terminal and returns only when the hop failed.
// What the far side's treehouse said is on stderr already, and its code passes.
func runHop(bin string, argv []string) error {
	command := exec.Command(bin, argv[1:]...)
	command.Stdin, command.Stdout = os.Stdin, os.Stdout
	var far farSideTail
	command.Stderr = io.MultiWriter(os.Stderr, &far)
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupted)
	err := command.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		exitProcess(0)
		return nil
	case !errors.As(err, &exitErr):
		return fmt.Errorf("run %s through %s: %w", filepath.Base(os.Args[0]), daemonExecEnv, err)
	case len(interrupted) > 0 || far.spoke():
		exitProcess(exitErr.ExitCode())
		return nil
	}
	which := startingOrDown()
	if which == "" {
		which = "This host cannot read its uptime, so starting and down look alike from here"
	}
	return withExit(exitMissing, fmt.Errorf("%s exited %d before treehouse ran beside the daemon, so the daemon's container did not answer. %s. Its own error is above",
		filepath.Base(bin), exitErr.ExitCode(), which))
}

// farSideTail keeps the last of a child's stderr, to tell whether treehouse ran on the
// far side: its errors open "treehouse:", or "aterm:" from an image before the rename.
type farSideTail struct{ buf []byte }

func (f *farSideTail) Write(p []byte) (int, error) {
	f.buf = append(f.buf, p...)
	if len(f.buf) > 8192 {
		f.buf = f.buf[len(f.buf)-8192:]
	}
	return len(p), nil
}

func (f *farSideTail) spoke() bool {
	for _, line := range strings.Split(string(f.buf), "\n") {
		if strings.HasPrefix(line, "treehouse:") || strings.HasPrefix(line, "aterm:") {
			return true
		}
	}
	return false
}
