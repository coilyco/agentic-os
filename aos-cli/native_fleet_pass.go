package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// nativeFleetPassLock is held for the whole pass, so launches that find a pass
// running start nothing. The startup lock is not, since a launch waits on that.
const nativeFleetPassLock = "fleet-pass"

// startNativeFleetPass detaches the daily pass after the startup lock is released,
// ahead of the launch credentials like the build guard. docs/native-agent-workspaces.md
func startNativeFleetPass(workspace nativeLaunchWorkspace) {
	if workspace.FleetPassDue {
		spawnNativeFleetPass()
	}
}

// spawnNativeFleetPass re-executes this binary, so the test suite replaces it:
// a test binary handed these arguments would run the whole suite again.
var spawnNativeFleetPass = func() {
	startDetachedNative("", "_native-shadow", "--fleet-pass")
}

// runNativeFleetPassDetached is the detached pass. It leaves its report in
// fleet-pass.log, since nothing reads its terminal.
func runNativeFleetPassDetached(runtime nativeRuntime) error {
	file, err := openNativeLog(nativeStatePath(runtime, "fleet-pass.log"))
	if err != nil {
		return err
	}
	defer file.Close()
	runtime.Stderr = file
	runtime.Progress = newNativeProgress(io.Discard, nil)
	fmt.Fprintf(file, "%s fleet pass start pid %d\n", time.Now().UTC().Format(time.RFC3339), runtime.PID)
	err = runNativeFleetPass(runtime)
	if err != nil {
		fmt.Fprintf(file, "%s fleet pass failed: %v\n", time.Now().UTC().Format(time.RFC3339), err)
	}
	return err
}

// runNativeFleetPass runs the pass when due and alone. The startup lock covers
// only the snapshot, never the fetches. docs/native-agent-workspaces.md
func runNativeFleetPass(runtime nativeRuntime) error {
	err := withNativeLock(runtime, nativeFleetPassLock, 0, func() error {
		if due, _ := nativeSweepDue(runtime); !due {
			return nil
		}
		var live nativeLiveWorktrees
		var projection nativeProjection
		if err := os.MkdirAll(runtime.StateRoot, 0o700); err != nil {
			return fmt.Errorf("create native state root: %w", err)
		}
		if err := withNativeStartupLock(runtime, func() error {
			var err error
			if live, err = cleanDeadNativeSessions(runtime); err != nil {
				return err
			}
			projection, err = resolveExpectedRepositories(runtime)
			return err
		}); err != nil {
			return err
		}
		_, state := nativeSweepDue(runtime)
		return runNativeWorkspaceSweep(
			runtime, projection.Resident, projection.Expected, live, state)
	})
	var busy nativeLockBusyError
	if errors.As(err, &busy) {
		return nil
	}
	return err
}
