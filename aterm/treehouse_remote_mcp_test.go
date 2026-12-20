package main

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// remoteRig is a brokered daemon whose owner opened scientist-evie to remote MCP calls.
func remoteRig(t *testing.T, seats ...string) (*brokeredRig, *websocket.Conn) {
	t.Helper()
	r := prepareBrokeredRig(t, time.Hour)
	r.d.startTreehouse(r.ctx, treehouseOptions{Broker: r.b.address(), Accounts: r.a.server.URL, Dir: r.dir, ConfigDir: r.configDir, RemoteSeats: seats})
	var ws *websocket.Conn
	select {
	case ws = <-r.b.up:
	case <-time.After(10 * time.Second):
		t.Fatal("the daemon never registered with the broker")
	}
	r.b.up <- ws
	return r, ws
}

func (r *brokeredRig) mcpToken(t *testing.T, edit func(map[string]any)) string {
	t.Helper()
	now := time.Now().Unix()
	claims := map[string]any{
		"iss": r.a.server.URL, "use": "mcp", "sub": testOwner, "aud": "https://broker.example/v1/mcp", "sid": "sess_mcp00001",
		"client_id": "dcr_x", "scope": "seats", "acr": "uv", "jti": "jti-mcp-0001", "iat": now, "exp": now + 600, "auth_time": now,
	}
	if edit != nil {
		edit(claims)
	}
	return r.a.mint(t, mcpTokenType, claims)
}

type mcpAnswer struct {
	Type string `json:"type"`
	Call string `json:"call"`
	OK   bool   `json:"ok"`
	Text string `json:"text"`
}

// call relays one tool call as the broker does and returns the daemon's answer.
func (r *brokeredRig) call(t *testing.T, ws *websocket.Conn, id, token, tool, to, message string) mcpAnswer {
	t.Helper()
	if err := r.b.write(ws, brokerMsg{Type: "treehouse.reg.mcp-call.v1", Call: id, Token: token, Tool: tool, To: to, Message: message}); err != nil {
		t.Fatal(err)
	}
	select {
	case raw := <-r.b.mcpResults:
		var got mcpAnswer
		if err := json.Unmarshal(raw, &got); err != nil || got.Type != "treehouse.reg.mcp-result.v1" || got.Call != id {
			t.Fatalf("result %s: %v", raw, err)
		}
		return got
	case <-time.After(10 * time.Second):
		t.Fatalf("no answer to %s:\n%s", tool, r.logs.String())
		return mcpAnswer{}
	}
}

// Acceptance (COI-3455): an opened seat is offered, read in one sentence, and sent to
// as a stamped peer message, not as the owner.
func TestARemoteMCPCallDrivesAnOpenedSeat(t *testing.T) {
	r, ws := remoteRig(t, "scientist-evie", "scratch-seat")
	scratch := scratchSeat(t, r.d)
	hello := receive(t, r.b.hellos, "broker hello")
	if !slices.Contains(hello.Features, remoteMCPFeature) {
		t.Fatalf("the hello should offer %s: %v", remoteMCPFeature, hello.Features)
	}
	token := r.mcpToken(t, nil)
	status := r.call(t, ws, "c1", token, "session_status", "scientist-evie", "")
	if !status.OK || !strings.HasPrefix(status.Text, "scientist-evie is ") || strings.Count(status.Text, ".") < 1 {
		t.Fatalf("status: %+v", status)
	}
	sent := r.call(t, ws, "c2", token, "send_message", "scratch-seat", "walk test marker")
	if !sent.OK || sent.Text != "Delivered to scratch-seat." {
		t.Fatalf("send: %+v", sent)
	}
	if !holds(scratch, "[from remote-mcp owner] walk test marker") {
		t.Fatal("the message never reached the seat stamped as a peer")
	}
	if strings.Contains(r.logs.String(), "walk test marker") || strings.Contains(r.logs.String(), token) {
		t.Fatalf("the message or token reached the log:\n%s", r.logs.String())
	}
}

