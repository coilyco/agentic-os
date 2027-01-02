package main

import (
	"strings"
	"testing"
	"time"
)

// dyingSeat ends on a launcher's last words, longer than the 120 bytes a log field keeps.
const dyingSeat = `echo 'agent-compose: refused the launch: required role provider coilyco/agentic-os-hardware for role "game-dev" is unavailable beneath the projects root'; exit 1`

// spoken is a reason with the screen's wrapping taken out.
func spoken(reason string) string { return strings.ReplaceAll(reason, " ", "") }

func wantRefusal(t *testing.T, state peerMessage, seat string) {
	t.Helper()
	if state.State != "failed" || !strings.HasPrefix(state.Reason, seat+" exited 1 before taking it: ") ||
		!strings.Contains(spoken(state.Reason), spoken("unavailable beneath the projects root")) {
		t.Fatalf("state = %+v, want failed with the seat's own refusal", state)
	}
}

// COI-4702: a launch whose seat dies while starting fails to the sender with the
// reason, where it used to answer queued and leave nothing behind.
func TestALaunchedSeatThatDiesSaysWhy(t *testing.T) {
	testDaemon(t)
	sender := dialTest(t)
	sender.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	t.Setenv(sessionTokenEnv, sender.token())
	t.Setenv(defaultWorkingEnvVar, t.TempDir())
	earlier := openRole
	t.Cleanup(func() { openRole = earlier })
	openRole = func(role, _ string) error {
		dialTest(t).spawn("scientist-evie-cd12", role, "Evie", dyingSeat)
		return nil
	}
	state, err := sendMessage("scientist", "hello", sendOptions{Launch: true})
	if err != nil {
		t.Fatalf("sendMessage: %v", err)
	}
	wantRefusal(t, state, "scientist-evie-cd12")
}

// The host that opens the seat is not the one that asked, so the outcome crosses the
// mesh and reaches a client watching for that message.
func TestMeshReportsASeatThatDiedOnTheOtherHost(t *testing.T) {
	mac, pod := linkedPair(t)
	token, _ := mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	opener := pod.client(t)
	// The launch waits for the reply, since a quick seat answers its death instead.
	answered := make(chan struct{})
	pod.d.launch = func(role, _ string) error {
		<-answered
		opener.spawn("game-dev-whale", role, "Whale", dyingSeat)
		return nil
	}
	watch := mac.client(t)
	if err := watch.c.write(frame{Type: "subscribe", ID: "s", Channel: "sessions"}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	asked, err := mac.send(t, frame{Token: token, Target: "game-dev@pod", Body: "the brief", Launch: true})
	if err != nil || asked.State != "launching" {
		t.Fatalf("a remote launch answers launching: %+v, %v", asked, err)
	}
	close(answered)
	heard := awaitSession(watch.c, asked, 15*time.Second, 0)
	wantRefusal(t, heard, "game-dev-whale")
	if heard.Target != "game-dev@pod" || heard.Session != "game-dev-whale@pod" {
		t.Fatalf("heard = %+v, want it to name what was asked for", heard)
	}
}

func TestALongScreenKeepsItsEndInTheReason(t *testing.T) {
	s := &ptySession{name: "game-dev-whale"}
	why := s.neverTaken(&pendingSend{launched: true}, 1, "", strings.Repeat("é", maxReason)+" the cause")
	if len(why) > maxReason || !strings.HasSuffix(why, "the cause") || !strings.Contains(why, ": ...") {
		t.Fatalf("reason = %d bytes %q", len(why), why)
	}
	if got := s.neverTaken(&pendingSend{launched: true}, 143, endedByClose, "screen"); got != "game-dev-whale ended before it was delivered" {
		t.Fatalf("a seat closed on purpose = %q", got)
	}
}

// laterDyingSeat gives its last words after the sender has stopped listening.
const laterDyingSeat = `sleep 1.5; ` + dyingSeat

// launchFromPastingSender sends a launch from a seat that takes pastes, with the
// new seat running script, and returns the sender's client and the answer it heard.
func launchFromPastingSender(t *testing.T, listen time.Duration, script string) (*testClient, peerMessage) {
	t.Helper()
	// Registered before the daemon, so it runs after the daemon's loops have stopped.
	earlierOpen, earlierWait := openRole, launchOutcomeWait
	t.Cleanup(func() { openRole, launchOutcomeWait = earlierOpen, earlierWait })
	testDaemon(t)
	sender := dialTest(t)
	sender.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox",
		`echo TOKEN=$ATERM_SESSION_TOKEN; printf 'READY\033[?2004h\n'; cat`)
	sender.until("READY")
	t.Setenv(sessionTokenEnv, sender.token())
	t.Setenv(defaultWorkingEnvVar, t.TempDir())
	launchOutcomeWait = listen
	openRole = func(role, _ string) error {
		dialTest(t).spawnSeat("scientist-evie-cd12", role, "Evie", "goose", script)
		return nil
	}
	state, err := sendMessage("scientist", "hello", sendOptions{Launch: true})
	if err != nil {
		t.Fatalf("sendMessage: %v", err)
	}
	return sender, state
}

// COI-2274: a seat that dies after the send call gave up listening is typed to its
// sender, who held only "queued" and had the failure in an inbox it was not reading.
func TestALaunchedSeatThatDiesAfterTheSendStoppedListeningIsTypedToItsSender(t *testing.T) {
	sender, state := launchFromPastingSender(t, 300*time.Millisecond, laterDyingSeat)
	if finalState(state.State) {
		t.Fatalf("state = %+v, want the send to give up before the seat died", state)
	}
	sender.untilMatch("the failure typed to the sender", func(output string) bool {
		return strings.Contains(spoken(output), spoken("to scientist-evie-cd12: failed: scientist-evie-cd12 exited 1 before taking it"))
	})
}

// A seat that dies while the send call still listens fails that call, so the sender
// is not also typed the same failure.
func TestALaunchedSeatThatDiesWhileTheSendListensIsNotTypedToItsSenderToo(t *testing.T) {
	sender, state := launchFromPastingSender(t, 30*time.Second, dyingSeat)
	wantRefusal(t, state, "scientist-evie-cd12")
	sender.drain(2 * time.Second)
	if strings.Contains(sender.output.String(), "before taking it") {
		t.Fatalf("the sender was typed a failure its own send reported: %q", sender.output.String())
	}
}
