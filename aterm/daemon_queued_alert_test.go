package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// COI-4917: mail queued behind a card reaches Kai, and again while it waits.

// cardSeat is a seat that has stood at a card since `since`, holding the given mail.
func cardSeat(role string, since time.Time, mail ...peerMessage) *ptySession {
	s := &ptySession{name: role + "-stuck", role: role, identity: "Stuck", stateNow: statePrompt, stateSince: since}
	for _, message := range mail {
		s.pending = append(s.pending, &pendingSend{msg: message})
	}
	return s
}

func shortAlerts(t *testing.T) {
	t.Helper()
	settle, every := alertSettle, blockedEvery
	t.Cleanup(func() { alertSettle, blockedEvery = settle, every })
	alertSettle, blockedEvery = 200*time.Millisecond, 50*time.Millisecond
}

func alertDaemon(t *testing.T) *daemon {
	t.Helper()
	return &daemon{roster: flaggedRoster(t, "prod-director")}
}

func TestPressingMailBehindACardAlertsForAnyRole(t *testing.T) {
	d := alertDaemon(t)
	now := time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)
	due := time.Date(2026, 12, 14, 16, 31, 0, 0, time.UTC)
	s := cardSeat("sysadmin-senior", now.Add(-2*time.Minute),
		peerMessage{From: "game-dev Upbeat Whale", Accepted: now.Add(-time.Minute)},
		peerMessage{From: "eng-platform Beetle", Urgent: true, Deadline: &due, Accepted: now.Add(-time.Second)})

	title, body := d.queuedAlert(s, now)
	if title != "Stuck is waiting at a card" {
		t.Fatalf("title = %q", title)
	}
	if want := "Deadline 16:31Z. 2 queued, 1 urgent, from Upbeat Whale, Beetle. Card up 2m."; body != want {
		t.Fatalf("body = %q, want %q", body, want)
	}
}

func TestPressingMailRepeatsOnABackoff(t *testing.T) {
	d := alertDaemon(t)
	start := time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)
	s := cardSeat("sysadmin-senior", start.Add(-time.Minute), peerMessage{From: "a b", Urgent: true, Accepted: start})

	var alerted []time.Duration
	for passed := time.Duration(0); passed <= 3*time.Hour; passed += time.Minute {
		if title, _ := d.queuedAlert(s, start.Add(passed)); title != "" {
			alerted = append(alerted, passed)
		}
	}
	want := []time.Duration{0, 10 * time.Minute, 40 * time.Minute, 100 * time.Minute, 160 * time.Minute}
	if !slices.Equal(alerted, want) {
		t.Fatalf("alerted at %v, want %v", alerted, want)
	}
}

func TestANewPressingMessageAlertsAtOnce(t *testing.T) {
	d := alertDaemon(t)
	now := time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)
	s := cardSeat("sysadmin-senior", now.Add(-time.Minute), peerMessage{From: "a b", Urgent: true, Accepted: now})
	d.queuedAlert(s, now)

	later := now.Add(2 * time.Minute)
	if title, _ := d.queuedAlert(s, later); title != "" {
		t.Fatal("the same mail alerted again after 2 minutes")
	}
	s.pending = append(s.pending, &pendingSend{msg: peerMessage{From: "c d", Urgent: true, Accepted: later}})
	if title, _ := d.queuedAlert(s, later); title == "" {
		t.Fatal("a second urgent message did not alert")
	}
}

func TestOrdinaryMailAlertsOnlyForACoordinatorAndOnlyAfterTheFirstGap(t *testing.T) {
	d := alertDaemon(t)
	now := time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)
	mail := peerMessage{From: "game-dev Whale", Accepted: now}
	for _, test := range []struct {
		role  string
		stood time.Duration
		want  bool
	}{
		{"prod-director", 9 * time.Minute, false},
		{"prod-director", 10 * time.Minute, true},
		{"eng-platform", 5 * time.Hour, false},
	} {
		title, _ := d.queuedAlert(cardSeat(test.role, now.Add(-test.stood), mail), now)
		if got := title != ""; got != test.want {
			t.Errorf("%s after %s alerted = %t, want %t", test.role, test.stood, got, test.want)
		}
	}
}

