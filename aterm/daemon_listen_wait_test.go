//go:build unix

package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// COI-5546: a socket bound and not yet listening has its file and refuses a dial.
func TestAwaitListeningOutlastsABoundSocket(t *testing.T) {
	// Short, because a unix socket path has a length limit.
	dir, err := os.MkdirTemp("/tmp", "aterm-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "d.sock")
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Close(fd) })
	if err := syscall.Bind(fd, &syscall.SockaddrUnix{Name: socket}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(socket); err != nil {
		t.Fatalf("bind left no socket file: %v", err)
	}
	if err := awaitListening(socket, 100*time.Millisecond); !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatalf("a bound socket read as %v, not refused", err)
	}
	if err := syscall.Listen(fd, 1); err != nil {
		t.Fatal(err)
	}
	if err := awaitListening(socket, time.Second); err != nil {
		t.Fatalf("a listening socket read as %v", err)
	}
}
