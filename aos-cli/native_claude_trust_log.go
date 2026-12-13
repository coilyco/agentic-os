package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// nativeTrustPlan is what the launcher seeded for a Claude seat, kept so it can check the
// seed again just before it hands off, and so the launch leaves a record.
type nativeTrustPlan struct {
	Config   string
	Paths    []string
	External bool
}

// nativeLogLimit bounds a launcher log. Past it a fresh file replaces it.
const nativeLogLimit = 256 << 10

// openNativeLog opens a launcher log for appending, rotating a full one aside.
func openNativeLog(path string) (*os.File, error) {
	if info, err := os.Stat(path); err == nil && info.Size() > nativeLogLimit {
		_ = os.Rename(path, path+".1")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
}

// logNativeClaudeTrust appends what was seeded and whether it held to claude-trust.log,
// so a dialog that still shows has a record to read (COI-3343).
func logNativeClaudeTrust(runtime nativeRuntime, stage string, plan nativeTrustPlan, result nativeSeedResult, err error) {
	file, openErr := openNativeLog(nativeStatePath(runtime, "claude-trust.log"))
	if openErr != nil {
		return
	}
	defer file.Close()
	failure := "-"
	if err != nil {
		failure = strings.ReplaceAll(err.Error(), "\n", " ")
	}
	fmt.Fprintf(file, "%s %s external=%t wrote=%t repairs=%d clean=%t paths=%s err=%s\n",
		runtime.Now.UTC().Format(time.RFC3339), stage, plan.External, result.Wrote, result.Repairs, result.Clean,
		strings.Join(plan.Paths, ","), failure)
}

// nativeTrustRecheckChecks is the one short read-back made just before the hand-off.
var nativeTrustRecheckChecks = []time.Duration{150 * time.Millisecond}

// recheckNativeClaudeTrust reads the seed back once more right before the exec, since the
// work between staging and the hand-off takes seconds. It never blocks a launch.
func recheckNativeClaudeTrust(runtime nativeRuntime, plan nativeTrustPlan) {
	if plan.Config == "" {
		return
	}
	result, err := ensureNativeClaudeTrust(plan.Config, plan.Paths, plan.External, nativeTrustRecheckChecks)
	logNativeClaudeTrust(runtime, "pre-exec", plan, result, err)
}

// The guard outlives the exec, because claude reads the seed after it starts and another
// claude's stale write can erase it in between. A var, for tests.
var (
	nativeTrustGuardWindow = 20 * time.Second
	nativeTrustGuardEvery  = 100 * time.Millisecond
)

// guardNativeClaudeTrust rewrites an erased seed until the window ends, counting repairs.
func guardNativeClaudeTrust(plan nativeTrustPlan, window, every time.Duration) (int, error) {
	repairs := 0
	for deadline := time.Now().Add(window); time.Now().Before(deadline); time.Sleep(every) {
		repaired, err := seedNativeClaudeTrustChanged(plan.Config, plan.Paths, plan.External)
		if err != nil {
			return repairs, err
		}
		if repaired {
			repairs++
		}
	}
	return repairs, nil
}

// startDetachedNative runs this binary as a process that survives the exec. A failure
// to start it costs nothing the launch needed.
func startDetachedNative(directory string, args ...string) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	guard := exec.Command(self, args...)
	guard.Dir = directory
	detachNativeProcess(guard)
	if guard.Start() == nil {
		_ = guard.Process.Release()
	}
}

// startNativeTrustGuard detaches the guard that keeps the seed in place.
func startNativeTrustGuard(plan nativeTrustPlan) {
	if plan.Config == "" {
		return
	}
	args := []string{"_native-shadow", "--trust-guard", plan.Config, "--trust-paths", strings.Join(plan.Paths, "\n")}
	if plan.External {
		args = append(args, "--trust-external")
	}
	startDetachedNative("", args...)
}

// runNativeTrustGuard is the detached guard, which leaves its record in the trust log.
func runNativeTrustGuard(runtime nativeRuntime, plan nativeTrustPlan) error {
	repairs, err := guardNativeClaudeTrust(plan, nativeTrustGuardWindow, nativeTrustGuardEvery)
	logNativeClaudeTrust(runtime, "guard", plan, nativeSeedResult{Repairs: repairs, Clean: err == nil}, err)
	return err
}
