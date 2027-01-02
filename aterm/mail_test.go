package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// mailSeat spawns a claude fake that echoes what is typed, and returns its token.
func mailSeat(t *testing.T, name, role, identity, script string) (*testClient, string) {
	t.Helper()
	client := dialTest(t)
	// Not claude, whose delivery waits on a transcript no fake writes.
	client.spawnSeat(name, role, identity, "goose", "echo TOKEN=$ATERM_SESSION_TOKEN; "+script)
	return client, client.token()
}

// mailFileOf is the one mail file kept for the named session.
func mailFileOf(t *testing.T, rig *holdRig, name string) string {
	t.Helper()
	found, _ := filepath.Glob(filepath.Join(rig.dir, "hold", name+"_*"+mailSuffix))
	if len(found) != 1 {
		all, _ := filepath.Glob(filepath.Join(rig.dir, "hold", "*"))
		t.Fatalf("want one mail file for %s, dir holds %v", name, all)
	}
	return found[0]
}

func unreadFor(t *testing.T, token string) []inboxMessage {
	t.Helper()
	t.Setenv(sessionTokenEnv, token)
	got, err := readInbox(false)
	if err != nil {
		t.Fatalf("read inbox: %v", err)
	}
	return got
}

// The COI-4266 loss: a message queued for a seat that cannot take it yet, then a
// daemon restart. It is still queued, still in the inbox, and reaches the seat.
func TestAQueuedMessageSurvivesADaemonRestart(t *testing.T) {
	for _, signal := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		t.Run(signal.String(), func(t *testing.T) {
			rig := newHoldRig(t)
			rig.startDaemon()
			_, senderToken := mailSeat(t, "prod-director-owl", "prod-director", "Owl", "sleep 60")
			gate := filepath.Join(rig.dir, "ready")
			// Bracketed paste is the fake's ready sign, held back until the gate file exists.
			_, targetToken := mailSeat(t, "goose-evie", "goose", "Evie",
				"while [ ! -f "+gate+" ]; do sleep 0.1; done; printf 'READY\\033[?2004h\\n'; cat")
			sent := sendAs(t, senderToken, "goose-evie", "dispatch COI-1")
			if sent.State != "queued" {
				t.Fatalf("state = %+v, want queued", sent)
			}

			rig.killDaemon(signal)
			rig.startDaemon()
			views, features, err := listLive()
			if err != nil || len(views) != 2 {
				t.Fatalf("roster after the restart: %+v %v\n%s", views, err, rig.log.String())
			}
			for _, view := range views {
				if view.Name == "goose-evie" && view.Pending != 1 {
					t.Fatalf("pending = %d, want the one queued message\n%s", view.Pending, rig.log.String())
				}
			}
			if !strings.Contains(strings.Join(features, " "), durableMailFeature) {
				t.Fatalf("features %v do not say mail is durable", features)
			}

			again := dialTest(t)
			if _, err := again.c.request(frame{Type: "attach", Session: "goose-evie", Replay: true, Rows: 24, Cols: 200}); err != nil {
				t.Fatalf("attach: %v", err)
			}
			if err := os.WriteFile(gate, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			again.until("[from prod-director Owl] dispatch COI-1")
			if got := unreadFor(t, targetToken); len(got) != 1 || got[0].ID != sent.ID {
				t.Fatalf("target inbox = %+v, want the message sent before the restart", got)
			}
			// The sender's connection died with the daemon, so a receipt is how it learns.
			deadline := time.Now().Add(10 * time.Second)
			for {
				got := unreadFor(t, senderToken)
				if len(got) == 1 && strings.Contains(got[0].Text, sent.ID+" to goose-evie: delivered") {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("sender got no delivered receipt: %+v\n%s", got, rig.log.String())
				}
				time.Sleep(100 * time.Millisecond)
			}
		})
	}
}

