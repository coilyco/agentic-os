package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	idleLockEnv = "ATERM_IDLE_LOCK"
	// loopbackUnlockEnv is the environment spelling of --loopback-unlock.
	loopbackUnlockEnv = "ATERM_LOOPBACK_UNLOCK"
	// idleLockDefault is Jev's pick for how long a remote device's unlock lasts with no
	// action from its person (COI-5407).
	idleLockDefault = "15m"
	// lockedFrame tells a device its unlock ended, just before its connection closes.
	lockedFrame = "locked"
	// reasonIdle and reasonLockButton say why: no action for the limit, or the Lock button.
	reasonIdle       = "idle"
	reasonLockButton = "locked"
)

// parseIdleLock reads --idle-lock: off, 0 or a duration.
func parseIdleLock(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if strings.EqualFold(value, "off") || value == "0" {
		return 0, nil
	}
	limit, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("--idle-lock is off, 0 or a duration: %w", err)
	}
	if limit < 0 {
		return 0, errors.New("--idle-lock cannot be negative")
	}
	return limit, nil
}

// userFrame is false for the frames a client sends without its person doing anything.
func userFrame(frameType string) bool {
	return frameType != "ping" && frameType != "conn_log" && frameType != "hello"
}

// watchUnlock starts the idle clock for a remote device the frame just handled unlocked.
// It runs on cl's read loop, which is the only writer of cl.idleWatched.
func (d *daemon) watchUnlock(cl *client) {
	if d.idleLimit <= 0 || cl.idleWatched || !cl.remote || !d.users.Unlocked(cl) {
		return
	}
	cl.idleWatched = true
	cl.lastUser.Store(time.Now().UnixNano())
	d.mu.Lock()
	d.idleClients[cl] = struct{}{}
	d.mu.Unlock()
}

// sweepIdle ends the unlock of each watched device with no action for the limit.
func (d *daemon) sweepIdle(now time.Time) {
	if d.idleLimit <= 0 {
		return
	}
	var due []*client
	d.mu.Lock()
	for cl := range d.idleClients {
		if now.Sub(time.Unix(0, cl.lastUser.Load())) >= d.idleLimit {
			due = append(due, cl)
			delete(d.idleClients, cl)
		}
	}
	d.mu.Unlock()
	for _, cl := range due {
		d.logf("a remote device's unlock ended after %s with no action", d.idleLimit)
		d.endUnlock(cl, reasonIdle, "")
	}
}

// watchIdleLimit sweeps until done closes, often enough that a device is held no more
// than a quarter past the limit.
func (d *daemon) watchIdleLimit(done <-chan struct{}) {
	defer d.guard("idle watcher")
	every := min(max(d.idleLimit/4, time.Millisecond), 30*time.Second)
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			d.sweepIdle(time.Now())
		}
	}
}

// endUnlock revokes a remote device's proof, tells it why, and closes its connection,
// which drops every subscription without touching its read loop from another goroutine.
func (d *daemon) endUnlock(cl *client, reason, id string) {
	d.users.EndUnlock(cl)
	_ = cl.c.write(frame{Type: lockedFrame, ID: id, Reason: reason})
	cl.c.closeFor("its unlock ended: " + reason)
}

// lockFrame is the Lock button: a remote device ends its own unlock.
func (d *daemon) lockFrame(cl *client, message frame) error {
	if !cl.remote {
		return withExit(exitUsage, errors.New("only a remote device has a lock"))
	}
	d.mu.Lock()
	delete(d.idleClients, cl)
	d.mu.Unlock()
	d.endUnlock(cl, reasonLockButton, message.ID)
	return nil
}
