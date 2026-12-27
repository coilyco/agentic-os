package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// A user's own MCP client drives seats opened by --treehouse-remote-seats, through the
// broker's /v1/mcp (COI-3455, references/treehouse-broker.md).

const (
	remoteMCPFeature = "mcp-call"
	mcpTokenType     = "treehouse.token.mcp.v1"
	mcpMaxLife       = 600 * time.Second
	// mcpSendWait is how long send_message waits for a final state before saying queued,
	// so the whole relay stays well under a phone client's 40 seconds.
	mcpSendWait = 3 * time.Second
	// mcpFrom stamps a relayed message, so the seat reads it as a peer and not as its owner.
	mcpFromRole, mcpFromIdentity = "remote-mcp", "owner"
)

type mcpResultMsg struct {
	Type string `json:"type"`
	Call string `json:"call"`
	OK   bool   `json:"ok"`
	Text string `json:"text"`
}

type mcpClaims struct {
	Iss   string `json:"iss"`
	Use   string `json:"use"`
	Sub   string `json:"sub"`
	Scope string `json:"scope"`
	Acr   string `json:"acr"`
	Iat   int64  `json:"iat"`
	Exp   int64  `json:"exp"`
}

// checkMCP holds a remote MCP token to this daemon's owner, a passkey and its life, and
// returns when it ends. The broker checked its audience.
func (v *unlockVerifier) checkMCP(ctx context.Context, raw string) (time.Time, error) {
	payload, err := verifyJWS(ctx, v.keys, raw, mcpTokenType)
	if err != nil {
		return time.Time{}, err
	}
	var c mcpClaims
	if err := json.Unmarshal(payload, &c); err != nil {
		return time.Time{}, errors.New("bad claims")
	}
	now := v.now()
	iat, exp := time.Unix(c.Iat, 0), time.Unix(c.Exp, 0)
	switch {
	case c.Iss == "" || c.Iss != v.issuer:
		return time.Time{}, errors.New("wrong issuer")
	case c.Use != "mcp" || c.Scope != "seats":
		return time.Time{}, errors.New("not a remote MCP token")
	case c.Sub != v.identity.Owner || v.identity.Owner == "":
		return time.Time{}, errors.New("not this daemon's owner")
	case c.Acr != "uv":
		return time.Time{}, errors.New("no user verification")
	case iat.After(now.Add(unlockSkew)):
		return time.Time{}, errors.New("issued in the future")
	case !exp.After(now):
		return time.Time{}, errors.New("expired")
	case exp.Sub(iat) > mcpMaxLife:
		return time.Time{}, errors.New("lives too long")
	}
	return exp, nil
}

// remoteMCP answers relayed calls for the seats its owner listed.
type remoteMCP struct {
	d      *daemon
	verify func(ctx context.Context, raw string) (time.Time, error)
	seats  []string
	// stream serves the seats as MCP resources, built by serve.
	stream *seatMCP
}

// serve starts the resumable MCP server beside the per-call answers, until ctx ends.
func (r *remoteMCP) serve(ctx context.Context) {
	r.stream = newSeatMCP(r)
	r.stream.start(ctx)
}

// answer runs one relayed call and returns what the caller reads. A refusal names its
// reason in the text, never the token.
func (r *remoteMCP) answer(ctx context.Context, m brokerMsg) (bool, string) {
	if _, err := r.verify(ctx, m.Token); err != nil {
		r.d.logf("refused a remote MCP %s: the token %v", m.Tool, err)
		return false, "This machine refused the call: the sign-in it carried is not valid here."
	}
	return r.act(m.Tool, m.To, m.Message)
}

