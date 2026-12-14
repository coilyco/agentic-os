package main

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

//go:noinline
func growStack(frames int) byte {
	var pad [256]byte
	pad[frames%len(pad)] = byte(frames)
	if frames == 0 {
		return pad[0]
	}
	return growStack(frames-1) + pad[(frames+1)%len(pad)]
}

// creack/pty v1.1.24 lost the slave number when GC shrank the stack mid-call, and
// opened /dev/pts/0, another seat's terminal. A spawn then failed EPERM (COI-4847).
func TestPTYOpenNamesItsOwnSlaveWhileGCShrinksStacks(t *testing.T) {
	// Holds the lowest free index, so a lost number cannot happen to be right.
	first, firstSlave, err := pty.Open()
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer first.Close()
	defer firstSlave.Close()

	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
				runtime.GC()
			}
		}
	}()
	defer func() { close(stop); <-stopped }()

	open := func() error {
		master, slave, err := pty.Open()
		if err != nil {
			return err
		}
		defer master.Close()
		defer slave.Close()
		conn, err := master.SyscallConn()
		if err != nil {
			return err
		}
		var number uint32
		var ioctlErr error
		if err := conn.Control(func(fd uintptr) { number, ioctlErr = unix.IoctlGetUint32(int(fd), unix.TIOCGPTN) }); err != nil || ioctlErr != nil {
			return fmt.Errorf("read the pty number: %v, %v", err, ioctlErr)
		}
		if want := fmt.Sprintf("/dev/pts/%d", number); slave.Name() != want {
			return fmt.Errorf("opened %s for the master of %s", slave.Name(), want)
		}
		return nil
	}
	// v1.1.24 failed within about 100 opens.
	for round := 0; round < 50; round++ {
		done := make(chan error, 1)
		go func() {
			var err error
			for i := 0; i < 20 && err == nil; i++ {
				growStack(100) // leaves a large, mostly unused stack for GC to shrink
				err = open()
			}
			done <- err
		}()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}
