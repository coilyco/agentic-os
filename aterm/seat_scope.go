package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A host opts in by naming a systemd user slice, and each seat's holder then runs in its
// own scope below it (COI-4388). Unset, every seat starts as before.
const (
	seatSliceEnv     = "TREEHOUSE_SEAT_SLICE"
	seatCPUWeightEnv = "TREEHOUSE_SEAT_CPU_WEIGHT"
	seatProbeWait    = 10 * time.Second
)

var seatUnitUnsafe = regexp.MustCompile(`[^A-Za-z0-9:_.-]`)

// seatScopeArgv is the systemd-run prefix that puts a command in its own scope, nil when
// this host does not scope seats. An unreadable weight is left to the slice's own.
func seatScopeArgv(goos, slice, weight, holdName string) []string {
	if goos != "linux" || strings.TrimSpace(slice) == "" {
		return nil
	}
	argv := []string{
		"systemd-run", "--user", "--scope", "--quiet", "--collect",
		"--unit=treehouse-seat-" + seatUnitUnsafe.ReplaceAllString(holdName, "_"),
		"--slice=" + strings.TrimSpace(slice),
	}
	if value, err := strconv.Atoi(strings.TrimSpace(weight)); err == nil && value >= 1 && value <= 10000 {
		argv = append(argv, "-p", "CPUWeight="+strconv.Itoa(value))
	}
	return append(argv, "--")
}

var (
	seatScopeProbe     sync.Once
	seatScopeProbeable bool
)

// seatScopeUsable asks the user manager once whether a scope can start here. A host that
// opted in but cannot, with no user bus or no systemd-run, falls back to the plain spawn.
func seatScopeUsable(slice string) bool {
	seatScopeProbe.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), seatProbeWait)
		defer cancel()
		out, err := exec.CommandContext(ctx, "systemd-run", "--user", "--scope", "--quiet", "--collect",
			"--slice="+slice, "--", "true").CombinedOutput()
		seatScopeProbeable = err == nil
		if err != nil {
			fmt.Fprintf(os.Stderr, "treehouse: %s is set but a seat scope cannot start, so seats start unscoped: %v: %s\n",
				seatSliceEnv, err, strings.TrimSpace(string(out)))
		}
	})
	return seatScopeProbeable
}

// holderCommand is the program and arguments that start one seat's holder.
func holderCommand(self, socket, goos, slice, weight string, usable func(string) bool) (string, []string) {
	plain := []string{holdCommand, "--socket", socket}
	base := strings.TrimSuffix(filepath.Base(socket), ".sock")
	scoped := seatScopeArgv(goos, slice, weight, base)
	if scoped == nil || !usable(strings.TrimSpace(slice)) {
		return self, plain
	}
	return scoped[0], append(append(scoped[1:], self), plain...)
}