func TestNoAlertWithNothingQueuedNoCardOrSomeoneAtTheKeys(t *testing.T) {
	d := alertDaemon(t)
	now := time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)
	urgent := peerMessage{From: "a b", Urgent: true, Accepted: now}

	empty := cardSeat("prod-director", now.Add(-time.Hour))
	composed := cardSeat("prod-director", now.Add(-time.Hour), urgent)
	composed.pending[0].human = true
	working := cardSeat("prod-director", now.Add(-time.Hour), urgent)
	working.stateNow = stateBusy
	typing := cardSeat("prod-director", now.Add(-time.Hour), urgent)
	typing.lastInput = now.Add(-time.Second)
	fresh := cardSeat("prod-director", now.Add(-time.Second), urgent)
	for name, s := range map[string]*ptySession{"empty": empty, "composed": composed, "working": working, "typing": typing, "fresh": fresh} {
		if title, _ := d.queuedAlert(s, now); title != "" {
			t.Errorf("%s alerted %q", name, title)
		}
	}
}

func TestAPassedDeadlineSaysSoAndTheBodyKeepsItsBound(t *testing.T) {
	now := time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC)
	due := time.Date(2026, 12, 14, 16, 31, 0, 0, time.UTC)
	mail := queuedMail{count: 9, urgent: 9, due: due, from: []string{strings.Repeat("Long Name ", 9), "B", "C", "D"}}
	body := alertBody(mail, 2*time.Hour+5*time.Minute, now)
	if !strings.HasPrefix(body, "Deadline Dec 14 16:31Z passed. 9 queued, 9 urgent") || len([]rune(body)) > maxNotifyBody {
		t.Fatalf("body = %q", body)
	}
}

// The whole path: a send marked urgent to a seat at a real card reaches the clients.
func TestAnUrgentSendToASeatAtACardNotifies(t *testing.T) {
	shortAlerts(t)
	notifyRoster(t, "prod-director")
	testDaemon(t)
	client := subscribed(t)
	sender := dialTest(t)
	sender.spawn("game-dev-whale", "game-dev", "Whale", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 30`)
	dialTest(t).spawn("sysadmin-senior-stuck", "sysadmin-senior", "Stuck", permissionCard)

	reply, err := dialTest(t).c.request(frame{Type: "send", Token: sender.token(), Target: "sysadmin-senior-stuck", Body: "gate", Urgent: true})
	if err != nil || reply.Message == nil || !reply.Message.Urgent {
		t.Fatalf("send = %+v, %v, want an urgent message back", reply.Message, err)
	}
	event := nextFrame(t, client, "notify").Notify
	if event.Session != "sysadmin-senior-stuck" || !strings.Contains(event.Body, "1 queued, 1 urgent, from Whale.") {
		t.Fatalf("notify = %+v", event)
	}
}

// The marks cross a mesh link, and the peer that read them is not reported as too old.
func TestAnUrgentSendKeepsItsMarksAcrossHosts(t *testing.T) {
	mac, pod := linkedPair(t)
	due := time.Date(2030, 1, 2, 16, 31, 0, 0, time.UTC)
	scientist, _ := mac.seatOn(t, "scientist-evie", "scientist", "Evie")
	pod.seatOn(t, "frontend-eng-imp", "frontend-eng", "Imp")
	message, err := mac.send(t, frame{Token: scientist, Target: "frontend-eng-imp@pod", Body: "gate", Urgent: true, Deadline: &due})
	if err != nil || !message.Urgent || message.Deadline == nil || !message.Deadline.Equal(due) || strings.Contains(message.Reason, "predates") {
		t.Fatalf("send = %+v, %v", message, err)
	}
	// The delivery logs after the director shows it, and must finish inside the test.
	eventually(t, "the message is delivered", func() bool {
		s := pod.d.session("frontend-eng-imp")
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.sending == nil && len(s.pending) == 0
	})
}
