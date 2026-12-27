package main

import (
	"fmt"
	"os"
	"syscall"
)

// ensureSeatSocketDir is ensureSocketDir for a daemon whose seats connect as another
// uid: this user owns it and the seat's group may enter (0750), nobody else.
func ensureSeatSocketDir(dir string, seat *seatUser) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || (ok && int(stat.Uid) != os.Getuid()) {
		return fmt.Errorf("%s is not a directory this user owns", dir)
	}
	if err := os.Chown(dir, -1, int(seat.gid)); err != nil {
		return err
	}
	return os.Chmod(dir, 0o750)
}

// shareSocket lets the seat's group connect to the daemon socket, and no one else.
func shareSocket(socket string, seat *seatUser) error {
	if err := os.Chown(socket, -1, int(seat.gid)); err != nil {
		return err
	}
	return os.Chmod(socket, 0o660)
}