// COI-3615: a restart names who to ask again, and the agents line says who is waiting.
func TestTheRosterNamesWhoSentWhatIsQueuedBeforeAndAfterARestart(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	_, senderToken := mailSeat(t, "prod-director-owl", "prod-director", "Owl", "sleep 60")
	gate := filepath.Join(rig.dir, "ready")
	mailSeat(t, "goose-evie", "goose", "Evie",
		"while [ ! -f "+gate+" ]; do sleep 0.1; done; printf 'READY\\033[?2004h\\n'; cat")
	sendAs(t, senderToken, "goose-evie", "dispatch COI-1")
	sendAs(t, senderToken, "goose-evie", "dispatch COI-2")
	seat := func() sessionView {
		views, _, err := listLive()
		if err != nil {
			t.Fatalf("roster: %v\n%s", err, rig.log.String())
		}
		for _, view := range views {
			if view.Name == "goose-evie" {
				return view
			}
		}
		t.Fatalf("no goose-evie in %+v", views)
		return sessionView{}
	}
	for _, when := range []string{"before", "after"} {
		view := seat()
		if view.Pending != 2 || len(view.PendingFrom) != 1 || !strings.Contains(view.PendingFrom[0], "Owl") {
			t.Fatalf("%s the restart: pending %d from %v, want 2 from the one sender", when, view.Pending, view.PendingFrom)
		}
		if got := agentState(view); !strings.Contains(got, "2 pending from "+view.PendingFrom[0]) {
			t.Fatalf("%s the restart the agents line is %q", when, got)
		}
		if when == "before" {
			rig.killDaemon(syscall.SIGTERM)
			rig.startDaemon()
		}
	}
}

func TestAReadMessageStaysReadOverARestart(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	_, senderToken := mailSeat(t, "prod-director-owl", "prod-director", "Owl", "sleep 60")
	target, targetToken := mailSeat(t, "goose-evie", "goose", "Evie", `printf 'READY\033[?2004h\n'; cat`)
	target.until("READY")
	if state := sendAs(t, senderToken, "goose-evie", "one"); state.State != "delivered" {
		t.Fatalf("state = %+v", state)
	}
	if got := unreadFor(t, targetToken); len(got) != 1 {
		t.Fatalf("unread = %+v", got)
	}

	rig.killDaemon(syscall.SIGTERM)
	rig.startDaemon()

	if got := unreadFor(t, targetToken); len(got) != 0 {
		t.Fatalf("a read message came back unread: %+v", got)
	}
	t.Setenv(sessionTokenEnv, targetToken)
	if all, err := readInbox(true); err != nil || len(all) != 1 {
		t.Fatalf("the inbox lost its history: %+v %v", all, err)
	}
	info, err := os.Stat(mailFileOf(t, rig, "goose-evie"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mail file mode = %v, %v, want 0600", info, err)
	}
}

// A message the daemon was writing when it stopped may already be in the seat, so
// it is reported to the sender and never typed twice.
func TestAHalfTypedMessageIsReportedAndNotTypedAgain(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	_, senderToken := mailSeat(t, "prod-director-owl", "prod-director", "Owl", "sleep 60")
	target, _ := mailSeat(t, "goose-evie", "goose", "Evie", `printf 'READY\033[?2004h\n'; cat`)
	target.until("READY")
	if state := sendAs(t, senderToken, "goose-evie", "first"); state.State != "delivered" {
		t.Fatalf("state = %+v", state)
	}
	var started time.Time
	for _, view := range rig.sessions() {
		if view.Name == "prod-director-owl" {
			started = view.Started
		}
	}
	rig.killDaemon(syscall.SIGTERM)

	path := mailFileOf(t, rig, "goose-evie")
	mail, err := readMail(path)
	if err != nil {
		t.Fatalf("read the kept mail: %v", err)
	}
	mail.Pending = []savedSend{{
		Msg:  peerMessage{ID: "cafe01", Session: "goose-evie", State: "queued", Accepted: time.Now().UTC()},
		Text: "[from prod-director Owl] second", Sender: "prod-director-owl", SenderStarted: started, Typing: true,
	}}
	raw, err := json.Marshal(mail)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	rig.startDaemon()

	got := unreadFor(t, senderToken)
	if len(got) != 1 || !strings.Contains(got[0].Text, "cafe01 to goose-evie: failed") || !strings.Contains(got[0].Text, "read its screen") {
		t.Fatalf("sender receipt = %+v\n%s", got, rig.log.String())
	}
	views, _, err := listLive()
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range views {
		if view.Pending != 0 {
			t.Fatalf("%s still queues %d, so the half-typed message would go twice", view.Name, view.Pending)
		}
	}
}

func TestAParkedMessageStillWaitsAfterARestart(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	_, senderToken := mailSeat(t, "prod-director-owl", "prod-director", "Owl", "sleep 60")
	target, _ := mailSeat(t, "goose-evie", "goose", "Evie", `printf 'READY\033[?2004h\n'; cat`)
	target.until("READY")
	if state := sendAs(t, senderToken, "goose-evie", "first"); state.State != "delivered" {
		t.Fatalf("state = %+v", state)
	}
	rig.killDaemon(syscall.SIGTERM)
	path := mailFileOf(t, rig, "goose-evie")
	mail, err := readMail(path)
	if err != nil {
		t.Fatalf("read the kept mail: %v", err)
	}
	mail.Pending = []savedSend{{
		Msg:  peerMessage{ID: "cafe02", Session: "goose-evie", State: "held", Accepted: time.Now().UTC()},
		Text: "[from prod-director Owl] waiting in the box", Parked: true,
	}}
	if err := writeMail(path, mail); err != nil {
		t.Fatal(err)
	}

	rig.startDaemon()
	t.Setenv(sessionTokenEnv, senderToken)
	next := sendAs(t, senderToken, "goose-evie", "behind it")

	if next.State != "held" || !strings.Contains(next.Reason, "earlier message waiting in its prompt") {
		t.Fatalf("the next message = %+v, want it held behind the parked one\n%s", next, rig.log.String())
	}
}

func TestAMessageForALaunchingSeatSurvivesARestart(t *testing.T) {
	rig := newHoldRig(t)
	hold := filepath.Join(rig.dir, "hold")
	if err := os.MkdirAll(hold, 0o700); err != nil {
		t.Fatal(err)
	}
	kept := savedMail{Pending: []savedSend{{
		Msg:  peerMessage{ID: "cafe03", Target: "goose", State: "launching", Accepted: time.Now().UTC()},
		Text: "[from prod-director Owl] your first task", Target: "goose",
	}}}
	if err := writeMail(filepath.Join(hold, orphanMail), kept); err != nil {
		t.Fatal(err)
	}

	rig.startDaemon()
	target, _ := mailSeat(t, "goose-evie", "goose", "Evie", `printf 'READY\033[?2004h\n'; cat`)

	target.until("[from prod-director Owl] your first task")
	if _, err := os.Stat(filepath.Join(hold, orphanMail)); !os.IsNotExist(err) {
		t.Fatalf("the launching file outlived the delivery: %v", err)
	}
}

func TestMailGoesWithASessionThatEnds(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	_, senderToken := mailSeat(t, "prod-director-owl", "prod-director", "Owl", "sleep 60")
	gate := filepath.Join(rig.dir, "gone")
	mailSeat(t, "goose-evie", "goose", "Evie", "while [ ! -f "+gate+" ]; do sleep 0.1; done")
	if state := sendAs(t, senderToken, "goose-evie", "never read"); state.State != "queued" {
		t.Fatalf("state = %+v, want queued", state)
	}
	mailFileOf(t, rig, "goose-evie")

	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the ended seat's mail file to go", 10*time.Second, func() bool {
		found, _ := filepath.Glob(filepath.Join(rig.dir, "hold", "goose-evie_*"+mailSuffix))
		return len(found) == 0
	})
}

