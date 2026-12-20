package main

import (
	"strings"
	"testing"
	"time"
)

// ticker is a seat in a long tool loop: it prints until it reads Esc, then says so
// and shows every byte typed after it, as a prompt would take the next message.
const ticker = `exec bash -c "printf '\\033[?2004h'; stty raw -echo; echo READY; ` +
	`while :; do echo tick; if read -rsn1 -t0.2 k && [ \"\$k\" = \$'\\033' ]; then break; fi; done; ` +
	`echo Interrupted; exec cat -v"`

// deaf is a busy seat that never reads its input, so Esc changes nothing.
const deaf = `printf '\033[?2004h'; stty raw -echo; echo READY; while :; do echo tick; sleep 0.2; done`

func (r *clearRig) interrupt(token, target, body string) (frame, error) {
	if _, err := r.tc.c.request(frame{Type: "list", Token: token}); err != nil {
		r.t.Fatalf("list as the caller: %v", err)
	}
	return r.tc.c.request(frame{Type: "send", Token: token, Target: target, Body: body, Interrupt: true})
}

func (r *clearRig) busy(name string) {
	r.t.Helper()
	waitFor(r.t, name+" to be ready and busy", 8*time.Second, func() bool {
		status, _ := sessionStatusOf(name, 0)
		return status.State == stateBusy && status.Ready
	})
}

func TestAnInterruptingSendStopsTheTurnAndTheMessageIsTheNextPrompt(t *testing.T) {
	rig := newClearRig(t)
	target := rig.target("stop-busy", "claude", ticker)
	rig.busy("stop-busy")
	reply, err := rig.interrupt(rig.director, "stop-busy", "stand down")
	if err != nil || reply.Message == nil {
		t.Fatalf("an interrupting send from the director: %+v %v", reply, err)
	}
	target.until("Interrupted")
	target.until("stand down")
	out := target.output.String()
	if strings.Index(out, "Interrupted") > strings.Index(out, "stand down") {
		t.Fatalf("the message must land after the interrupt: %q", out)
	}
}

func TestAPlainSendLeavesABusyTurnRunning(t *testing.T) {
	rig := newClearRig(t)
	target := rig.target("plain-busy", "claude", ticker)
	rig.busy("plain-busy")
	if _, err := rig.tc.c.request(frame{Type: "list", Token: rig.director}); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.tc.c.request(frame{Type: "send", Token: rig.director, Target: "plain-busy", Body: "when you can"}); err != nil {
		t.Fatalf("plain send: %v", err)
	}
	time.Sleep(time.Second)
	if strings.Contains(target.output.String(), "Interrupted") {
		t.Fatalf("a plain send must not stop the turn: %q", target.output.String())
	}
}

func TestAnInterruptIsRefusedForWhoMayNotAndWhatItMustNot(t *testing.T) {
	rig := newClearRig(t)
	target := rig.target("stop-refuse", "claude", ticker)
	rig.busy("stop-refuse")
	rig.target("stop-prompt", "claude", `printf '\033[?2004h'; stty raw -echo; echo READY; printf 'Do you want to proceed?\r\n1. Yes\r\nEsc to cancel\r\n'; exec cat -v`)
	waitFor(t, "a prompt state", 8*time.Second, func() bool {
		status, err := sessionStatusOf("stop-prompt", 0)
		return err == nil && status.State == statePrompt
	})
	cases := []struct{ name, token, target, want string }{
		{"a peer of another role", rig.peer, "stop-refuse", "may not interrupt"},
		{"a seat on a prompt", rig.director, "stop-prompt", "sits on a prompt"},
		{"no live seat", rig.director, "nobody-here", "no live session"},
	}
	for _, c := range cases {
		if _, err := rig.interrupt(c.token, c.target, "stop"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want a refusal naming %q, got %v", c.name, c.want, err)
		}
	}
	for _, opts := range []frame{{New: true}, {Launch: true}} {
		opts.Type, opts.Token, opts.Target, opts.Body, opts.Interrupt = "send", rig.director, "frontend-eng", "stop", true
		if _, err := rig.tc.c.request(opts); err == nil || !strings.Contains(err.Error(), "live seat on this host") {
			t.Errorf("--new and --launch have no live seat to stop: %v", err)
		}
	}
	time.Sleep(time.Second)
	if strings.Contains(target.output.String(), "Interrupted") {
		t.Fatalf("a refused interrupt must leave the turn alone: %q", target.output.String())
	}
}

func TestAnInterruptASeatDoesNotObeyFailsLoudAndSendsNothing(t *testing.T) {
	old := interruptWait
	interruptWait = 600 * time.Millisecond
	t.Cleanup(func() { interruptWait = old })
	rig := newClearRig(t)
	rig.target("stop-deaf", "claude", deaf)
	rig.busy("stop-deaf")
	if _, err := rig.interrupt(rig.director, "stop-deaf", "stop"); err == nil || !strings.Contains(err.Error(), "still busy") {
		t.Fatalf("a seat that stays busy should fail the send: %v", err)
	}
	if status, _ := sessionStatusOf("stop-deaf", 0); status.Pending != 0 {
		t.Fatalf("nothing should be queued behind a failed interrupt: %+v", status)
	}
}
