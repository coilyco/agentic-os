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
	due, settled := 0, 0
	d.logf = func(format string, args ...any) {
		line := fmt.Sprintf(format, args...)
		mu.Lock()
		defer mu.Unlock()
		if strings.Contains(line, "is due, sending it to") {
			due++
		}
		if strings.Contains(line, "was typed into") {
			settled++
		}
	}
	counts := func() (int, int) {
		mu.Lock()
		defer mu.Unlock()
		return due, settled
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
	// A send that fails before any text reaches the box may retry, so due counts prove
	// nothing. The first unconfirmed typing must settle the timer out of the store.
	waitFor(t, "the typed timer to settle", 60*time.Second, func() bool {
		d.fireTimers(time.Now())
		return d.timers.count() == 0
	})
	sent, told := counts()
	for range 20 {
		d.fireTimers(time.Now())
		time.Sleep(25 * time.Millisecond)
	}
	if again, _ := counts(); again != sent || told != 1 {
		t.Fatalf("the timer came due %d times after it settled, and Kai was told %d times, want 0 and 1", again-sent, told)
	}
}
