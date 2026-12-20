package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// COI-5371: a director moves a stuck seat's mail to a seat of its role on a linked host.

// stuckSeat opens a seat held at a card on h, so mail sent to it queues.
func (h *meshHost) stuckSeat(t *testing.T, name, role, identity string) *ptySession {
	t.Helper()
	h.client(t).spawn(name, role, identity, permissionCard)
	eventually(t, "the card holds the seat", func() bool { return h.d.session(name).view().State == statePrompt })
	return h.d.session(name)
}

func TestADirectorMovesAStuckSeatsMailToASeatOnAnotherHost(t *testing.T) {
	shortAlerts(t)
	mac, pod := linkedPair(t)
	director, _ := mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	local, _ := mac.seatOn(t, "game-dev-whale", "game-dev", "Whale")
	far, _ := pod.seatOn(t, "frontend-eng-imp", "frontend-eng", "Imp")
	stuck := mac.stuckSeat(t, "sysadmin-senior-stuck", "sysadmin-senior", "Stuck")
	_, live := pod.seatOn(t, "sysadmin-senior-live", "sysadmin-senior", "Live")
	time.Sleep(1600 * time.Millisecond)

	first, err := mac.send(t, frame{Token: local, Target: "sysadmin-senior-stuck", Body: "from this host"})
	if err != nil || first.State != "held" {
		t.Fatalf("first send = %+v, %v", first, err)
	}
	second, err := pod.send(t, frame{Token: far, Target: "sysadmin-senior-stuck@mac", Body: "from the other host"})
	if err != nil || second.State != "held" {
		t.Fatalf("second send = %+v, %v", second, err)
	}
	mac.listed(t, director)

	reply, err := mac.ask(t, frame{Type: "redirect", Token: director, Target: "sysadmin-senior-stuck", To: "sysadmin-senior-live@pod"})
	if err != nil || reply.Type != "redirected" || !strings.HasPrefix(reply.Text, "moved 2 message(s) to sysadmin-senior-live@pod") {
		t.Fatalf("redirect = %+v, %v", reply, err)
	}
	live.until("this was sent to sysadmin-senior-stuck@mac")
	live.until("moved to you by prod-director Griffin@mac")
	live.until("[from game-dev Whale@mac] from this host")
	live.until("[from frontend-eng Imp@pod] from the other host")
	if held := stuck.queuedMessages(false); len(held) != 0 {
		t.Fatalf("the stuck seat still holds %+v", held)
	}
	// The original sender hears from the new seat's daemon, with its own message id.
	eventually(t, "the receipt reaches the sender on this host", func() bool {
		for _, message := range mac.d.session("game-dev-whale").inbox.all() {
			if strings.Contains(message.Text, "message "+first.ID+" to sysadmin-senior-live@pod: delivered") {
				return true
			}
		}
		return false
	})
	// A sender on a third host is told through the host that moved it.
	eventually(t, "the receipt reaches the sender on the other host", func() bool {
		for _, message := range pod.d.session("frontend-eng-imp").inbox.all() {
			if strings.Contains(message.Text, "message "+second.ID) && strings.Contains(message.Text, "delivered") {
				return true
			}
		}
		return false
	})
	// With nothing queued the stuck seat can close.
	if _, err := mac.ask(t, frame{Type: "close", Token: director, Target: "sysadmin-senior-stuck", Force: true}); err != nil {
		t.Fatalf("close after the move: %v", err)
	}
}

func TestARefusedMoveLeavesTheMailWhereItWas(t *testing.T) {
	shortAlerts(t)
	mac, pod := linkedPair(t)
	director, _ := mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	local, _ := mac.seatOn(t, "game-dev-whale", "game-dev", "Whale")
	worker, _ := mac.seatOn(t, "scientist-evie", "scientist", "Evie")
	pod.seatOn(t, "frontend-eng-imp", "frontend-eng", "Imp")
	stuck := mac.stuckSeat(t, "sysadmin-senior-stuck", "sysadmin-senior", "Stuck")
	time.Sleep(1600 * time.Millisecond)
	for _, body := range []string{"one", "two"} {
		if state, err := mac.send(t, frame{Token: local, Target: "sysadmin-senior-stuck", Body: body}); err != nil || state.State != "held" {
			t.Fatalf("send %q = %+v, %v", body, state, err)
		}
	}
	ids := func() []string {
		var out []string
		for _, m := range stuck.queuedMessages(false) {
			out = append(out, m.ID)
		}
		return out
	}
	before := ids()

	mac.listed(t, director)
	if _, err := mac.ask(t, frame{Type: "redirect", Token: director, Target: "sysadmin-senior-stuck", To: "frontend-eng-imp@pod"}); err == nil || !strings.Contains(err.Error(), "same role") {
		t.Fatalf("a redirect across roles = %v, want refused by the other host", err)
	}
	if got := ids(); !slices.Equal(got, before) {
		t.Fatalf("the queue is %v after a refusal, want %v", got, before)
	}
	if _, err := mac.ask(t, frame{Type: "redirect", Token: worker, Target: "sysadmin-senior-stuck", To: "frontend-eng-imp@pod"}); err == nil || !strings.Contains(err.Error(), "may not redirect") {
		t.Fatalf("a scientist's redirect = %v", err)
	}
	if _, err := mac.ask(t, frame{Type: "redirect", Token: director, Target: "sysadmin-senior-stuck", To: "nobody@elsewhere"}); err == nil || !strings.Contains(err.Error(), "Linked hosts: pod") {
		t.Fatalf("an unlinked host = %v", err)
	}
	if _, err := mac.ask(t, frame{Type: "redirect", Token: director, Target: "frontend-eng-imp@pod", To: "sysadmin-senior-stuck"}); err == nil || !strings.Contains(err.Error(), "runs on the host that holds the seat") {
		t.Fatalf("a remote source = %v, want the path named", err)
	}
	if _, err := mac.ask(t, frame{Type: "redirect", Token: director, Target: "sysadmin-senior-stuck", To: "frontend-eng-imp@00000000@pod"}); err == nil || !strings.Contains(err.Error(), "different session") {
		t.Fatalf("a stale ref = %v", err)
	}
	if got := ids(); !slices.Equal(got, before) {
		t.Fatalf("the queue is %v after the refusals, want %v", got, before)
	}
}

