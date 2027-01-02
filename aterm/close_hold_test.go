package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Proof for COI-3856: a seat's --force overrides unpushed work and nothing of Kai's.

func shortTypingHold(t *testing.T, hold time.Duration) {
	t.Helper()
	old := closeTypingHold
	closeTypingHold = hold
	t.Cleanup(func() { closeTypingHold = old })
}

func typeInto(t *testing.T, tc *testClient, session, text string) {
	t.Helper()
	if err := tc.c.write(frame{Type: "input", Session: session, Data: []byte(text)}); err != nil {
		t.Fatalf("type into %s: %v", session, err)
	}
}

func draftedEventually(t *testing.T, tc *testClient, session string, want bool) {
	t.Helper()
	waitFor(t, "operator_drafting to settle", 5*time.Second, func() bool {
		reply, _ := tc.c.request(frame{Type: "list"})
		for _, view := range reply.Sessions {
			if view.Name == session {
				return view.Drafted == want
			}
		}
		return false
	})
}

func stillLive(t *testing.T, tc *testClient, session string) {
	t.Helper()
	reply, err := tc.c.request(frame{Type: "list"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var names []string
	for _, view := range reply.Sessions {
		names = append(names, view.Name)
	}
	if !slices.Contains(names, session) {
		t.Fatalf("%s should still be open, live sessions are %v", session, names)
	}
}

func TestASeatsForcedCloseLeavesKaisDraftOpen(t *testing.T) {
	testDaemon(t)
	director := dialTest(t)
	director.spawn("prod-director-griffin", "prod-director", "Griffin", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 30`)
	token := director.token()
	target := dialTest(t)
	target.spawn("frontend-eng-imp", "frontend-eng", "Imp", `printf 'READY\033[?2004h\n'; cat`)
	target.until("READY")
	time.Sleep(1600 * time.Millisecond)
	typeInto(t, target, "frontend-eng-imp", "half a thou")
	target.until("half a thou")
	if _, err := director.c.request(frame{Type: "list", Token: token}); err != nil {
		t.Fatalf("the director lists the roster: %v", err)
	}
	reply, err := closeFrame(t, director, frame{Token: token, Target: "frontend-eng-imp", Force: true})
	if err == nil || reply.Code != exitUsage || !strings.Contains(err.Error(), "the operator's unsent draft") {
		t.Fatalf("a seat's forced close over the operator's draft = %v (code %d), want a refusal naming their draft", err, reply.Code)
	}
	stillLive(t, director, "frontend-eng-imp")
}

// Ctrl+U zeroes the draft count while Kai is still at the keyboard, so the keystroke
// alone holds the close until closeTypingHold has passed.
func TestRecentTypingHoldsAForcedCloseWithNoDraftCounted(t *testing.T) {
	testDaemon(t)
	target := dialTest(t)
	target.spawn("scientist-evie", "scientist", "Evie", `printf 'READY\033[?2004h\n'; cat`)
	target.until("READY")
	time.Sleep(1600 * time.Millisecond)
	typeInto(t, target, "scientist-evie", "half a thou")
	target.until("half a thou")
	typeInto(t, target, "scientist-evie", "\x15")
	draftedEventually(t, target, "scientist-evie", false)
	closer := dialTest(t)
	reply, err := closeFrame(t, closer, frame{Target: "scientist-evie", Force: true})
	if err == nil || reply.Code != exitUsage || !strings.Contains(err.Error(), "draft in progress") {
		t.Fatalf("a forced close a keystroke after Kai typed = %v (code %d), want a refusal naming her draft", err, reply.Code)
	}
	stillLive(t, closer, "scientist-evie")
	shortTypingHold(t, 100*time.Millisecond)
	time.Sleep(200 * time.Millisecond)
	if reply, err := closeFrame(t, closer, frame{Target: "scientist-evie"}); err != nil || reply.Type != "closed" {
		t.Fatalf("a close once the typing window passed = %+v, %v, want closed", reply, err)
	}
}

// Force still lifts a false unpushed-work refusal once no draft is present.
func TestForceOverridesUnpushedWorkOnlyOnceKaisDraftIsGone(t *testing.T) {
	testDaemon(t)
	project := shadowRoot(t)
	repo := filepath.Join(project, "coilyco", "agentic-os")
	pushedRepo(t, repo)
	runGit(t, repo, "commit", "-q", "--allow-empty", "-m", "local only")
	room := dialTest(t)
	room.spawnAt("eng-platform-beetle-ox", project, `printf 'READY\033[?2004h\n'; cat`)
	room.until("READY")
	time.Sleep(1600 * time.Millisecond)
	typeInto(t, room, "eng-platform-beetle-ox", "half a thou")
	room.until("half a thou")
	closer := dialTest(t)
	reply, err := closeFrame(t, closer, frame{Target: "eng-platform-beetle-ox", Force: true})
	if err == nil || !strings.Contains(err.Error(), "the operator's unsent draft") {
		t.Fatalf("force over unpushed work and a draft = %v, want the draft refusal", err)
	}
	typeInto(t, room, "eng-platform-beetle-ox", "\x15")
	draftedEventually(t, room, "eng-platform-beetle-ox", false)
	shortTypingHold(t, 100*time.Millisecond)
	time.Sleep(200 * time.Millisecond)
	reply, err = closeFrame(t, closer, frame{Target: "eng-platform-beetle-ox"})
	if err == nil || reply.Reason != reasonUnpushedWork {
		t.Fatalf("an unforced close = %+v, %v, want the unpushed_work refusal", reply, err)
	}
	reply, err = closeFrame(t, closer, frame{Target: "eng-platform-beetle-ox", Force: true})
	if err != nil || reply.Type != "closed" {
		t.Fatalf("force over unpushed work alone = %+v, %v, want closed", reply, err)
	}
}

// The hold is read again when the close runs. A self close replies, waits
// selfCloseDelay, then ends, and a keystroke in that wait keeps the seat.
func TestASelfCloseRereadsKaisHoldWhenItRuns(t *testing.T) {
	testDaemon(t)
	old := selfCloseDelay
	selfCloseDelay = 800 * time.Millisecond
	t.Cleanup(func() { selfCloseDelay = old })
	self := dialTest(t)
	self.spawn("eng-platform-weevil-ox", "eng-platform", "Weevil-Ox",
		`echo TOKEN=$ATERM_SESSION_TOKEN; printf 'READY\033[?2004h\n'; cat`)
	token := self.token()
	self.until("READY")
	time.Sleep(1600 * time.Millisecond)
	closer := dialTest(t)
	if reply, err := closeFrame(t, closer, frame{Token: token, Self: true}); err != nil || reply.Type != "closed" {
		t.Fatalf("a self close with no hold = %+v, %v, want closed", reply, err)
	}
	typeInto(t, self, "eng-platform-weevil-ox", "w")
	time.Sleep(selfCloseDelay + time.Second)
	stillLive(t, closer, "eng-platform-weevil-ox")
}
