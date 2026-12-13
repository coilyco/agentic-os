package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The command and its two earlier names, which stop working on aliasEnd.
// COI-3338, references/treehouse-rename.md
const (
	commandName  = "treectl"
	aliasName    = "aterm"
	productAlias = "treehouse"
	aliasEnd     = "2027-01-15"
)

// execHopEnv marks a command the ATERM_DAEMON_EXEC hop re-ran under the alias, so
// the far side stays quiet about a name the caller never typed.
const execHopEnv = "ATERM_EXEC_HOP"

// selfCallEnv marks this binary launching itself, under whatever path it started from.
const selfCallEnv = "ATERM_SELF_CALL"

// calledByAlias is the old name somebody started this process under. It is empty for
// treectl, for a launch the binary made itself, and for the far side of the exec hop.
func calledByAlias(argv0 string) string {
	name := filepath.Base(argv0)
	if (name != aliasName && name != productAlias) || os.Getenv(selfCallEnv) != "" || os.Getenv(execHopEnv) != "" {
		return ""
	}
	return name
}

// noteAlias logs a call under an old name and tells an `aterm` caller what to run. It
// clears both markers, so no child process inherits them and goes unlogged.
func noteAlias(args []string, logPath string, stderr io.Writer) {
	alias := calledByAlias(args[0])
	_ = os.Unsetenv(selfCallEnv)
	_ = os.Unsetenv(execHopEnv)
	if alias == "" {
		return
	}
	logAliasCall(logPath, alias, args, parentCommand())
	if alias == aliasName {
		fmt.Fprintf(stderr, "treehouse: `%s` is an old name of `%s` and stops working on %s. Run `%s` instead.\n",
			aliasName, commandName, aliasEnd, commandName)
	}
}

func aliasLogPath() string {
	return filepath.Join(realHome(), ".local", "state", "aterm", "alias-calls.log")
}

// logAliasCall appends who used an old name. It keeps the verb and never the arguments,
// which can carry a message body or a token. A failed write never fails the command.
func logAliasCall(path, alias string, args []string, parent string) {
	verb := ""
	if len(args) > 1 {
		verb, _, _ = strings.Cut(args[1], "=")
	}
	cwd, _ := os.Getwd()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	fmt.Fprintf(file, "%s alias=%s verb=%q session=%q parent=%q argv0=%q cwd=%q\n",
		time.Now().UTC().Format(time.RFC3339), alias, verb, os.Getenv(sessionNameEnv), parent, args[0], cwd)
}

func parentCommand() string {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "comm=", "-p", strconv.Itoa(os.Getppid())).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// selfCommand runs this binary again, marked so it is not counted as an alias caller.
func selfCommand(self string, args ...string) *exec.Cmd {
	command := exec.Command(self, args...)
	command.Env = append(os.Environ(), selfCallEnv+"=1")
	return command
}
