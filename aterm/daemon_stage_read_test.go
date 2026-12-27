package main

import (
	"strings"
	"testing"
	"time"
)

func (h *stageHarness) status(token, target string) (frame, error) {
	h.t.Helper()
	return dialTest(h.t).c.request(frame{Type: "status", Token: token, Target: target, Lines: 20})
}

// COI-4098: a seat reads the terminal it staged into, and sees the line wait then run.
func TestASeatReadsItsPairedTerminalBeforeAndAfterEnter(t *testing.T) {
	h := newStageHarness(t)
	reply := h.stage(h.token, frame{Body: "echo hi-$((20+1))"})
	if reply.State != stageStaged {
		t.Fatalf("stage answered %+v", reply)
	}
	var read frame
	waitFor(t, "the staged line on the screen read back", 10*time.Second, func() bool {
		var err error
		read, err = h.status(h.token, "terminal")
		return err == nil && read.Status != nil && strings.Contains(strings.Join(read.Status.Screen, "\n"), "echo hi-$((20+1))")
	})
	if read.Session != reply.Session || !read.Status.Drafted {
		t.Fatalf("the read answered %+v, want terminal %s with the staged line waiting", read, reply.Session)
	}
	h.press(reply.Session, "\r")
	waitFor(t, "hi-21 on the screen read back", 10*time.Second, func() bool {
		read, _ = h.status(h.token, "terminal")
		if read.Status == nil || read.Status.Drafted {
			return false
		}
		for _, row := range read.Status.Screen {
			if strings.TrimSpace(row) == "hi-21" {
				return true
			}
		}
		return false
	})
}

// A seat reads its own paired terminal by its name too, and no other seat's.
func TestASeatReadsNoTerminalButItsOwn(t *testing.T) {
	h := newStageHarness(t)
	otherToken := h.spawnSeat("sysadmin-cow", "sysadmin", "Cow")
	mine := h.stage(h.token, frame{Body: "echo mine"})
	theirs := h.stage(otherToken, frame{Body: "echo theirs"})
	if read, err := h.status(h.token, mine.Session); err != nil || read.Session != mine.Session {
		t.Fatalf("a seat reads its own terminal by name: %+v, %v", read, err)
	}
	if _, err := h.status(h.token, theirs.Session); err == nil || !strings.Contains(err.Error(), "beside it") {
		t.Fatalf("another seat's terminal is refused: %v", err)
	}
	if _, err := h.status(h.token, "scientist-nobody"); err == nil || strings.Contains(err.Error(), "beside it") {
		t.Fatalf("a name that is no terminal keeps its ordinary answer: %v", err)
	}
	fresh := h.spawnSeat("sysadmin-yak", "sysadmin", "Yak")
	if _, err := h.status(fresh, "terminal"); err == nil || !strings.Contains(err.Error(), "stage") {
		t.Fatalf("a seat with no terminal is told to stage one: %v", err)
	}
}
