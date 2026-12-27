package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// COI-4042: an opted-in seat is sent "continue" when its limit is over, once per event.

func TestAResumeIsDueOnlyForAnOptedInSeatWhoseLimitIsOver(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { u := now.Add(d); return &u }
	for name, tc := range map[string]struct {
		on    bool
		view  *limitView
		fired time.Time
		want  bool
	}{
		"opted in, over":      {true, &limitView{Until: at(-time.Minute), Over: true}, time.Time{}, true},
		"switch off":          {false, &limitView{Until: at(-time.Minute), Over: true}, time.Time{}, false},
		"no limit":            {true, nil, time.Time{}, false},
		"reset still ahead":   {true, &limitView{Until: at(time.Hour)}, time.Time{}, false},
		"reset unreadable":    {true, &limitView{Over: true}, time.Time{}, false},
		"menu still up":       {true, &limitView{Until: at(-time.Minute), Over: true, Card: true}, time.Time{}, false},
		"already sent for it": {true, &limitView{Until: at(-time.Minute), Over: true}, now.Add(-time.Minute), false},
		"a later limit event": {true, &limitView{Until: at(-time.Minute), Over: true}, now.Add(-30 * time.Hour), true},
	} {
		if got := resumeDue(tc.on, tc.view, tc.fired); got != tc.want {
			t.Errorf("%s: due %v, want %v", name, got, tc.want)
		}
	}
}

// resumeRig is a seat that echoes what is typed into it, with a client to set its switch.
func resumeRig(t *testing.T) (*daemon, *ptySession, func(want string, times int)) {
	t.Helper()
	d, _ := wsDaemon(t)
	d.processes = func() ([]processEntry, error) { return []processEntry{{PID: os.Getpid(), PPID: 1}}, nil }
	d.logf = func(string, ...any) {}
	fastBoxGrace(t)
	script := `printf 'Try "\r\033[2K'; printf 'UP\033[?2004h\n'; cat`
	s, err := d.spawn(frame{
		Session: "frontend-eng-sprite", Role: "frontend-eng", Identity: "Sprite", Seat: "claude",
		Argv: []string{"/bin/sh", "-c", script}, Env: os.Environ(), Cwd: "/", Rows: 24, Cols: 200,
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	endOnCleanup(t, s)
	watcher := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, watcher, "welcome")
	if _, err := watcher.request(frame{Type: "attach", Session: s.name, Rows: 24, Cols: 200, Replay: true}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	var seen strings.Builder
	typed := func(want string, times int) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for strings.Count(seen.String(), want) < times {
			if time.Now().After(deadline) {
				t.Fatalf("the seat saw %q fewer than %d times:\n%q", want, times, seen.String())
			}
			message := nextFrame(t, watcher, "output")
			seen.Write(message.Data)
		}
	}
	return d, s, typed
}

func setAutoResume(t *testing.T, d *daemon, s *ptySession, on bool) {
	t.Helper()
	c := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, c, "welcome")
	reply, err := c.request(frame{Type: "auto_resume", Session: s.name, AutoResume: &on})
	if err != nil || reply.AutoResume == nil || *reply.AutoResume != on {
		t.Fatalf("auto_resume %v: reply %+v, err %v", on, reply, err)
	}
}

// resumesQueued counts the auto-resume sends still waiting in the seat's queue.
func resumesQueued(s *ptySession) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, p := range s.pending {
		if p.msg.From == "auto-resume" {
			count++
		}
	}
	return count
}

func overSince(s *ptySession, ago time.Duration) {
	s.mu.Lock()
	s.limit = &limitReading{until: time.Now().Add(-ago)}
	s.mu.Unlock()
}

func TestASwitchedOnSeatIsSentContinueOncePerLimitEvent(t *testing.T) {
	d, s, typed := resumeRig(t)
	overSince(s, time.Minute)
	setAutoResume(t, d, s, true)
	// The limit was already over when the switch went on, so that event is the tap's.
	d.autoResume(s, time.Now())
	if queued := resumesQueued(s); queued != 0 {
		t.Fatalf("a limit already over at switch-on queued %d sends", queued)
	}
	overSince(s, 30*time.Second)
	d.autoResume(s, time.Now())
	typed(resumeWord, 1)
	d.autoResume(s, time.Now())
	d.autoResume(s, time.Now().Add(time.Hour))
	time.Sleep(300 * time.Millisecond)
	if queued := resumesQueued(s); queued > 1 {
		t.Fatalf("the same limit event queued %d resume sends", queued)
	}
	// A later event sends again.
	overSince(s, 10*time.Second)
	s.mu.Lock()
	s.limit.until = s.limit.until.Add(-time.Hour)
	s.mu.Unlock()
	d.autoResume(s, time.Now())
	typed(resumeWord, 2)
}

func TestASwitchedOffSeatIsNeverSentContinue(t *testing.T) {
	d, s, _ := resumeRig(t)
	overSince(s, time.Minute)
	d.autoResume(s, time.Now())
	setAutoResume(t, d, s, true)
	setAutoResume(t, d, s, false)
	overSince(s, 30*time.Second)
	d.autoResume(s, time.Now())
	time.Sleep(300 * time.Millisecond)
	s.mu.Lock()
	sent := s.resumedFor
	s.mu.Unlock()
	if queued := resumesQueued(s); queued != 0 || !sent.IsZero() {
		t.Fatalf("a seat switched off queued %d sends and marked an event %v", queued, sent)
	}
}

func TestAutoResumeIsAdvertisedAndShownOnTheSession(t *testing.T) {
	d, s, _ := resumeRig(t)
	setAutoResume(t, d, s, true)
	if view := s.view(); !view.AutoResume {
		t.Fatal("the session view does not carry auto_resume once it is on")
	}
	c := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	welcome := nextFrame(t, c, "welcome")
	for _, feature := range welcome.Features {
		if feature == autoResumeFeature {
			return
		}
	}
	t.Fatalf("welcome lists no %q feature: %v", autoResumeFeature, welcome.Features)
}
