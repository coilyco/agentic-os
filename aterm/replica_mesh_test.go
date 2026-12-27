package main

import (
	"testing"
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
