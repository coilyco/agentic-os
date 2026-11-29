package main

import (
	"context"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type lineCapture struct {
	mu    sync.Mutex
	lines []string
}

func (c *lineCapture) logf(format string, args ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, fmt.Sprintf(format, args...))
}

func (c *lineCapture) with(prefix string) (out []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, line := range c.lines {
		if strings.HasPrefix(line, prefix) {
			out = append(out, line)
		}
	}
	return out
}

// waitFor polls until a line with prefix is logged, since the close line comes after
// the client's side of the socket is already gone.
func (c *lineCapture) waitFor(t *testing.T, prefix string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if lines := c.with(prefix); len(lines) > 0 {
			return lines[0]
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %q line logged", prefix)
	return ""
}

func closeLogDaemon(t *testing.T) (*lineCapture, string) {
	t.Helper()
	logs := &lineCapture{}
	d := newDaemon(logs.logf)
	d.holdDir = testHoldDir(t)
	server := httptest.NewServer(d.websocketHandler())
	t.Cleanup(server.Close)
	return logs, "ws" + strings.TrimPrefix(server.URL, "http")
}

func helloAs(t *testing.T, address, socket string) wsClient {
	t.Helper()
	ws, _, err := dialWS(t, address, "http://localhost:5173")
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	client := wsClient{t, ws}
	client.send(frame{Type: "hello", Format: daemonFormat, Socket: socket})
	welcome := client.next("welcome", nil)
	found := false
	for _, feature := range welcome.Features {
		found = found || feature == connLogFeature
	}
	if !found {
		t.Fatalf("the welcome must list %s, got %v", connLogFeature, welcome.Features)
	}
	return client
}

func TestAClientCloseIsLoggedWithItsCodeSocketAndDevice(t *testing.T) {
	logs, address := closeLogDaemon(t)
	client := helloAs(t, address, "main")
	_ = client.ws.Close(websocket.StatusGoingAway, "page hidden")
	line := logs.waitFor(t, "websocket closed:")
	for _, want := range []string{"socket=main", "device=this-host", "closer=client", "code=1001", `reason="page hidden"`, "lived="} {
		if !strings.Contains(line, want) {
			t.Fatalf("close line %q lacks %q", line, want)
		}
	}
}

func TestASocketDroppedWithNoCloseFrameIsTheNetworks(t *testing.T) {
	logs, address := closeLogDaemon(t)
	client := helloAs(t, address, "probe")
	_ = client.ws.CloseNow()
	line := logs.waitFor(t, "websocket closed:")
	if !strings.Contains(line, "socket=probe") || !strings.Contains(line, "closer=network") {
		t.Fatalf("a drop with no close frame is the network's, got %q", line)
	}
}

func TestAClientThatNamesNoSocketIsUnnamed(t *testing.T) {
	logs, address := closeLogDaemon(t)
	client := helloAs(t, address, "")
	_ = client.ws.Close(websocket.StatusNormalClosure, "")
	if line := logs.waitFor(t, "websocket closed:"); !strings.Contains(line, "socket=unnamed") {
		t.Fatalf("an older client names no socket, got %q", line)
	}
}

func TestAStalledSubscriberIsClosedByTheDaemonWithItsCause(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	closed := false
	// An unbuffered outbox no writer drains is a reader that stopped reading.
	c := &conn{outbox: make(chan frame), gone: make(chan struct{}), closer: func() error { closed = true; return nil }}
	d.subscribers[c] = &client{c: c}
	d.fanout(func(*client) frame { return frame{Type: "sessions"} })
	if !closed {
		t.Fatal("a subscriber whose outbox is full must be closed")
	}
	closer, detail := closeParty(c.closeCause(), io.EOF)
	if closer != "daemon" || !strings.Contains(detail, "outbox") {
		t.Fatalf("the daemon's own close must win over the read error, got %s %s", closer, detail)
	}
}

func TestCloseParty(t *testing.T) {
	for _, tc := range []struct {
		name, cause string
		ended       error
		closer      string
		detail      string
	}{
		{"daemon cause wins", "a write did not finish within 5s", websocket.CloseError{Code: websocket.StatusAbnormalClosure}, "daemon", "within 5s"},
		{"client close frame", "", fmt.Errorf("read: %w", websocket.CloseError{Code: websocket.StatusGoingAway, Reason: "bye"}), "client", `code=1001 reason="bye"`},
		{"broker ended the channel", "", &channelEnded{"broker", "the broker link ended"}, "broker", "link ended"},
		{"listener stopped", "", context.Canceled, "daemon", "listener stopped"},
		{"no close frame", "", io.ErrUnexpectedEOF, "network", "error="},
	} {
		closer, detail := closeParty(tc.cause, tc.ended)
		if closer != tc.closer || !strings.Contains(detail, tc.detail) {
			t.Errorf("%s: got %s %s", tc.name, closer, detail)
		}
	}
}

func TestAClientsConnLogIsLoggedPerEntryAndAcknowledged(t *testing.T) {
	logs, address := closeLogDaemon(t)
	client := helloAs(t, address, "main")
	at := time.Date(2026, 11, 29, 4, 0, 0, 0, time.UTC).UnixMilli()
	client.send(frame{Type: "conn_log", ID: "c1", ConnLog: []connLogEntry{
		{At: at, Event: "close", Socket: "main", Host: "kais-macbook-pro", Closer: "remote", Code: 1006, LivedMS: 61200},
		{At: at + 900, Event: "state", State: "reconnecting attempt 1\nforged=line"},
	}})
	if reply := client.next("conn_logged", nil); reply.ID != "c1" {
		t.Fatalf("the ack must echo the id, got %+v", reply)
	}
	lines := logs.with("client reported:")
	if len(lines) != 2 {
		t.Fatalf("one line per entry, got %q", lines)
	}
	for _, want := range []string{"device=this-host", "at=2026-11-29T04:00:00.000Z", "event=close", "socket=main", "closer=remote", "code=1006", "lived=1m1.2s"} {
		if !strings.Contains(lines[0], want) {
			t.Fatalf("entry line %q lacks %q", lines[0], want)
		}
	}
	if strings.Contains(lines[1], "\n") {
		t.Fatalf("a client's string must not open a new log line, got %q", lines[1])
	}
}

func TestAConnLogIsCappedPerConnection(t *testing.T) {
	logs, address := closeLogDaemon(t)
	client := helloAs(t, address, "main")
	for round := range 5 {
		entries := make([]connLogEntry, connLogPerFrame+10)
		for i := range entries {
			entries[i] = connLogEntry{At: int64(i), Event: "state", State: "x"}
		}
		client.send(frame{Type: "conn_log", ID: fmt.Sprint(round), ConnLog: entries})
		client.next("conn_logged", nil)
	}
	written := 0
	for _, line := range logs.with("client reported:") {
		if !strings.Contains(line, "dropped=") {
			written++
		}
	}
	if written != connLogPerConn {
		t.Fatalf("a connection writes at most %d entries, wrote %d", connLogPerConn, written)
	}
}

func TestDeviceLabelNeverCarriesTheTailnetSuffix(t *testing.T) {
	var named, dotted, odd tailnetPeer
	named.Node.ComputedName = "pixel-9"
	dotted.Node.Name = "pixel-9.example.ts.net."
	odd.Node.ComputedName = "bad name\n=x"
	for _, tc := range []struct {
		peer tailnetPeer
		want string
	}{{named, "pixel-9"}, {dotted, "pixel-9"}, {odd, "badnamex"}, {tailnetPeer{}, ""}} {
		if got := deviceLabel(tc.peer); got != tc.want {
			t.Errorf("deviceLabel = %q, want %q", got, tc.want)
		}
	}
}

func TestAdmissionRemembersTheDeviceItAdmitted(t *testing.T) {
	admission := &whoisAdmission{whois: func(string) (tailnetPeer, error) {
		var peer tailnetPeer
		peer.Node.ComputedName = "pixel-9"
		peer.UserProfile.LoginName = "owner@example.com"
		return peer, nil
	}}
	if _, err := admission.judge("100.64.0.9:51000", []string{"owner@example.com"}); err != nil {
		t.Fatal(err)
	}
	if got := admission.device("100.64.0.9:52000"); got != "pixel-9" {
		t.Fatalf("a later socket from the same device is named, got %q", got)
	}
	if got := admission.device("100.64.0.10"); got != "" {
		t.Fatalf("an unjudged address has no name, got %q", got)
	}
}
