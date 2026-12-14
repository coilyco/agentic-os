package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

// roleProfile is who has one role's Playwright profile right now.
type roleProfile struct {
	role string
	// why is set when the role has no profile to hold.
	why string
	// pid is the browser holding the profile, 0 when it is free.
	pid   int
	since time.Time
	// session is the seat that browser belongs to, empty when no live seat does.
	session  string
	streamed bool
}

// playwrightRoles is every role with a config in the config directory.
func playwrightRoles() []string {
	var roles []string
	for _, pattern := range playwrightConfigNames {
		prefix, suffix, _ := strings.Cut(pattern, "%s")
		matches, _ := filepath.Glob(filepath.Join(playwrightConfigDir(), prefix+"*"+suffix))
		for _, match := range matches {
			roles = append(roles, strings.TrimSuffix(strings.TrimPrefix(filepath.Base(match), prefix), suffix))
		}
	}
	slices.Sort(roles)
	return slices.Compact(roles)
}

// readBrowserRecords is the daemon's streamed browsers, which run under the
// daemon rather than under their seat.
func readBrowserRecords(dir string) []browserRecord {
	paths, _ := filepath.Glob(filepath.Join(dir, pidsDirName, "*.json"))
	var records []browserRecord
	for _, path := range paths {
		var record browserRecord
		if raw, err := os.ReadFile(path); err == nil && json.Unmarshal(raw, &record) == nil {
			records = append(records, record)
		}
	}
	return records
}

// seatAbove is the live seat whose process tree holds pid.
func seatAbove(pid int, sessions []sessionView, processes []processEntry) string {
	seats, parents := map[int]string{}, map[int]int{}
	for _, view := range sessions {
		seats[view.PID] = view.Name
	}
	for _, entry := range processes {
		parents[entry.PID] = entry.PPID
	}
	seen := map[int]bool{}
	for ; pid > 1 && !seen[pid]; pid = parents[pid] {
		if name := seats[pid]; name != "" {
			return name
		}
		seen[pid] = true
	}
	return ""
}

func roleProfiles(roles []string, sessions []sessionView, processes []processEntry, records []browserRecord) []roleProfile {
	held := make([]roleProfile, 0, len(roles))
	for _, role := range roles {
		dir, why := rolePlaywrightDir(role)
		if dir == "" {
			held = append(held, roleProfile{role: role, why: why})
			continue
		}
		held = append(held, seatHoldingProfile(role, dir, sessions, processes, records))
		// Further seats of a role get `<dir>-slotN`, listed only while held.
		slots, _ := filepath.Glob(dir + "-slot*")
		for _, slot := range slots {
			profile := seatHoldingProfile(role+strings.TrimPrefix(slot, dir), slot, sessions, processes, records)
			if profile.pid != 0 {
				held = append(held, profile)
			}
		}
	}
	return held
}

// seatHoldingProfile is who has the profile in dir right now.
func seatHoldingProfile(label, dir string, sessions []sessionView, processes []processEntry, records []browserRecord) roleProfile {
	profile := roleProfile{role: label, pid: profileLockPID(dir)}
	if profile.pid == 0 {
		return profile
	}
	if info, err := os.Lstat(filepath.Join(dir, "SingletonLock")); err == nil {
		profile.since = info.ModTime()
	}
	for _, record := range records {
		if record.PID == profile.pid && record.Profile == dir {
			profile.session, profile.streamed = record.Session, true
		}
	}
	if !profile.streamed {
		profile.session = seatAbove(profile.pid, sessions, processes)
	}
	return profile
}

func writeRoleProfiles(w io.Writer, profiles []roleProfile, sessions []sessionView, now time.Time) error {
	if len(profiles) == 0 {
		_, err := fmt.Fprintf(w, "no Playwright config in %s\n", playwrightConfigDir())
		return err
	}
	for _, profile := range profiles {
		line := "free"
		switch {
		case profile.why != "":
			line = profile.why
		case profile.pid != 0:
			by := "no live seat on this host"
			if profile.session != "" {
				by = profile.session
				for _, view := range sessions {
					if view.Name == profile.session && view.State != "" {
						by += " (" + agentStateWord(view) + ")"
					}
				}
			}
			line = fmt.Sprintf("held since %s (%s) by %s, pid %d",
				profile.since.UTC().Format("15:04Z"), now.Sub(profile.since).Round(time.Second), by, profile.pid)
			if profile.streamed {
				line += ", the streamed browser"
			}
		}
		if _, err := fmt.Fprintf(w, "%-18s %s\n", profile.role, line); err != nil {
			return err
		}
	}
	return nil
}

func newBrowserCommand() *cli.Command {
	return &cli.Command{
		Name:  "browser",
		Usage: "the seats' browsers",
		Commands: []*cli.Command{{
			Name:      "holders",
			Usage:     "say which seat holds each role's Playwright profile, since when, and whether it is idle",
			ArgsUsage: "[role...]",
			Action: func(_ context.Context, cmd *cli.Command) error {
				roles := cmd.Args().Slice()
				if len(roles) == 0 {
					roles = playwrightRoles()
				}
				sessions, _, err := listLive()
				if err != nil {
					return err
				}
				processes, err := listProcesses()
				if err != nil {
					return fmt.Errorf("list processes: %w", err)
				}
				records := readBrowserRecords(filepath.Join(filepath.Dir(daemonSocket()), "browser"))
				return writeRoleProfiles(cmd.Root().Writer,
					roleProfiles(roles, sessions, processes, records), sessions, time.Now())
			},
		}},
	}
}
