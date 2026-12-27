package main

import (
	"strings"
	"testing"
	"time"
)

// A bare name a linked host shares reached the local seat unseen (COI-5521, COI-5529).
func TestMeshRefusesASharedNameOnTheVerbsThatTakeOne(t *testing.T) {
	mac, pod := linkedPair(t)
	mac.seatOn(t, "eng-platform-hearty-beetle", "eng-platform", "Hearty Beetle")
	pod.seatOn(t, "eng-platform-hearty-beetle", "eng-platform", "Hearty Beetle")
	pod.seatOn(t, "eng-platform-keen-beetle", "eng-platform", "Keen Beetle")
	eventually(t, "the pod sees the Mac's seat", func() bool { return len(pod.d.remoteSeats()) > 0 })
	time.Sleep(1600 * time.Millisecond)

	asks := map[string]frame{
		"status":        {Type: "status", Target: "hearty-beetle"},
		"close":         {Type: "close", Target: "hearty-beetle"},
		"drop":          {Type: "drop", Target: "hearty-beetle"},
		"clear":         {Type: "clear", Target: "hearty-beetle"},
		"redirect from": {Type: "redirect", Target: "hearty-beetle", To: "keen-beetle"},
		"redirect to":   {Type: "redirect", Target: "keen-beetle", To: "hearty-beetle"},
		"reload":        {Type: "reload", Target: "hearty-beetle"},
		"queue":         {Type: "queue", Target: "hearty-beetle"},
		"draft stash":   {Type: "draft_stash", Target: "hearty-beetle"},
	}
	for verb, ask := range asks {
		ask.ID = randomID(4)
		_, err := pod.client(t).c.request(ask)
		if err == nil || !strings.Contains(err.Error(), "name one") ||
			!strings.Contains(err.Error(), "eng-platform-hearty-beetle@pod") ||
			!strings.Contains(err.Error(), "eng-platform-hearty-beetle@mac") {
			t.Errorf("%s of a name on two hosts should be refused with both, got %v", verb, err)
		}
	}
	if len(pod.d.views()) != 2 {
		t.Fatalf("a refused close or drop ended a seat: %d live", len(pod.d.views()))
	}
}

func TestMeshStatusOfAQualifiedOrUnsharedNameStillReads(t *testing.T) {
	mac, pod := linkedPair(t)
	mac.seatOn(t, "eng-platform-hearty-beetle", "eng-platform", "Hearty Beetle")
	pod.seatOn(t, "eng-platform-hearty-beetle", "eng-platform", "Hearty Beetle")
	pod.seatOn(t, "eng-platform-keen-beetle", "eng-platform", "Keen Beetle")
	eventually(t, "the pod sees the Mac's seat", func() bool { return len(pod.d.remoteSeats()) > 0 })
	time.Sleep(1600 * time.Millisecond)

	for _, target := range []string{"eng-platform-hearty-beetle@pod", "keen-beetle", "eng-platform-keen-beetle"} {
		reply, err := pod.client(t).c.request(frame{Type: "status", ID: randomID(4), Target: target})
		if err != nil || reply.Status == nil {
			t.Errorf("status %q: %+v, %v", target, reply, err)
		}
	}
	reply, err := pod.client(t).c.request(frame{Type: "status", ID: randomID(4), Target: "eng-platform-hearty-beetle@mac"})
	if err != nil || reply.Status == nil {
		t.Errorf("a status qualified with the other host: %+v, %v", reply, err)
	}
}

// A web client names a session it holds, so last_reply stays local (COI-5529).
func TestMeshLastReplyOfAClientHeldSessionStaysLocal(t *testing.T) {
	mac, pod := linkedPair(t)
	mac.seatOn(t, "eng-platform-hearty-beetle", "eng-platform", "Hearty Beetle")
	pod.seatOn(t, "eng-platform-hearty-beetle", "eng-platform", "Hearty Beetle")
	eventually(t, "the pod sees the Mac's seat", func() bool { return len(pod.d.remoteSeats()) > 0 })
	time.Sleep(1600 * time.Millisecond)

	reply, err := pod.client(t).c.request(frame{Type: "last_reply", ID: randomID(4), Target: "eng-platform-hearty-beetle"})
	if err != nil || reply.Session != "eng-platform-hearty-beetle" {
		t.Errorf("last_reply of a session the client holds: %+v, %v", reply, err)
	}
}
