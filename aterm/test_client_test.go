package main

import (
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// drainedConn reads a test client's socket as bytes arrive, as an attached window does:
// .agents/skills/tooling-aterm-client/references/go-test-waits.md
func drainedConn(raw net.Conn) net.Conn {
	out, in := net.Pipe()
	var mu sync.Mutex
	arrived := sync.NewCond(&mu)
	var backlog [][]byte
	over := false
	go func() {
		for {
			chunk := make([]byte, 32<<10)
			n, err := raw.Read(chunk)
			mu.Lock()
			if n > 0 {
				backlog = append(backlog, chunk[:n])
			}
			over = err != nil
			arrived.Signal()
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	go func() {
		defer in.Close()
		for {
			mu.Lock()
			for len(backlog) == 0 && !over {
				arrived.Wait()
			}
			if len(backlog) == 0 {
				mu.Unlock()
				return
			}
			chunk := backlog[0]
			backlog = backlog[1:]
			mu.Unlock()
			if _, err := in.Write(chunk); err != nil {
				return
			}
		}
	}()
	return &clientConn{Conn: raw, out: out}
}

// clientConn writes to the socket and reads what was read ahead of it.
type clientConn struct {
	net.Conn
	out net.Conn
}

func (c *clientConn) Read(p []byte) (int, error) { return c.out.Read(p) }

func (c *clientConn) SetReadDeadline(at time.Time) error { return c.out.SetReadDeadline(at) }

func (c *clientConn) Close() error {
	_ = c.out.Close()
	return c.Conn.Close()
}

// Both waits this guards are 5s: a terminal query before a fake seat starts, and a
// daemon write to a spawner that never reads.
func TestAFakeSeatPaintsItsPromptAtOnceWhileItsSpawnerIsUnread(t *testing.T) {
	started := time.Now()
	fakeOpencodeSeat(t, 0)
	waitFor(t, "the fake seat to paint its whole screen", 3*time.Second-time.Since(started), func() bool {
		return strings.Contains(seatScreen(t), "Ask anything")
	})
}
