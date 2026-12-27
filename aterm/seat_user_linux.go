package main

import (
	"errors"
	"os"
	"syscall"
)

// attr is base with the seat's uid and gid set. Groups holds only the gid, so a seat
// keeps none of the daemon's supplementary groups.
func (s *seatUser) attr(base *syscall.SysProcAttr) *syscall.SysProcAttr {
	attr := &syscall.SysProcAttr{}
	if base != nil {
		*attr = *base
	}
	attr.Credential = &syscall.Credential{Uid: s.uid, Gid: s.gid, Groups: []uint32{s.gid}}
	return attr
}

// seatUserSupported is nil when this process may start a process as another uid.
func seatUserSupported() error {
	if os.Geteuid() != 0 {
		return errors.New("--seat-user needs the daemon to run as root, to start seats as another uid")
	}
	return nil
}
