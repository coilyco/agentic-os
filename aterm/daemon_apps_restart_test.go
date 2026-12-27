package main

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func freeLoopbackAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()
	return listener.Addr().String()
}

// callThroughGateway is a harness reaching the daemon's gateway over HTTP.
func callThroughGateway(t *testing.T, addr, path, tool string) string {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-harness", Version: "1"}, nil)
	cs, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: "http://" + addr + path}, nil)
	if err != nil {
		t.Fatalf("connect %s: %v", path, err)
	}
	defer cs.Close()
	result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool})
	if err != nil {
		t.Fatalf("call %s: %v", tool, err)
	}
	return resultText(result)
}

// A daemon killed under an opted-in seat leaves its gateway servers callable
// from the next one, and the spec's env never reaches a file.
func TestGatewaySurvivesADaemonRestart(t *testing.T) {
	rig := newHoldRig(t)
	rig.websocket = freeLoopbackAddr(t)
	t.Setenv(mcpAppsEnv, "1")
	rig.startDaemon()
	first := dialTest(t)
	first.spawn("eng-platform-test", "eng-platform", "Beetle-Ox", "echo TOKEN=$ATERM_SESSION_TOKEN; echo READY; exec cat")
	first.until("READY")
	token := first.token()
	firstPID := rig.daemon.Process.Pid

	const secret = "ATERM_TEST_SECRET=hunter2-restart-canary"
	spec := stdioSpec()
	spec.Env = []string{secret}
	reply, err := first.c.request(frame{Type: "gateway_add", Token: token, Server: "fake", Gateway: &spec})
	if err != nil || reply.Gateway == nil {
		t.Fatalf("gateway_add: %+v %v", reply, err)
	}
	path := reply.Gateway.Path
	if got := callThroughGateway(t, rig.websocket, path, "plain"); got != "ran plain" {
		t.Fatalf("before the restart the call returned %q", got)
	}

	rig.killDaemon(syscall.SIGKILL)
	rig.startDaemon()
	secondPID := rig.daemon.Process.Pid
	if secondPID == firstPID {
		t.Fatalf("the restart kept pid %d", firstPID)
	}
	t.Logf("daemon pid %d before, %d after", firstPID, secondPID)

	if got := callThroughGateway(t, rig.websocket, path, "plain"); got != "ran plain" {
		t.Fatalf("after the restart the call returned %q\n%s", got, rig.log.String())
	}
	// The opt-in came back too, so the adopted seat can register another server.
	again := dialTest(t)
	if reply, err := again.c.request(frame{Type: "gateway_add", Token: token, Server: "second", Gateway: &spec}); err != nil || reply.Type != "gateway_added" {
		t.Fatalf("gateway_add after the restart: %+v %v", reply, err)
	}

	_ = filepath.WalkDir(rig.dir, func(file string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Type()&os.ModeSocket != 0 {
			return nil
		}
		if raw, err := os.ReadFile(file); err == nil && strings.Contains(string(raw), "hunter2-restart-canary") {
			t.Errorf("%s holds the gateway spec's env", file)
		}
		return nil
	})
}

// A captured view comes back after a daemon restart under the id its page already
// knows, with the result it had, and still reaches its server (COI-2565).
func TestViewsSurviveADaemonRestart(t *testing.T) {
	rig := newHoldRig(t)
	rig.websocket = freeLoopbackAddr(t)
	t.Setenv(mcpAppsEnv, "1")
	rig.startDaemon()
	first := dialTest(t)
	first.spawn("eng-platform-test", "eng-platform", "Beetle-Ox", "echo TOKEN=$ATERM_SESSION_TOKEN; echo READY; exec cat")
	first.until("READY")
	spec := stdioSpec()
	reply, err := first.c.request(frame{Type: "gateway_add", Token: first.token(), Server: "fake", Gateway: &spec})
	if err != nil || reply.Gateway == nil {
		t.Fatalf("gateway_add: %+v %v", reply, err)
	}
	path := reply.Gateway.Path
	if got := callThroughGateway(t, rig.websocket, path, "chart"); got != "ran chart" {
		t.Fatalf("before the restart the call returned %q", got)
	}
	before := dialTest(t)
	if err := before.c.write(frame{Type: "subscribe", Channel: "views"}); err != nil {
		t.Fatal(err)
	}
	was := before.frameOfType("view").View
	wasResult := before.frameOfType("view_update").ToolResult

	rig.killDaemon(syscall.SIGKILL)
	rig.startDaemon()

	after := dialTest(t)
	if err := after.c.write(frame{Type: "subscribe", Channel: "views"}); err != nil {
		t.Fatal(err)
	}
	now := after.frameOfType("view").View
	if now.ID != was.ID || now.HTML != fakeViewHTML || now.Server != "fake" || now.Tool != "chart" {
		t.Fatalf("the view came back as %+v, was %+v", now, was)
	}
	if got := after.frameOfType("view_update").ToolResult; string(got) != string(wasResult) {
		t.Fatalf("the result came back as %s, was %s", got, wasResult)
	}
	params, _ := json.Marshal(map[string]string{"uri": "ui://fake/chart"})
	called, err := after.c.request(frame{Type: "view_call", ViewID: was.ID, Method: "resources/read", Params: params})
	if err != nil || called.Type != "view_result" {
		t.Fatalf("a restored view should still reach its server: %+v %v\n%s", called, err, rig.log.String())
	}

	// A dismissed view stays gone across the next restart.
	if err := after.c.write(frame{Type: "view_close", ID: "close", ViewID: was.ID}); err != nil {
		t.Fatal(err)
	}
	after.frameOfType("view_closed")
	// The holder applies view_drop on its own goroutine, after the daemon answers.
	time.Sleep(300 * time.Millisecond)
	rig.killDaemon(syscall.SIGKILL)
	rig.startDaemon()
	last := dialTest(t)
	if err := last.c.write(frame{Type: "subscribe", Channel: "views"}); err != nil {
		t.Fatal(err)
	}
	last.frameOfType("subscribed")
	// The replay follows `subscribed` and a later reply follows the replay.
	if err := last.c.write(frame{Type: "list", ID: "after"}); err != nil {
		t.Fatal(err)
	}
	for {
		message, err := last.c.read()
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if message.Type == "view" {
			t.Fatalf("a closed view came back: %+v", message.View)
		}
		if message.ID == "after" {
			break
		}
	}
}