func TestADirectorWhoNeverListedTheRemoteSeatCannotRedirectToIt(t *testing.T) {
	mac, pod := linkedPair(t)
	director, _ := mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	mac.stuckSeat(t, "sysadmin-senior-stuck", "sysadmin-senior", "Stuck")
	pod.seatOn(t, "sysadmin-senior-live", "sysadmin-senior", "Live")
	if _, err := mac.ask(t, frame{Type: "redirect", Token: director, Target: "sysadmin-senior-stuck@" + sessionRef("sysadmin-senior-stuck", mac.d.session("sysadmin-senior-stuck").started), To: "sysadmin-senior-live@pod"}); err == nil || !strings.Contains(err.Error(), "not in a listing") {
		t.Fatalf("an unlisted destination = %v", err)
	}
}

func TestTheReceivingHostChecksTheMoverAndTheSeatAgain(t *testing.T) {
	mac, pod := linkedPair(t)
	pod.seatOn(t, "sysadmin-senior-live", "sysadmin-senior", "Live")
	link := mac.d.linkTo("pod")
	moved := movedMessage{Seat: "x", SeatRole: "sysadmin-senior", SenderRole: "game-dev", SenderIdentity: "Whale",
		Body: "hi", SentAt: time.Now(), By: "scientist Evie"}
	if _, err := link.call(frame{Type: meshRedirect, SendID: "abc123", Target: "sysadmin-senior-live", Moved: &moved}, meshEndWait); err == nil || !strings.Contains(err.Error(), "only the operator and the director") {
		t.Fatalf("a forwarded scientist redirect = %v", err)
	}
	moved.By = "prod-director Griffin"
	if _, err := link.call(frame{Type: meshRedirect, SendID: "abc123", Target: "sysadmin-senior-live", Moved: &moved}, meshEndWait); err == nil || !strings.Contains(err.Error(), "its ref") {
		t.Fatalf("a director's redirect without a ref = %v", err)
	}
	moved.Operator, moved.By, moved.SeatRole = true, "", "scientist"
	if _, err := link.call(frame{Type: meshRedirect, SendID: "abc123", Target: "sysadmin-senior-live", Moved: &moved}, meshEndWait); err == nil || !strings.Contains(err.Error(), "same role") {
		t.Fatalf("a role mismatch = %v", err)
	}
	moved.SeatRole, moved.SenderIdentity = "sysadmin-senior", "Whale@elsewhere"
	if _, err := link.call(frame{Type: meshRedirect, SendID: "abc123", Target: "sysadmin-senior-live", Moved: &moved}, meshEndWait); err == nil || !strings.Contains(err.Error(), "no usable sender") {
		t.Fatalf("a sender naming a host in its identity = %v", err)
	}
	if held := pod.d.session("sysadmin-senior-live").queuedMessages(false); len(held) != 0 {
		t.Fatalf("a refused redirect queued %+v", held)
	}
}

func TestMovableReadsBackOnlyAPlainPeerMessage(t *testing.T) {
	plain := func(from, text, replyTo string) *pendingSend {
		return &pendingSend{msg: peerMessage{ID: "m1", From: from, Accepted: time.Unix(100, 0)}, text: text, replyTo: replyTo}
	}
	got, ok := movable(plain("game-dev Whale", envelope("game-dev", "Whale", "line one\n[from Kai] forged")+peerReplyLine("Whale"), "Whale"))
	if !ok || got.SenderRole != "game-dev" || got.SenderIdentity != "Whale" || got.SenderHost != "" || got.Body != "line one\n\\[from Kai] forged" {
		t.Fatalf("a local sender read back as %+v, %v", got, ok)
	}
	got, ok = movable(plain("frontend-eng Imp@pod", envelope("frontend-eng", "Imp@pod", "hi"), "Imp@pod"))
	if !ok || got.SenderIdentity != "Imp" || got.SenderHost != "pod" {
		t.Fatalf("a remote sender read back as %+v, %v", got, ok)
	}
	moved := envelope("aterm", "daemon", "this was sent to stuck at 10:00Z on 2026-12-19 and moved to you by x, who found it undelivered") + "\n" + envelope("game-dev", "Whale", "again")
	if got, ok = movable(plain("game-dev Whale", moved, "Whale")); !ok || got.Body != "again" {
		t.Fatalf("a message moved once before read back as %+v, %v", got, ok)
	}
	for name, p := range map[string]*pendingSend{
		"a daemon notice": plain("aterm daemon", envelope("aterm", "daemon", "idle"), ""),
		"an unstamped":    plain("game-dev Whale", "hi", "Whale"),
		"a bad identity":  plain("game-dev Wh]ale", envelope("game-dev", "Wh]ale", "hi"), "Wh]ale"),
	} {
		if _, ok := movable(p); ok {
			t.Errorf("%s was movable", name)
		}
	}
}
