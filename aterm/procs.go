package main

// Every seat shares the daemon's cgroup and reading process environments is refused,
// so a seat's processes are found by ancestry and working directory (COI-5562).

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/urfave/cli/v3"
)

const (
	procRoot        = "/proc"
	procCommandWide = 120
)

type procEntry struct {
	pid, ppid int
	cwd       string
	argv      []string
}

// The shape of a token, and the names that precede one.
var (
	secretShape = regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{20,}|github_pat_\w{20,}|AKIA[0-9A-Z]{16}|` +
		`eyJ[\w-]{10,}\.|sk-[\w-]{16,}|://[^/\s:@]+:[^/\s@]+@`)
	secretName = regexp.MustCompile(`(?i)token|secret|passw|api[-_]?key|authorization|bearer|credential`)
)

// commandLine renders argv for a transcript, which keeps whatever it prints.
func commandLine(argv []string) string {
	shown := make([]string, 0, len(argv))
	redactNext := false
	for _, arg := range argv {
		named := secretName.MatchString(arg)
		switch {
		case redactNext, secretShape.MatchString(arg), named && strings.ContainsAny(arg, "= :"):
			arg, redactNext = "<redacted>", false
		case named && strings.HasPrefix(arg, "-"):
			redactNext = true
		}
		shown = append(shown, strings.Join(strings.Fields(arg), " "))
	}
	line := []rune(strings.Join(shown, " "))
	if len(line) > procCommandWide {
		return string(line[:procCommandWide]) + "..."
	}
	return string(line)
}

func isHolder(p procEntry) bool {
	return len(p.argv) > 1 && p.argv[1] == holdCommand
}

func under(dir, root string) bool {
	return root != "" && (dir == root || strings.HasPrefix(dir, root+string(filepath.Separator)))
}

// seatProcs selects what is under the caller's holder or working under its shadow,
// which catches an orphan. The caller's ancestors are the seat, so never selected.
func seatProcs(table map[int]procEntry, self int, shadow string) ([]procEntry, error) {
	holder := 0
	ancestors := map[int]bool{}
	for pid := self; pid > 1 && !ancestors[pid]; pid = table[pid].ppid {
		ancestors[pid] = true
		if isHolder(table[pid]) {
			holder = pid
			break
		}
	}
	if holder == 0 && shadow == "" {
		return nil, errors.New("no seat holder above this process and no shadow, so nothing here is known to be this seat's")
	}
	children := map[int][]int{}
	for pid, p := range table {
		children[p.ppid] = append(children[p.ppid], pid)
	}
	var queue []int
	if holder != 0 {
		queue = append(queue, children[holder]...)
	}
	for pid, p := range table {
		if under(p.cwd, shadow) {
			queue = append(queue, pid)
		}
	}
	seen := map[int]bool{}
	var own []procEntry
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		// self's own subtree is this command, gone by the time anyone reads the list.
		if seen[pid] || pid == self || pid <= 1 {
			continue
		}
		seen[pid] = true
		queue = append(queue, children[pid]...)
		// An exited process not yet reaped has no command line, and nothing to stop.
		if !ancestors[pid] && len(table[pid].argv) > 0 {
			own = append(own, table[pid])
		}
	}
	slices.SortFunc(own, func(a, b procEntry) int { return a.pid - b.pid })
	return own, nil
}

func readProcTable(root string) (map[int]procEntry, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("treehouse procs needs %s, which is Linux only: %w", root, err)
	}
	table := map[int]procEntry{}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		stat, err := os.ReadFile(filepath.Join(dir, "stat"))
		if err != nil {
			continue // it exited between the listing and the read
		}
		// The command name is parenthesised and may hold spaces, so parse after it.
		fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
		if len(fields) < 2 {
			continue
		}
		p := procEntry{pid: pid}
		p.ppid, _ = strconv.Atoi(fields[1])
		// Another user's cwd is unreadable, which only leaves that process unmatched.
		p.cwd, _ = os.Readlink(filepath.Join(dir, "cwd"))
		if raw, err := os.ReadFile(filepath.Join(dir, "cmdline")); err == nil && len(raw) > 0 {
			p.argv = strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
		}
		table[pid] = p
	}
	return table, nil
}

// stopTargets refuses the whole request when any pid is not this seat's to stop.
func stopTargets(own []procEntry, args []string) ([]int, error) {
	if len(args) == 0 {
		return nil, errors.New("name the pids to stop, as `treehouse procs` listed them")
	}
	pids := make([]int, 0, len(args))
	for _, arg := range args {
		pid, err := strconv.Atoi(arg)
		if err != nil || !slices.ContainsFunc(own, func(p procEntry) bool { return p.pid == pid }) {
			return nil, fmt.Errorf("%q is not one of this seat's processes, so nothing was stopped", arg)
		}
		pids = append(pids, pid)
	}
	return pids, nil
}

func newProcsCommand() *cli.Command {
	return &cli.Command{
		Name:      "procs",
		Usage:     "list this seat's own processes, or stop some of them",
		ArgsUsage: "[--stop <pid>...]",
		Description: "Run it from inside a seat on Linux. It lists what descends from this seat's holder\n" +
			"and what works under its shadow, and reads no environment. A process orphaned by its\n" +
			"shell that then changed directory outside the shadow is missed. `--stop` sends\n" +
			"SIGTERM to the pids you name and refuses any that are not listed.",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "stop", Usage: "send SIGTERM to the named pids"},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			table, err := readProcTable(procRoot)
			if err != nil {
				return withExit(exitMissing, err)
			}
			// /proc reports a resolved cwd, so the shadow root has to be resolved too.
			shadow := strings.TrimSpace(os.Getenv(nativeSessionRootEnv))
			if resolved, err := filepath.EvalSymlinks(shadow); err == nil {
				shadow = resolved
			}
			own, err := seatProcs(table, os.Getpid(), shadow)
			if err != nil {
				return withExit(exitUsage, err)
			}
			out := cmd.Root().Writer
			if !cmd.Bool("stop") {
				if cmd.Args().Len() > 0 {
					return withExit(exitUsage, errors.New("pids are only taken with --stop"))
				}
				for _, p := range own {
					if _, err := fmt.Fprintf(out, "%d  %s\n", p.pid, commandLine(p.argv)); err != nil {
						return err
					}
				}
				return nil
			}
			pids, err := stopTargets(own, cmd.Args().Slice())
			if err != nil {
				return withExit(exitUsage, err)
			}
			for _, pid := range pids {
				process, err := os.FindProcess(pid)
				if err == nil {
					err = process.Signal(syscall.SIGTERM)
				}
				if err != nil {
					return fmt.Errorf("stop %d: %w", pid, err)
				}
				if _, err := fmt.Fprintf(out, "sent SIGTERM to %d\n", pid); err != nil {
					return err
				}
			}
			return nil
		},
	}
}
