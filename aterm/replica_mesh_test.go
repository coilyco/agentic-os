package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// notesOn reads a host's notes as a client attaching there is handed them.
func notesOn(t *testing.T, h *meshHost) []noteRecord {
	t.Helper()
	c := h.client(t).c
	if _, err := c.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
		t.Fatal(err)
	}
	return *nextFrame(t, c, "notes").Notes
}

func TestANoteReadsAndDismissesFromAPeerWhileItsHostDaemonIsStopped(t *testing.T) {
	mac, pod := linkedPair(t)
	token, _ := pod.seatOn(t, "scientist-evie", "scientist", "Evie")
	reply, err := pod.client(t).c.request(frame{Type: "send_note", Token: token, Text: "Rotate the eco password."})
	if err != nil || reply.NoteID == "" {
		t.Fatalf("send_note on the pod = %+v, %v", reply, err)
	}
	eventually(t, "the Mac holds the pod's note", func() bool { return len(mac.d.notes.snapshot()) == 1 })

	// The pod's daemon stops. Its note is read, and put away, from the Mac.
	pod.d.mesh.closeAll()
	pod.d.endAll()
	notes := notesOn(t, mac)
	if len(notes) != 1 || notes[0].ID != reply.NoteID || notes[0].Identity != "Evie" || notes[0].Text != "Rotate the eco password." {
		t.Fatalf("a client on the Mac reads %+v, want the pod's note whole", notes)
	}
	answer, err := mac.client(t).c.request(frame{Type: "note_dismiss", NoteID: reply.NoteID})
	if err != nil || len(*answer.Notes) != 0 {
		t.Fatalf("note_dismiss on the Mac = %+v, %v", answer, err)
	}
	if left := notesOn(t, mac); len(left) != 0 {
		t.Fatalf("the Mac still shows %+v after the dismissal", left)
	}
}

func TestADismissalMadeWhileTheLinkWasDownReachesTheOtherHostOnReconnect(t *testing.T) {
	mac, pod := linkedPair(t)
	token, _ := pod.seatOn(t, "scientist-evie", "scientist", "Evie")
	var ids []string
	for _, text := range []string{"first", "second"} {
		reply, err := pod.client(t).c.request(frame{Type: "send_note", Token: token, Text: text})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, reply.NoteID)
		// The ten-second gap per seat is a send rule, not the set's.
		pod.d.notifyMu.Lock()
		delete(pod.d.notifyLast, "note:scientist-evie")
		pod.d.notifyMu.Unlock()
	}
	eventually(t, "the Mac holds both notes", func() bool { return len(mac.d.notes.snapshot()) == 2 })

	mac.d.mesh.closeAll()
	eventually(t, "the pod lost the link", func() bool { return pod.d.mesh.link("mac") == nil })
	if _, err := mac.client(t).c.request(frame{Type: "note_dismiss", NoteID: ids[0]}); err != nil {
		t.Fatal(err)
	}
	if got := pod.d.notes.snapshot(); len(got) != 2 {
		t.Fatalf("the pod heard of a dismissal over a dropped link: %+v", got)
	}

	mac.sweep(t)
	eventually(t, "the pod learns of the dismissal when the link returns", func() bool {
		got := pod.d.notes.snapshot()
		return len(got) == 1 && got[0].ID == ids[1]
	})
}

func TestAWidgetDrawsFromAPeerWhileItsHostDaemonIsStoppedAndIsRemovedThere(t *testing.T) {
	mac, pod := linkedPair(t)
	seat := fakeSeat(pod.d, "scientist-evie", "scientist")
	// A fake seat has no process, so the daemon's cleanup would signal the test's own group.
	t.Cleanup(func() { endSeat(pod.d, seat) })
	id, err := pod.d.saveWidget(seat, "", []byte(pushWidget))
	if err != nil {
		t.Fatal(err)
	}
	if err := pod.d.setWidgetData(seat, id, []byte(`{"open":"7"}`)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the Mac holds the pod's widget with its data", func() bool {
		views := mac.d.widgetViews(nil)
		return len(views) == 1 && string(views[0].Data) == `{"open":"7"}`
	})

	pod.d.mesh.closeAll()
	c := mac.client(t).c
	if _, err := c.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
		t.Fatal(err)
	}
	views := *nextFrame(t, c, "widgets").Widgets
	if len(views) != 1 || views[0].ID != id || views[0].Host != "pod" || !views[0].SeatEnded || string(views[0].Data) != `{"open":"7"}` {
		t.Fatalf("a client on the Mac is handed %+v, want the pod's widget with its data, ended", views)
	}
	if own := mac.d.ownWidgetViews(nil); len(own) != 0 {
		t.Fatalf("the Mac must not take the copy for its own widget: %+v", own)
	}

	if _, err := mac.client(t).c.request(frame{Type: "widget_remove", WidgetID: id}); err != nil {
		t.Fatal(err)
	}
	if left := mac.d.widgetViews(nil); len(left) != 0 {
		t.Fatalf("the Mac still draws %+v after the removal", left)
	}
	mac.sweep(t)
	eventually(t, "the pod drops the widget its peer removed", func() bool { return len(pod.d.ownWidgetViews(nil)) == 0 })
}

