package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// identityPoll is how often a daemon that lost the identity lock asks again.
var identityPoll = 5 * time.Second

// holdIdentity takes the one broker dial of this key directory, since two dials of one
// identity displace each other (COI-6015). A lock the disk cannot give is no refusal.
func (d *daemon) holdIdentity(ctx context.Context, dir string) bool {
	if d.identityLock.Load() != nil {
		return true
	}
	f, err := os.OpenFile(filepath.Join(dir, "daemon.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return !errors.Is(err, syscall.EWOULDBLOCK)
	}
	d.identityLock.Store(f)
	go func() {
		<-ctx.Done()
		d.identityLock.Store(nil)
		_ = f.Close()
	}()
	return true
}

// waitForIdentity retries until the holder exits, so a stray that started first yields.
func (d *daemon) waitForIdentity(ctx context.Context, o treehouseOptions) {
	tick := time.NewTicker(identityPoll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if d.holdIdentity(ctx, o.Dir) {
				d.logf("the Treehouse identity in %s is free, dialing the broker", o.Dir)
				d.startTreehouse(ctx, o)
				return
			}
		}
	}
}
