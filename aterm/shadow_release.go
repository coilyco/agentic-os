package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// shadowReleaseCeiling bounds one aos call, which may wait on the native startup lock.
const shadowReleaseCeiling = 10 * time.Minute

// shadowReleaser has aos collect an ended session's native shadow, one call at a time.
// aos keeps dirty or unpushed worktrees, so close never costs work (COI-3427).
func shadowReleaser(logf func(string, ...any)) func(pid int) {
	var one sync.Mutex
	return func(pid int) {
		go func() {
			one.Lock()
			defer one.Unlock()
			binary := findAOS()
			if binary == "" {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), shadowReleaseCeiling)
			defer cancel()
			out, err := exec.CommandContext(ctx, binary, "_native-shadow", "--finished", strconv.Itoa(pid)).CombinedOutput()
			text := strings.TrimSpace(string(out))
			if err != nil || !strings.HasPrefix(text, "0 dead") {
				logf("shadow of pid %d: %s (%v)", pid, text, err)
			}
		}()
	}
}

const (
	snapshotEveryEnv = "ATERM_SNAPSHOT_EVERY"
	// defaultSnapshotEvery bounds the uncommitted work a host restart costs a seat.
	defaultSnapshotEvery = 5 * time.Minute
	snapshotCeiling      = 10 * time.Minute
	// recoveryCeiling bounds the report a resumed seat's spawn waits for.
	recoveryCeiling = 20 * time.Second
)

// snapshotEvery reads ATERM_SNAPSHOT_EVERY, a duration, where 0 turns snapshots off.
func snapshotEvery(logf func(string, ...any)) time.Duration {
	value := strings.TrimSpace(os.Getenv(snapshotEveryEnv))
	if value == "" {
		return defaultSnapshotEvery
	}
	every, err := time.ParseDuration(value)
	if err != nil || every < 0 {
		logf("%s=%q is not a duration, so snapshots run every %s", snapshotEveryEnv, value, defaultSnapshotEvery)
		return defaultSnapshotEvery
	}
	return every
}

// watchShadows has aos save the live shadows' uncommitted work while any seat runs.
func (d *daemon) watchShadows(done <-chan struct{}, every time.Duration, snapshot func() error) {
	if every <= 0 {
		return
	}
	defer d.guard("shadow snapshots")
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if len(d.liveStarts()) == 0 {
				continue
			}
			if err := snapshot(); err != nil {
				d.logf("shadow snapshot: %v", err)
			}
		}
	}
}

// runAOS runs one native-shadow verb from the canonical environment and returns stdout.
func runAOS(ceiling time.Duration, args ...string) (string, error) {
	binary := findAOS()
	if binary == "" {
		return "", errors.New("no aos binary on this host")
	}
	ctx, cancel := context.WithTimeout(context.Background(), ceiling)
	defer cancel()
	command := exec.CommandContext(ctx, binary, append([]string{"_native-shadow"}, args...)...)
	if environ := canonicalEnviron(os.Environ(), readCanonicalLaunch()); environ != nil {
		command.Env = environ
	}
	var stdout, stderr strings.Builder
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("aos _native-shadow %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func shadowSnapshot() error {
	_, err := runAOS(snapshotCeiling, "--snapshot")
	return err
}

func shadowRecovery(old, successor, harness string) (string, error) {
	return runAOS(recoveryCeiling, "--recovery", old, "--successor", successor, "--harness", harness)
}

// findAOS is the aos binary, looked up on PATH and then where the installs put it, since
// a daemon started by a service manager has a thin PATH.
func findAOS() string {
	if path, err := exec.LookPath("aos"); err == nil {
		return path
	}
	for _, candidate := range []string{
		filepath.Join(realHome(), ".local", "bin", "aos"),
		"/opt/homebrew/bin/aos",
		"/usr/local/bin/aos",
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
