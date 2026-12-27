package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
)

// Every close of a web client's socket is one log line, and a client posts what it
// saw on its side when it is back. Why and the line shapes: references/conn-log.md.

// connLogFeature is how a client knows the daemon takes a conn_log frame.
const connLogFeature = "conn-log"

const (
	// connLogPerFrame and connLogPerConn bound what one device can write to the log,
	// since a locked device may post too.
	connLogPerFrame = 64
	connLogPerConn  = 256
	connLogField    = 120
)

// socketKind keeps a client's own name for its socket to one short word.
var socketKind = regexp.MustCompile(`^[a-z][a-z-]{0,23}$`)

// connLogEntry is one thing a client saw: its own socket closing, or a state it showed.
type connLogEntry struct {
	// At is the device's clock, in Unix milliseconds.
	At     int64  `json:"at"`
	Event  string `json:"event"`
	Socket string `json:"socket,omitempty"`
	// Host is the first label of the host the socket went to, never an address.
	Host string `json:"host,omitempty"`
	// Closer is "client" when the page closed the socket itself, else "remote".
	Closer  string `json:"closer,omitempty"`
	Code    int    `json:"code,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Clean   bool   `json:"clean,omitempty"`
	LivedMS int64  `json:"lived_ms,omitempty"`
	State   string `json:"state,omitempty"`
}

// closeFor closes the connection as the daemon, keeping why for the close line.
func (c *conn) closeFor(cause string) {
	c.markCause(cause)
	_ = c.Close()
}

// markCause keeps the first reason the daemon gave for ending this connection.
func (c *conn) markCause(cause string) {
	c.causeMu.Lock()
	defer c.causeMu.Unlock()
	if c.cause == "" {
		c.cause = cause
	}
}

func (c *conn) closeCause() string {
	c.causeMu.Lock()
	defer c.causeMu.Unlock()
	return c.cause
}

// channelEnded is how a brokered channel's read ends, naming which side ended it.
type channelEnded struct{ closer, reason string }

func (e *channelEnded) Error() string { return e.closer + " closed the channel: " + e.reason }

// closeParty names who ended a connection and how, from the daemon's own cause and
// the error its read loop ended on.
func closeParty(cause string, ended error) (closer, detail string) {
	if cause != "" {
		return "daemon", fmt.Sprintf("reason=%q", cause)
	}
	var channel *channelEnded
	switch {
	case ended == nil:
		return "daemon", `reason="the session ended"`
	case websocket.CloseStatus(ended) != -1:
		var closed websocket.CloseError
		errors.As(ended, &closed)
		return "client", fmt.Sprintf("code=%d reason=%q", int(closed.Code), clip(closed.Reason))
	case errors.As(ended, &channel):
		return channel.closer, fmt.Sprintf("reason=%q", channel.reason)
	case errors.Is(ended, context.Canceled):
		return "daemon", `reason="the listener stopped"`
	}
	// No close frame arrived: the device, its OS, or something on the path dropped it.
	return "network", fmt.Sprintf("error=%q", clip(ended.Error()))
}

// logClose is the one line per web socket close.
func (d *daemon) logClose(c *conn, peer peerStanding, socket string, opened time.Time, ended error) {
	closer, detail := closeParty(c.closeCause(), ended)
	d.logf("websocket closed: socket=%s device=%s closer=%s %s lived=%s",
		kindOf(socket), peer.deviceName(), closer, detail, time.Since(opened).Round(100*time.Millisecond))
}

func kindOf(socket string) string {
	if socket == "" {
		return "unnamed"
	}
	if !socketKind.MatchString(socket) {
		return "other"
	}
	return socket
}

// deviceName is how a close line names its peer. It is never an address.
func (p peerStanding) deviceName() string {
	switch {
	case p.device != "":
		return p.device
	case p.brokered:
		return "brokered"
	case p.remote:
		return "unnamed-remote"
	case p.web:
		return "this-host"
	}
	return "local"
}

// attachLogged says what each attach replayed, zero bytes included, so a pane a
// client found empty can be placed before or after the daemon (COI-2763).
func (d *daemon) attachLogged(cl *client, s *ptySession, replay bool, from int64) {
	sent, failed := s.attach(cl.c, replay, from)
	d.logf("attach: session=%s device=%s replay=%t from=%d bytes=%d failed=%t",
		s.name, cl.deviceName(), replay, from, sent, failed)
}

// connLogFrame writes what a client saw to the daemon log, one line per entry.
func (d *daemon) connLogFrame(cl *client, message frame) error {
	if !cl.web {
		return withExit(exitUsage, errors.New("a connection log belongs to a web client"))
	}
	entries := message.ConnLog
	if len(entries) > connLogPerFrame {
		entries = entries[:connLogPerFrame]
	}
	room := max(connLogPerConn-cl.connLogged, 0)
	if len(entries) > room {
		entries = entries[:room]
	}
	cl.connLogged += len(entries)
	device := cl.deviceName()
	for _, entry := range entries {
		d.logf("client reported: device=%s %s", device, entry.line())
	}
	if dropped := len(message.ConnLog) - len(entries); dropped > 0 {
		d.logf("client reported: device=%s dropped=%d over the per-connection cap", device, dropped)
	}
	return cl.c.write(frame{Type: "conn_logged", ID: message.ID})
}

func (e connLogEntry) line() string {
	at := time.UnixMilli(e.At).UTC().Format("2006-01-02T15:04:05.000Z")
	parts := []string{"at=" + at, "event=" + kindOf(e.Event)}
	if e.Socket != "" {
		parts = append(parts, "socket="+kindOf(e.Socket))
	}
	if e.Host != "" {
		parts = append(parts, fmt.Sprintf("host=%q", clip(e.Host)))
	}
	if e.Closer != "" {
		parts = append(parts, "closer="+kindOf(e.Closer))
	}
	if e.Event == "close" {
		parts = append(parts, fmt.Sprintf("code=%d clean=%t", e.Code, e.Clean))
	}
	if e.Reason != "" {
		parts = append(parts, fmt.Sprintf("reason=%q", clip(e.Reason)))
	}
	if e.LivedMS > 0 {
		parts = append(parts, "lived="+(time.Duration(e.LivedMS)*time.Millisecond).Round(100*time.Millisecond).String())
	}
	if e.State != "" {
		parts = append(parts, fmt.Sprintf("state=%q", clip(e.State)))
	}
	return strings.Join(parts, " ")
}

// clip keeps a client's string to one short field.
func clip(s string) string { return clipTo(s, connLogField) }

func clipTo(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}
