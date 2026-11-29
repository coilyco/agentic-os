package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// fakeBoxPlainEnv makes the fake claude draw its box without the `Try "` placeholder,
// as a claude launch often does (COI-3966).
const fakeBoxPlainEnv = "ATERM_FAKE_BOX_PLAIN"

// spawnPlainBox opens a claude seat behind a launcher that runs in a cooked terminal for
// launcherSecs, as a shadow launch does, then draws a box with no `Try "` mark.
func spawnPlainBox(t *testing.T, client *testClient, name, role string, launcherSecs int) {
	t.Helper()
	script := fmt.Sprintf("echo LAUNCHER; sleep %d; stty raw -echo; %s=1 exec %s %s 200 0 0 0 0",
		launcherSecs, fakeBoxPlainEnv, os.Args[0], fakeBoxCommand)
	_, err := client.c.request(frame{
		Type: "spawn", Session: name, Role: role, Identity: "Beetle-Ox", Seat: "claude",
		Argv: []string{"/bin/sh", "-c", script}, Env: os.Environ(), Cwd: "/", Rows: 24, Cols: 200,
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
}

// COI-3966: with no `Try "` mark the daemon typed on a clock into a launcher's cooked
// terminal. It types once the box is drawn, and its own typing is never Kai's draft.
func TestAFreshClaudeWithNoPromptMarkGetsItsMessageOnceTheBoxIsDrawn(t *testing.T) {
	saved := promptWait
	promptWait = 2 * time.Second
	t.Cleanup(func() { promptWait = saved })
	testDaemon(t)
	sender := dialTest(t)
	sender.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	token := sender.token()
	target := dialTest(t)
	spawnPlainBox(t, target, "eng-junior-beetle-ox", "eng-junior", 4)
	target.until("LAUNCHER")
	// The launcher outlasts promptWait, which is when the clock used to type.
	state := sendWaiting(t, token, "eng-junior", "do the thing", 30)
	if state.State != "delivered" {
		t.Fatalf("state = %+v, want delivered", state)
	}
	target.until("SUBMITTED [from eng-platform Beetle-Ox] do the thing\r\n")
	output := target.output.String()
	if box := strings.Index(output, "❯"); box < 0 || strings.Index(output, "[from eng-platform") < box {
		t.Fatalf("the message was typed before the box was drawn:\n%q", output)
	}
	reply, err := dialTest(t).c.request(frame{Type: "list", Token: token})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, view := range reply.Sessions {
		if view.Name == "eng-junior-beetle-ox" && view.Drafted {
			t.Fatal("the daemon's own typing reads as Kai's draft")
		}
	}
	if next := sendWaiting(t, token, "eng-junior", "second thing", 30); next.State != "delivered" {
		t.Fatalf("second send = %+v, want delivered with nothing held for a draft", next)
	}
}

// COI-3966: `send --new --wait` printed queued, because it returned at the handoff to
// the new instance. It reads on to delivered or failed.
func TestSendNewWithWaitEndsDelivered(t *testing.T) {
	testDaemon(t)
	sender := dialTest(t)
	sender.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	t.Setenv(sessionTokenEnv, sender.token())
	t.Setenv(defaultWorkingEnvVar, t.TempDir())
	earlier := openRole
	t.Cleanup(func() { openRole = earlier })
	openRole = func(role, _ string) error {
		spawnPlainBox(t, dialTest(t), "scientist-evie-cd12", role, 1)
		return nil
	}
	state, err := sendMessage("scientist", "hello", sendOptions{Fresh: true, Wait: 30 * time.Second})
	if err != nil {
		t.Fatalf("sendMessage: %v", err)
	}
	if state.State != "delivered" || state.Session != "scientist-evie-cd12" {
		t.Fatalf("sendMessage = %+v, want delivered to the new instance", state)
	}
}