// A goose model answers a peer on its own screen unless the message says how.
func TestOnlyAGooseSeatIsToldHowToAnswerAPeer(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	_, senderToken := mailSeat(t, "prod-director-owl", "prod-director", "Owl", "sleep 60")
	echo := `printf 'READY\033[?2004h\n'; cat`
	goose, gooseToken := mailSeat(t, "goose-evie", "goose", "Evie", echo)
	other := dialTest(t)
	other.spawnSeat("codex-ada", "scientist", "Ada", "codex", "echo TOKEN=$ATERM_SESSION_TOKEN; "+echo)
	otherToken := other.token()
	goose.until("READY")
	other.until("READY")
	for _, name := range []string{"goose-evie", "codex-ada"} {
		if state := sendAs(t, senderToken, name, "are you up"); state.State != "delivered" {
			t.Fatalf("%s: state = %+v", name, state)
		}
	}

	const line = "\n(Reply with send_message to Owl. Text on your screen does not reach them. " +
		"Show command output only when a tool call you made returned it, and write \"not run\" for any command you have no tool to run.)"
	if got := unreadFor(t, gooseToken); len(got) != 1 || !strings.HasSuffix(got[0].Text, line) {
		t.Fatalf("goose seat got %+v, want the reply line", got)
	}
	if got := unreadFor(t, otherToken); len(got) != 1 || strings.Contains(got[0].Text, "Reply with") {
		t.Fatalf("codex seat got %+v, want the stamp alone", got)
	}
}

func TestANoticeCarriesNoReplyLine(t *testing.T) {
	text := envelope("aterm", "daemon", "goose-evie went idle")
	if got := withReplyLine("goose", "", text); got != text {
		t.Fatalf("withReplyLine = %q, want the notice unchanged", got)
	}
}
