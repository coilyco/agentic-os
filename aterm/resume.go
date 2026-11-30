package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

// defaultPermissionMode is what a resume asks claude for, since claude otherwise brings
// back the mode stored with the conversation. COI-2687 made bypass the seats' mode.
const defaultPermissionMode = "bypassPermissions"

// resumeRun runs the launch a resume resolves to. A variable so a test reads the
// arguments without opening a window.
var resumeRun = func(self string, args []string, stdout, stderr io.Writer) error {
	command := exec.Command(self, args...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, stdout, stderr
	return command.Run()
}

// liveSessionNames is who the daemon holds now, or nobody while none answers.
func liveSessionNames() map[string]bool {
	live := map[string]bool{}
	c, err := dialDaemon(false)
	if err != nil {
		return live
	}
	defer c.Close()
	if reply, err := c.request(frame{Type: "list"}); err == nil {
		for _, view := range reply.Sessions {
			live[view.Name] = true
		}
	}
	return live
}

// liveRecords marks, per index, the record a live session is writing: the newest under
// its name, since an older one under a reused name is a dead seat's (COI-4105).
func liveRecords(entries []ledgerEntry, live map[string]bool) []bool {
	marked := make([]bool, len(entries))
	newest := map[string]int{}
	for index, entry := range entries {
		newest[entry.Name] = index
	}
	for name, index := range newest {
		marked[index] = live[name]
	}
	return marked
}

// findResumable picks the record a name or role slug means, among sessions that
// are not live. Either takes its most recent record.
func findResumable(entries []ledgerEntry, live map[string]bool, target string) (ledgerEntry, error) {
	var byName, byRole []ledgerEntry
	for index, isLive := range liveRecords(entries, live) {
		entry := entries[index]
		switch {
		case isLive:
		case entry.Name == target:
			byName = append(byName, entry)
		case entry.Role == target:
			byRole = append(byRole, entry)
		}
	}
	if len(byName) > 0 {
		return byName[len(byName)-1], nil
	}
	if live[target] {
		return ledgerEntry{}, withExit(exitUsage, fmt.Errorf("%s is live, so `treehouse attach %s` reaches it", target, target))
	}
	if len(byRole) > 0 {
		return byRole[len(byRole)-1], nil
	}
	return ledgerEntry{}, withExit(exitOffRoster, fmt.Errorf("no recorded session answers to %q. `treehouse resume --list` shows them", target))
}

// resumeArgs is the launch that reopens an entry's conversation, in its old directory
// when that still exists. `all` is the ledger, for peers when finding it. docs/aterm.md.
func resumeArgs(entry ledgerEntry, all []ledgerEntry, headless, dryRun bool) ([]string, error) {
	resume, err := resumeHarnessArgs(entry, all)
	if err != nil {
		return nil, err
	}
	// Explicit either way, so the relaunch never falls back to the operator default.
	args := []string{"--headless=" + strconv.FormatBool(headless)}
	if dryRun {
		args = append(args, "--dry-run")
	}
	if info, err := os.Stat(entry.Cwd); err == nil && info.IsDir() {
		args = append(args, "--working-directory", entry.Cwd)
	}
	// The seat keeps the name its transcript and stamps used. A name the roster no
	// longer allows, such as a retired alternate, is dropped and one is drawn (COI-2819).
	if entry.Identity != "" {
		args = append(args, "--prefer-identity", entry.Identity)
	}
	// Goose asks before resuming outside the directory it recorded, which a headless
	// seat cannot answer, so a goose seat resumes in a shadow of the recorded code.
	if entry.Seat == "goose" {
		if id := gooseShadowCode(gooseDB(entry), resume[len(resume)-1]); id != "" {
			args = append(args, "--shadow-id", id)
		}
	}
	return append(append(args, entry.Role, entry.Seat, "--"), resume...), nil
}

// keepPermissionMode leaves the mode the conversation stored, which is claude's own rule.
const keepPermissionMode = "keep"

// harnessArgs are what follows `--resume <id>`: the permission mode, unless the caller
// named one or asked to keep the stored one, then the caller's own harness arguments.
func harnessArgs(seat, mode string, extra []string) []string {
	var args []string
	// A permission mode is claude's. Another harness would take it as an unknown flag.
	if seat == "claude" && mode != "" && mode != keepPermissionMode && !callerSetsPermissions(extra) {
		args = append(args, "--permission-mode", mode)
	}
	return append(args, extra...)
}

func callerSetsPermissions(extra []string) bool {
	for _, arg := range extra {
		name, _, _ := strings.Cut(arg, "=")
		if name == "--permission-mode" || name == "--dangerously-skip-permissions" {
			return true
		}
	}
	return false
}

func newResumeCommand() *cli.Command {
	return &cli.Command{
		Name:      "resume",
		Usage:     "reopen the conversation of a session that is no longer live, after a reboot or a lost holder",
		ArgsUsage: "[session or role]",
		Description: "The daemon records each session in " + stateDirEnv + " or ~/.local/state/aterm/sessions,\n" +
			"never its environment. Resume relaunches the role with the harness's own resume of the\n" +
			"recorded conversation, so the new session carries the old one's context. Claude's id is\n" +
			"recorded at launch. A codex, goose or opencode conversation is found in that harness's\n" +
			"own files, so it resumes only while they are still there.",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "list", Usage: "list the sessions that can be resumed"},
			&cli.BoolFlag{Name: "headless", Usage: "resume in the daemon with no window. Defaults to ATERM_HEADLESS"},
			&cli.BoolFlag{Name: "dry-run", Usage: "print the launch plan without opening anything"},
			&cli.StringFlag{
				Name: "permission-mode", Value: defaultPermissionMode,
				Usage: "claude permission mode for the resumed session, or `keep` for the stored one",
			},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			entries := readLedger(ledgerDir())
			live := liveSessionNames()
			if cmd.Bool("list") {
				return listResumable(cmd.Root().Writer, entries, live)
			}
			target := strings.TrimSpace(cmd.Args().First())
			if target == "" {
				return withExit(exitUsage, fmt.Errorf("name a session or role. `treehouse resume --list` shows what can be resumed"))
			}
			entry, err := findResumable(entries, live, target)
			if err != nil {
				return err
			}
			args, err := resumeArgs(entry, entries, headlessFor(cmd), cmd.Bool("dry-run"))
			if err != nil {
				return err
			}
			args = append(args, harnessArgs(entry.Seat, cmd.String("permission-mode"), cmd.Args().Tail())...)
			self, err := os.Executable()
			if err != nil {
				return err
			}
			return resumeRun(self, args, cmd.Root().Writer, cmd.Root().ErrWriter)
		},
	}
}

// resumeCause keeps a long wrapped error to the part that names the cause.
func resumeCause(text string) string {
	text = firstLine(text)
	if index := strings.LastIndex(text, ": "); index >= 0 && len(text) > 110 {
		return text[index+2:]
	}
	return text
}

func listResumable(out io.Writer, entries []ledgerEntry, live map[string]bool) error {
	shown := 0
	for index, isLive := range liveRecords(entries, live) {
		entry := entries[index]
		if isLive {
			continue
		}
		state, note := "running when last seen", ""
		switch {
		case entry.Ended != nil && entry.Lost:
			state = "dead, holder gone, found " + entry.Ended.Local().Format(time.DateTime)
		case entry.Ended != nil:
			state = "ended " + entry.Ended.Local().Format(time.DateTime)
		}
		if _, err := resumeHarnessArgs(entry, entries); err != nil {
			note = "  (not resumable: " + resumeCause(err.Error()) + ")"
		}
		fmt.Fprintf(out, "%s  %s  %s%s\n", entry.Name, entry.Role, state, note)
		shown++
	}
	if shown == 0 {
		_, err := fmt.Fprintln(out, "nothing to resume")
		return err
	}
	return nil
}
