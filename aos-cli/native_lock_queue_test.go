package main

import (
	"errors"
	"os"
	"testing"
	"time"
)

// holdNativeLock makes a live process (this one) own the lock until release.
func holdNativeLock(t *testing.T, runtime nativeRuntime, name string) (release func()) {
	t.Helper()
	lock := nativeStatePath(runtime, name+".lock")
	if err := os.MkdirAll(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	owner := nativeLockOwner{PID: runtime.PID, ProcessStart: runtime.ProcessStart, Acquired: time.Now().UTC()}
	if err := writeNativeJSON(nativeLockOwnerPath(lock), owner); err != nil {
		t.Fatal(err)
	}
	return func() { _ = os.RemoveAll(lock) }
}

// COI-6051: a launch behind a slow holder queues until the lock frees.
func TestALaunchQueuesBehindALiveHolderUntilItFrees(t *testing.T) {
	runtime := nativeTestRuntime(t, t.TempDir())
	release := holdNativeLock(t, runtime, "startup")
	go func() {
		time.Sleep(400 * time.Millisecond)
		release()
	}()
	ran := false
	err := withNativeLock(runtime, "startup", 10*time.Second, func() error {
		ran = true
		return nil
	})
	if err != nil || !ran {
		t.Fatalf("the waiting launch ran=%v err=%v, want it to run once the lock freed", ran, err)
	}
}

func TestALaunchPastItsWaitNamesTheHolder(t *testing.T) {
	runtime := nativeTestRuntime(t, t.TempDir())
	release := holdNativeLock(t, runtime, "startup")
	defer release()
	err := withNativeLock(runtime, "startup", 300*time.Millisecond, func() error { return nil })
	var busy nativeLockBusyError
	if !errors.As(err, &busy) {
		t.Fatalf("err = %v, want the lock-busy error", err)
	}
}
