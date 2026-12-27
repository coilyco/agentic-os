package main

import (
	"errors"
	"net"

	"golang.org/x/sys/unix"
)

// peerPID is the process on the other end of a local socket, which the kernel
// reports and the peer cannot choose.
func peerPID(raw net.Conn) (int, error) {
	pid, _, err := peerCredentials(raw)
	return pid, err
}

// peerUID is the user on the other end, known only when the kernel reported it.
func peerUID(raw net.Conn) (uint32, bool) {
	_, uid, err := peerCredentials(raw)
	return uid, err == nil
}

func peerCredentials(raw net.Conn) (int, uint32, error) {
	unixConn, ok := raw.(*net.UnixConn)
	if !ok {
		return 0, 0, errors.New("not a unix socket")
	}
	control, err := unixConn.SyscallConn()
	if err != nil {
		return 0, 0, err
	}
	pid, uid, readErr := 0, uint32(0), error(nil)
	if err := control.Control(func(fd uintptr) {
		credentials, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if err != nil {
			readErr = err
			return
		}
		pid, uid = int(credentials.Pid), credentials.Uid
	}); err != nil {
		return 0, 0, err
	}
	return pid, uid, readErr
}
