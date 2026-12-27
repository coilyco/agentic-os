package main

import (
	"context"
	"fmt"
	"os/exec"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"time"
)

// seatUser is the uid and gid a daemon runs every seat as, so a seat cannot read the
// daemon's own files, its key included (COI-4038). Linux only, see seat_user_linux.go.
type seatUser struct{ uid, gid uint32 }

// parseSeatUser reads "uid:gid", and returns nil for empty text. Root is refused, since
// a seat that is root reads everything the split is there to hide.
func parseSeatUser(text string) (*seatUser, error) {
	if text == "" {
		return nil, nil
	}
	uidText, gidText, ok := strings.Cut(text, ":")
	if !ok {
		return nil, fmt.Errorf("seat user %q is not uid:gid", text)
	}
	uid, uidErr := strconv.ParseUint(uidText, 10, 32)
	gid, gidErr := strconv.ParseUint(gidText, 10, 32)
	if uidErr != nil || gidErr != nil {
		return nil, fmt.Errorf("seat user %q is not numeric uid:gid", text)
	}
	if uid == 0 || gid == 0 {
		return nil, fmt.Errorf("seat user %q is root, which reads what the split hides", text)
	}
	return &seatUser{uid: uint32(uid), gid: uint32(gid)}, nil
}

func (s *seatUser) String() string { return fmt.Sprintf("%d:%d", s.uid, s.gid) }

// env gives a seat its own HOME, USER and LOGNAME in place of the daemon's.
func (s *seatUser) env(env []string) []string {
	name, home := strconv.FormatUint(uint64(s.uid), 10), "/"
	if found, err := user.LookupId(name); err == nil {
		name, home = found.Username, found.HomeDir
	}
	kept := slices.DeleteFunc(slices.Clone(env), func(entry string) bool {
		return strings.HasPrefix(entry, "HOME=") || strings.HasPrefix(entry, "USER=") || strings.HasPrefix(entry, "LOGNAME=")
	})
	return append(kept, "HOME="+home, "USER="+name, "LOGNAME="+name)
}

// proof runs one command as the seat user and logs each line it prints, so the
// operator can see what a seat sees. It runs once, at daemon start.
func (s *seatUser) proof(command string, logf func(string, ...any)) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	run := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	run.Dir = "/"
	run.Env = s.env([]string{"PATH=/usr/local/bin:/usr/bin:/bin"})
	run.SysProcAttr = s.attr(nil)
	out, err := run.CombinedOutput()
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		logf("seat proof as %s: %s", s, line)
	}
	if err != nil {
		logf("seat proof as %s failed: %v", s, err)
	}
}