// The daemon holds each call to its owner, a passkey, the token's life and the opened
// seats, whatever the broker relays.
func TestARemoteMCPCallIsRefusedOutsideTheOwnersGrant(t *testing.T) {
	r, ws := remoteRig(t, "scientist-evie")
	for name, edit := range map[string]func(map[string]any){
		"another owner": func(c map[string]any) { c["sub"] = "acct_01HZX3K9Q7ZZ" },
		"no passkey":    func(c map[string]any) { c["acr"] = "basic" },
		"expired": func(c map[string]any) {
			c["iat"], c["exp"] = time.Now().Add(-time.Hour).Unix(), time.Now().Add(-50*time.Minute).Unix()
		},
		"an app token": func(c map[string]any) { c["use"] = "access" },
		"too long":     func(c map[string]any) { c["exp"] = time.Now().Add(time.Hour).Unix() },
	} {
		got := r.call(t, ws, "c-"+strings.ReplaceAll(name, " ", "-"), r.mcpToken(t, edit), "session_status", "scientist-evie", "")
		if got.OK || !strings.Contains(got.Text, "not valid here") {
			t.Fatalf("%s: %+v", name, got)
		}
	}
	if got := r.call(t, ws, "c-forged", "not.a.token", "send_message", "scientist-evie", "x"); got.OK {
		t.Fatalf("a forged token: %+v", got)
	}
	got := r.call(t, ws, "c-closed", r.mcpToken(t, nil), "send_message", "prod-director", "x")
	if got.OK || !strings.Contains(got.Text, "not open to remote calls") || !strings.Contains(got.Text, "scientist-evie") {
		t.Fatalf("a seat not opened: %+v", got)
	}
}

// With no seat opened, the hello offers nothing, and a relayed call is still refused.
func TestADaemonWithNoRemoteSeatTakesNoRemoteCall(t *testing.T) {
	r, ws := remoteRig(t)
	if hello := <-r.b.hellos; slices.Contains(hello.Features, remoteMCPFeature) {
		t.Fatalf("no seat opened, but the hello offers %v", hello.Features)
	}
	if got := r.call(t, ws, "c1", r.mcpToken(t, nil), "session_status", "scientist-evie", ""); got.OK {
		t.Fatalf("a daemon with no remote seat answered: %+v", got)
	}
}

func TestStatusSentenceReadsAsOneSentence(t *testing.T) {
	for _, tc := range []struct {
		st   sessionStatus
		want string
	}{
		{sessionStatus{Name: "s", State: statePrompt, Prompt: []string{"Allow edit?", " 1. Yes ", ""}}, "s is waiting on a question: 1. Yes."},
		{sessionStatus{Name: "s", State: stateBusy, QuietSeconds: 4, Screen: []string{"building", ""}}, "s is working, last wrote 4 seconds ago, and its screen ends with: building."},
		{sessionStatus{Name: "s", State: stateIdle}, "s is idle, waiting for the next message."},
	} {
		if got := statusSentence(tc.st); got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
	}
}

// scratchSeat is a plain shell that turns bracketed paste on, so it is ready at once.
func scratchSeat(t *testing.T, d *daemon) *ptySession {
	t.Helper()
	s, err := startPTYSession(d, "scratch-seat", frame{
		Role: "scratch", Identity: "Scratch",
		Argv: []string{"/bin/sh", "-c", `printf '\033[?2004h'; echo READY; cat -v`}, Env: os.Environ(), Cwd: "/",
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	d.mu.Lock()
	d.sessions[s.name] = s
	d.mu.Unlock()
	s.watch()
	endOnCleanup(t, s)
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		s.mu.Lock()
		ready := s.ready(time.Now())
		s.mu.Unlock()
		if ready {
			return s
		}
	}
	t.Fatal("the scratch seat never became ready")
	return nil
}

func holds(s *ptySession, want string) bool {
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if strings.Contains(undated(strings.Join(s.status(24).Screen, "\n")), want) {
			return true
		}
	}
	return false
}
