package main

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strings"
)

// personalHost is a host Kai sits at, where Touch ID replaces the process walk as the
// gate on mint and revoke. A server keeps the walk until COI-4016.
func (u *localUsers) personalHost() bool {
	return u.host.kind != nil && u.host.kind() == hostPersonal
}

// provePresence raises Touch ID naming the change and who asked, and refuses on anything
// but a pass. The daemon raises it, never the caller, so a caller cannot report a pass.
func (u *localUsers) provePresence(cl *client, kind string) error {
	what := "mint a code that lets a new device type into treehouse seats"
	switch kind {
	case "passkey_revoke":
		what = "forget every passkey and device key"
	case "passkey_revoke_one":
		what = "forget one passkey or device key"
	}
	who := "an unnamed process"
	if u.host.callers != nil {
		who = u.host.callers(cl.pids)
	}
	reason := fmt.Sprintf("%s on %s, asked by %s", what, cmp.Or(u.name, hostName()), who)
	if err := u.presence(reason); err != nil {
		u.host.logf("Touch ID did not pass for %s asked by %s, so nothing changed: %v", kind, who, err)
		return withReason(reasonPresenceRefused, fmt.Errorf("this is a personal host, so this needs Touch ID here, which did not pass: %w", err))
	}
	u.host.logf("Touch ID passed for %s asked by %s", kind, who)
	return nil
}

// callerNames names a connection's processes by executable and pid. The arguments stay
// out, since a command line can carry a secret and the prompt is on screen.
func (d *daemon) callerNames(pids []int) string {
	if len(pids) == 0 {
		return "an unnamed process"
	}
	commands := map[int]string{}
	if entries, err := d.processes(); err == nil {
		for _, entry := range entries {
			if fields := strings.Fields(entry.Command); len(fields) > 0 {
				commands[entry.PID] = filepath.Base(fields[0])
			}
		}
	}
	names := make([]string, 0, len(pids))
	for _, pid := range pids {
		names = append(names, fmt.Sprintf("%s (pid %d)", cmp.Or(commands[pid], "a process"), pid))
	}
	return strings.Join(names, ", ")
}
