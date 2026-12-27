//go:build !darwin && !linux

package main

import (
	"errors"
	"net"
)

// peerPID has no reading here, so every peer counts as inside a session.
func peerPID(net.Conn) (int, error) {
	return 0, errors.New("peer credentials are not read on this platform")
}

// peerUID is not read here, since --seat-user is Linux only.
func peerUID(net.Conn) (uint32, bool) { return 0, false }
