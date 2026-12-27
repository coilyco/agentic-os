//go:build !linux

package main

import (
	"errors"
	"syscall"
)

func (s *seatUser) attr(base *syscall.SysProcAttr) *syscall.SysProcAttr { return base }

func seatUserSupported() error {
	return errors.New("--seat-user is Linux only")
}
