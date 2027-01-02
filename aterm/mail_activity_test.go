package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// liveSeatView reads one live seat's view straight from the running daemon.
func liveSeatView(t *testing.T, rig *holdRig, name string) sessionView {
	t.Helper()
	views, _, err := listLive()
	if err != nil {
		t.Fatalf("roster: %v\n%s", err, rig.log.String())
	}
	for _, view := range views {
		if view.Name == name {
			return view
		}
	}
	t.Fatalf("no %s in %+v", name, views)
	return sessionView{}
}

// COI-6514: the daily daemon restart erased every seat's line. It comes back with the
// time the seat set it, so a client can still call it stale.
func TestAnActivityLineAndItsTimeSurviveADaemonRestart(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	_, token := mailSeat(t, "goose-evie", "goose", "Evie", "sleep 60")
	setActivityAs(t, token, "building the restart fix")
	before := liveSeatView(t, rig, "goose-evie")
	if before.Activity == "" || before.ActivityAt == nil {
		t.Fatalf("before the restart: %q at %v", before.Activity, before.ActivityAt)
	}

	rig.killDaemon(syscall.SIGTERM)
	rig.startDaemon()

	after := liveSeatView(t, rig, "goose-evie")
	if after.Activity != before.Activity || after.ActivityAt == nil || !after.ActivityAt.Equal(*before.ActivityAt) {
		t.Fatalf("after the restart: %q at %v, want %q at %v", after.Activity, after.ActivityAt, before.Activity, before.ActivityAt)
	}
}

// A cleared line leaves the file, so the next restart has none to bring back.
func TestAClearedActivityStaysClearedOverARestart(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	_, token := mailSeat(t, "goose-evie", "goose", "Evie", "sleep 60")
	setActivityAs(t, token, "busy")
	setActivityAs(t, token, "")
	if found, _ := filepath.Glob(filepath.Join(rig.dir, "hold", "goose-evie_*"+mailSuffix)); len(found) != 0 {
		t.Fatalf("a cleared line left %v", found)
	}

	rig.killDaemon(syscall.SIGTERM)
	rig.startDaemon()

	if view := liveSeatView(t, rig, "goose-evie"); view.Activity != "" || view.ActivityAt != nil {
		t.Fatalf("a cleared line came back: %q at %v", view.Activity, view.ActivityAt)
	}
}

// A file written before the field existed restores to no line.
func TestAMailFileWithNoActivityFieldRestoresToNone(t *testing.T) {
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
	if _, has := fields["activity"]; has {
		t.Fatalf("a seat that set no line wrote one: %s", raw)
	}

	rig.killDaemon(syscall.SIGTERM)
	rig.startDaemon()

	if view := liveSeatView(t, rig, "goose-evie"); view.Activity != "" || view.ActivityAt != nil {
		t.Fatalf("a file with no activity restored %q at %v", view.Activity, view.ActivityAt)
	}
}

// The file goes with the seat, and the line with it.
func TestASeatThatEndsTakesItsActivityLineWithIt(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	gate := filepath.Join(rig.dir, "gone")
	_, token := mailSeat(t, "goose-evie", "goose", "Evie", "while [ ! -f "+gate+" ]; do sleep 0.1; done")
	setActivityAs(t, token, "about to finish")
	mailFileOf(t, rig, "goose-evie")

	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the ended seat's mail file to go", 10*time.Second, func() bool {
		found, _ := filepath.Glob(filepath.Join(rig.dir, "hold", "goose-evie_*"+mailSuffix))
		return len(found) == 0
	})
}