// act runs a tool on a seat the owner opened. The caller has checked the token.
func (r *remoteMCP) act(tool, to, message string) (bool, string) {
	if !slices.Contains(r.seats, to) {
		r.d.logf("refused a remote MCP %s to %q: not a remote seat", tool, to)
		return false, fmt.Sprintf("%s is not open to remote calls. These are: %s.", to, strings.Join(r.seats, ", "))
	}
	s := r.d.session(to)
	if s == nil {
		return false, to + " is not running right now."
	}
	r.d.logf("a remote MCP %s to %s", tool, to)
	switch tool {
	case "send_message":
		return r.send(s, message)
	case "session_status":
		return true, statusSentence(s.status(defaultStatusLines))
	}
	return false, "Only send_message and session_status are served."
}

// send queues the message as a stamped peer message, as treehouse send does, and reports
// where it got to in mcpSendWait.
func (r *remoteMCP) send(s *ptySession, body string) (bool, string) {
	if strings.TrimSpace(body) == "" || len(body) > maxSendBody {
		return false, "The message must be 1 to " + fmt.Sprint(maxSendBody) + " bytes."
	}
	pending := &pendingSend{
		msg:  peerMessage{ID: randomID(6), From: mcpFromRole + " " + mcpFromIdentity, Target: s.name, Accepted: time.Now().UTC()},
		text: envelope(mcpFromRole, mcpFromIdentity, body),
		done: make(chan struct{}),
		d:    r.d,
	}
	pending.shown, pending.cut = bodyHead(body)
	s.enqueue(pending)
	select {
	case <-pending.done:
	case <-time.After(mcpSendWait):
	}
	state := pending.snapshot()
	switch {
	case state.State == "delivered" && state.Reason != "":
		return true, "Delivered to " + s.name + ", but " + state.Reason + "."
	case state.State == "delivered":
		return true, "Delivered to " + s.name + "."
	case state.State == "failed":
		return false, "Not delivered to " + s.name + ": " + state.Reason + "."
	case state.Reason != "":
		return true, "Queued for " + s.name + ": " + state.Reason + ". session_status shows when it lands."
	}
	return true, "Queued for " + s.name + ". session_status shows when it lands."
}

// statusSentence is a seat's state in one sentence, which a phone can read aloud.
func statusSentence(st sessionStatus) string {
	var b strings.Builder
	switch st.State {
	case statePrompt:
		fmt.Fprintf(&b, "%s is waiting on a question", st.Name)
		if line := lastLine(st.Prompt); line != "" {
			fmt.Fprintf(&b, ": %s", line)
		}
	case stateBusy:
		fmt.Fprintf(&b, "%s is working, last wrote %d seconds ago", st.Name, st.QuietSeconds)
	case stateIdle:
		fmt.Fprintf(&b, "%s is idle, waiting for the next message", st.Name)
	default:
		fmt.Fprintf(&b, "%s is %s", st.Name, st.State)
	}
	if st.State != statePrompt {
		if line := lastLine(st.Screen); line != "" {
			fmt.Fprintf(&b, ", and its screen ends with: %s", line)
		}
	}
	b.WriteString(".")
	return firstChars(b.String(), 600)
}

func lastLine(rows []string) string {
	for i := len(rows) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(rows[i]); line != "" {
			return firstChars(line, 200)
		}
	}
	return ""
}

// mcpCall answers one relayed call on the link it came in on. It runs off the read
// loop, so a slow seat holds up nothing else.
func (s *brokerSession) mcpCall(ctx context.Context, m brokerMsg) {
	defer s.link.d.guard("remote MCP call")
	ok, text := false, "This machine does not take remote calls."
	if r := s.link.remote; r != nil {
		ok, text = r.answer(ctx, m)
	}
	if err := s.send(ctx, mcpResultMsg{Type: "treehouse.reg.mcp-result.v1", Call: m.Call, OK: ok, Text: firstChars(text, 4000)}); err != nil {
		s.link.d.logf("could not answer a remote MCP call: %v", err)
	}
}

// helloFeatures names the broker messages this daemon reads, mcp-call and mcp-http only
// with a seat open to them.
func (l *brokerLink) helloFeatures() []string {
	if l.remote != nil && len(l.remote.seats) > 0 {
		return []string{remoteMCPFeature, remoteHTTPFeature}
	}
	return []string{}
}