func TestAFeedbackReportIsFiledFromAPeerWhenItsHostStaysDown(t *testing.T) {
	grace, watch := feedbackTakeover, feedbackWatch
	t.Cleanup(func() { feedbackTakeover, feedbackWatch = grace, watch })
	feedbackTakeover = 0
	mac, pod := linkedPair(t)
	mac.d.feedbackDir = filepath.Join(t.TempDir(), "feedback")
	pod.d.feedbackDir = filepath.Join(t.TempDir(), "feedback")
	id := "20261227-031200-abc123"
	dir := filepath.Join(pod.d.feedbackDir, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	shot := append([]byte("\x89PNG\r\n\x1a\n"), []byte("screenshot bytes")...)
	if err := os.WriteFile(filepath.Join(dir, "image-1.png"), shot, 0o600); err != nil {
		t.Fatal(err)
	}
	report := feedbackReport{ID: id, Received: "2026-12-27T03:12:00Z", Text: "the stack clips", Images: []string{"image-1.png"}}
	if err := writeReport(dir, &report); err != nil {
		t.Fatal(err)
	}
	pod.d.publishFeedback("pod", &report)

	kept := filepath.Join(mac.d.feedbackDir, "..", feedbackPeersDir, "pod", id)
	eventually(t, "the Mac keeps the pod's report and screenshot", func() bool {
		got, err := os.ReadFile(filepath.Join(kept, "image-1.png"))
		return err == nil && bytes.Equal(got, shot)
	})

	// The pod stays down, and a frontend-eng seat on the Mac is handed its report.
	pod.d.mesh.closeAll()
	eventually(t, "the Mac lost the link", func() bool { return mac.d.mesh.link("pod") == nil })
	_, seat := mac.seatOn(t, "frontend-eng-pia", "frontend-eng", "Pia")
	mac.d.takeOverFeedback(time.Now())
	seat.until("Feedback " + id)
	seat.until("the stack clips")
	eventually(t, "the Mac marks the report taken", func() bool {
		for _, held := range mac.d.reports() {
			if held.Report.ID == id && held.Report.Handed != "" && held.Report.Seat == "frontend-eng-pia" {
				return true
			}
		}
		return false
	})

	// When the pod returns it learns the report was handed, and does not hand it again.
	mac.sweep(t)
	eventually(t, "the pod's own record says it was handed", func() bool {
		raw, _ := os.ReadFile(filepath.Join(dir, feedbackReportFile))
		var local feedbackReport
		return json.Unmarshal(raw, &local) == nil && local.Handed != ""
	})
}

func TestAPeerCannotAskForAFileOutsideAReportsScreenshots(t *testing.T) {
	_, pod := linkedPair(t)
	pod.d.feedbackDir = filepath.Join(t.TempDir(), "feedback")
	if err := os.MkdirAll(pod.d.feedbackDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pod.d.feedbackDir, "..", "secret.png"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, ask := range []frame{
		{Record: "../feedback", Name: "report.json"},
		{Record: "20261227-031200-abc123", Name: "../../secret.png"},
		{Record: "20261227-031200-abc123", Name: "report.json"},
		{Record: "20261227-031200-abc123", Name: "image-1.png"},
	} {
		if reply := pod.d.meshFeedbackServed(ask); reply.Error == "" || len(reply.Data) != 0 {
			t.Fatalf("%+v was served: %+v", ask, reply)
		}
	}
}
