package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// COI-5022: a timer's text typed into a seat that never confirmed it was typed again
// on each retry, so one one-shot timer reached the seat three times.
func TestAOneShotTimerTheSeatNeverConfirmedIsTypedOnce(t *testing.T) {
	defer func(w time.Duration, r int, retry time.Duration) {
		enterGap, claudeEnters, timerRetry = w, r, retry
	}(enterGap, claudeEnters, timerRetry)
	enterGap, claudeEnters, timerRetry = 100*time.Millisecond, 1, 0
	d, c, _ := reopenRig(t, nil)
	var mu sync.Mutex
	sends, over := 0, false
	d.logf = func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		if !over && strings.Contains(fmt.Sprintf(format, args...), "is due, sending it to") {
			sends++
		}
	}
	const name = "eng-platform-beetle-ox"
	// The fake drops every Enter, so the seat's screen never confirms the text.
	if _, err := c.request(frame{
		Type: "spawn", Session: name, Role: "eng-platform", Identity: "Beetle-Ox", Seat: "claude",
		Argv: []string{"/bin/sh", "-c", fmt.Sprintf("stty raw -echo; exec %s %s 200 100 0 0 0", os.Args[0], fakeBoxCommand)},
		Env:  os.Environ(), Cwd: t.TempDir(), Rows: 24, Cols: 200,
	}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	s := d.session(name)
	armed := seatRef(s)
	armed.ID, armed.Prompt = timerIDPrefix+"once", "merge the pull request"
	armed.Created, armed.Due = time.Now().Add(-time.Minute), time.Now().Add(-time.Second)
	if err := d.timers.add(armed); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		d.fireTimers(time.Now())
	}
	mu.Lock()
	defer mu.Unlock()
	over = true
	if sends != 1 {
		t.Fatalf("the timer was typed into the seat %d times, want once", sends)
	}
}
