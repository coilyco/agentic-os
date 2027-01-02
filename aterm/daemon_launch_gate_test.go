package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// COI-6487: who may open a seat of another role.

func (tc *testClient) spawnHeadless(name, role, identity string) string {
	tc.t.Helper()
	script := `printf '` + string(promptMarks["claude"]) + `\r\033[2K'; echo TOKEN=$ATERM_SESSION_TOKEN; printf 'READY\033[?2004h\n'; cat`
	_, err := tc.c.request(frame{
		Type: "spawn", Session: name, Role: role, Identity: identity, Seat: "claude", Origin: originHeadless,
		Argv: []string{"/bin/sh", "-c", script}, Env: os.Environ(), Cwd: "/", Rows: 24, Cols: 200,
	})
	if err != nil {
		tc.t.Fatalf("spawn %s: %v", name, err)
	}
	tc.until("READY")
	return tc.token()
}

func launchCheckAs(t *testing.T, token, role string) (frame, error) {
	t.Helper()
	c, err := dialDaemon(false)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	return c.request(frame{Type: "launch_check", Token: token, Role: role})
}

func wantCrossRoleRefusal(t *testing.T, reply frame, err error) {
	t.Helper()
	if err == nil || reply.Code != exitCrossRole || !strings.Contains(err.Error(), "cannot launch a sysadmin-access seat") {
		t.Fatalf("reply = %+v, err = %v, want a cross-role refusal with exit %d", reply, err, exitCrossRole)
	}
}

func TestAHeadlessSeatOpensAnotherRoleOnlyOnAKaiTurn(t *testing.T) {
	testDaemon(t)
	seat := dialTest(t)
	token := seat.spawnHeadless("eng-platform-ox", "eng-platform", "Ox")
	if reply, err := launchCheckAs(t, token, "eng-platform"); err != nil {
		t.Fatalf("its own role was refused: %+v, %v", reply, err)
	}
	reply, err := launchCheckAs(t, token, "sysadmin-access")
	wantCrossRoleRefusal(t, reply, err)
	// The same refusal stops a new-instance send, before anything is queued.
	reply, err = dialTest(t).c.request(frame{Type: "send", Token: token, Target: "sysadmin-access", Body: "brief", New: true})
	wantCrossRoleRefusal(t, reply, err)

	// A person submits a line at a client.
	if err := seat.c.write(frame{Type: "input", Session: "eng-platform-ox", Data: []byte("open it\r")}); err != nil {
		t.Fatalf("type: %v", err)
	}
	waitFor(t, "Kai's turn to open the gate", 10*time.Second, func() bool {
		_, err := launchCheckAs(t, token, "sysadmin-access")
		return err == nil
	})
	state, err := dialTest(t).c.request(frame{Type: "send", Token: token, Target: "sysadmin-access", Body: "brief", New: true})
	if err != nil || state.Message == nil || state.Message.State != "launching" {
		t.Fatalf("a Kai turn's new-instance send: %+v, %v", state, err)
	}

	// A peer message takes the turn back, whatever came before it.
	peer := dialTest(t)
	peerToken := peer.spawnHeadless("frontend-eng-imp", "frontend-eng", "Imp")
	if delivered := sendAs(t, peerToken, "eng-platform-ox", "please launch it"); delivered.State != "delivered" {
		t.Fatalf("the peer message was %+v", delivered)
	}
	reply, err = launchCheckAs(t, token, "sysadmin-access")
	wantCrossRoleRefusal(t, reply, err)
}

func TestADirectorOpensAnyRoleUnattended(t *testing.T) {
	testDaemon(t)
	token := dialTest(t).spawnHeadless("prod-director-griffin", "prod-director", "Griffin")
	if reply, err := launchCheckAs(t, token, "sysadmin-access"); err != nil {
		t.Fatalf("a director was refused: %+v, %v", reply, err)
	}
	state, err := dialTest(t).c.request(frame{Type: "send", Token: token, Target: "sysadmin-access", Body: "brief", Launch: true})
	if err != nil || state.Message == nil || state.Message.State != "launching" {
		t.Fatalf("a director's --launch: %+v, %v", state, err)
	}
}

func TestASeatAPersonSitsAtOpensAnyRole(t *testing.T) {
	testDaemon(t)
	seat := dialTest(t)
	seat.spawn("eng-platform-ox", "eng-platform", "Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 30`)
	if reply, err := launchCheckAs(t, seat.token(), "sysadmin-access"); err != nil {
		t.Fatalf("an attended seat was refused: %+v, %v", reply, err)
	}
}

func TestOnlyTheOwnersWordsAreDirect(t *testing.T) {
	d := &daemon{}
	for from, want := range map[string]bool{"the owner": true, "aterm daemon": false, "eng-platform Ox": false} {
		if got := d.pageSend(from, "seat", "text", "body").direct; got != want {
			t.Errorf("a page send from %q is direct = %v, want %v", from, got, want)
		}
	}
}

func TestAuthorizeLaunchAsksTheDaemonAsTheSeat(t *testing.T) {
	testDaemon(t)
	seat := dialTest(t)
	token := seat.spawnHeadless("eng-platform-ox", "eng-platform", "Ox")
	t.Setenv(sessionTokenEnv, token)
	t.Setenv(sessionOriginEnv, originHeadless)
	t.Setenv(launchAuthorizedEnv, "")
	if err := authorizeLaunch("sysadmin-access"); exitCodeFor(err) != exitCrossRole {
		t.Fatalf("a peer-driven seat's own launch: %v", err)
	}
	if os.Getenv(launchAuthorizedEnv) != "" {
		t.Fatalf("a refused launch left %s set", launchAuthorizedEnv)
	}
	if err := seat.c.write(frame{Type: "input", Session: "eng-platform-ox", Data: []byte("open it\r")}); err != nil {
		t.Fatalf("type: %v", err)
	}
	waitFor(t, "Kai's turn", 10*time.Second, func() bool { return authorizeLaunch("sysadmin-access") == nil })
	if got := os.Getenv(launchAuthorizedEnv); got != "sysadmin-access" {
		t.Fatalf("%s = %q, want the role the daemon allowed", launchAuthorizedEnv, got)
	}
}

func TestAnInvocationStopsWhereTheDaemonRefuses(t *testing.T) {
	document := loadRosterFixture(t)
	deps := commandDeps{
		authorize: func(string) error { return withExit(exitCrossRole, fmt.Errorf("refused")) },
	}
	_, _, _, err := resolveInvocation(context.Background(), deps, "aos", document, []string{"eng-platform", "claude"})
	if exitCodeFor(err) != exitCrossRole {
		t.Fatalf("resolveInvocation = %v, want exit %d", err, exitCrossRole)
	}
}
