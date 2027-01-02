package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func setAutoResumeLive(t *testing.T, name string, on bool) {
	t.Helper()
	reply, err := dialTest(t).c.request(frame{Type: "auto_resume", Session: name, AutoResume: &on})
	if err != nil || reply.AutoResume == nil || *reply.AutoResume != on {
		t.Fatalf("auto_resume %v: reply %+v, err %v", on, reply, err)
	}
}

// COI-6153: the daily daemon restart turned every seat's opt-in off.
func TestAnAutoResumeSwitchSurvivesADaemonRestart(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	mailSeat(t, "goose-evie", "goose", "Evie", "sleep 60")
	setAutoResumeLive(t, "goose-evie", true)
	if !liveSeatView(t, rig, "goose-evie").AutoResume {
		t.Fatal("the switch is not on before the restart")
	}

	rig.killDaemon(syscall.SIGTERM)
	rig.startDaemon()

	if !liveSeatView(t, rig, "goose-evie").AutoResume {
		t.Fatal("auto_resume is off after the restart")
	}
}

// Switching off leaves nothing kept, so the next restart does not bring it back.
func TestAnAutoResumeSwitchedOffStaysOffOverARestart(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	mailSeat(t, "goose-evie", "goose", "Evie", "sleep 60")
	setAutoResumeLive(t, "goose-evie", true)
	setAutoResumeLive(t, "goose-evie", false)
	if found, _ := filepath.Glob(filepath.Join(rig.dir, "hold", "goose-evie_*"+mailSuffix)); len(found) != 0 {
		t.Fatalf("a switch turned off left %v", found)
	}

	rig.killDaemon(syscall.SIGTERM)
	rig.startDaemon()

	if liveSeatView(t, rig, "goose-evie").AutoResume {
		t.Fatal("auto_resume came back on")
	}
}

// A limit event already resumed is kept with the switch, so the restarted daemon holds
// the same mark that stops a second continue for it (resumeDue).
func TestTheLimitEventAlreadyResumedIsKeptOverARestart(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	mailSeat(t, "goose-evie", "goose", "Evie", "sleep 60")
	setAutoResumeLive(t, "goose-evie", true)
	rig.killDaemon(syscall.SIGTERM)

	path := mailFileOf(t, rig, "goose-evie")
	mail, err := readMail(path)
	if err != nil {
		t.Fatal(err)
	}
	fired := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	mail.ResumedFor = &fired
	if err := writeMail(path, mail); err != nil {
		t.Fatal(err)
	}
	rig.startDaemon()

	kept, err := readMail(mailFileOf(t, rig, "goose-evie"))
	if err != nil || !kept.AutoResume || kept.ResumedFor == nil || !kept.ResumedFor.Equal(fired) {
		t.Fatalf("after the restart: %+v, err %v, want the switch on and resumed_for %v", kept, err, fired)
	}
	if resumeDue(true, &limitView{Until: &fired, Over: true}, *kept.ResumedFor) {
		t.Fatal("the restored mark would resume the same limit event again")
	}
}

// A file written before the fields existed restores to a switch that is off.
func TestAMailFileWithNoAutoResumeFieldsRestoresToOff(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	_, senderToken := mailSeat(t, "prod-director-owl", "prod-director", "Owl", "sleep 60")
	mailSeat(t, "goose-evie", "goose", "Evie", "sleep 60")
	if state := sendAs(t, senderToken, "goose-evie", "waiting"); state.State != "queued" {
		t.Fatalf("state = %+v, want queued", state)
	}
	raw, err := os.ReadFile(mailFileOf(t, rig, "goose-evie"))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"auto_resume", "resumed_for"} {
		if _, has := fields[key]; has {
			t.Fatalf("a seat that never opted in wrote %s: %s", key, raw)
		}
	}

	rig.killDaemon(syscall.SIGTERM)
	rig.startDaemon()

	if liveSeatView(t, rig, "goose-evie").AutoResume {
		t.Fatal("a file with no auto_resume restored it on")
	}
}
