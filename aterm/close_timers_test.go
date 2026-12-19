package main

import (
	"strings"
	"testing"
	"time"
)

// COI-5370: a close left armed timers as "no live seat" and said nothing.
func TestACloseNamesTheArmedTimersItLeaves(t *testing.T) {
	t.Setenv(sessionTokenEnv, "")
	testDaemon(t)
	// Another identity, since an unnamed conversation takes timers by role and identity.
	for name, identity := range map[string]string{"closer-with-timer": "Weevil", "closer-without": "Beetle-Ox"} {
		client := dialTest(t)
		client.spawn(name, "eng-platform", identity, `echo TOKEN=$ATERM_SESSION_TOKEN; exec cat`)
		if name == "closer-with-timer" {
			due := time.Now().Add(48 * time.Hour)
			added, err := dialTest(t).c.request(frame{Type: "timer_add", Token: client.token(), Body: "weekly check of the registry", Due: &due})
			if err != nil || len(added.Timers) != 1 {
				t.Fatalf("timer_add = %+v, %v", added, err)
			}
		}
		closed, err := dialTest(t).c.request(frame{Type: "close", Target: name})
		if err != nil {
			t.Fatalf("close %s: %v", name, err)
		}
		hasTimer := strings.Contains(closed.Text, "left 1 armed timer(s)") &&
			strings.Contains(closed.Text, "weekly check of the registry") && strings.Contains(closed.Text, "treehouse timer cancel")
		if hasTimer != (name == "closer-with-timer") || (name == "closer-without" && closed.Text != "") {
			t.Fatalf("closing %s said %q", name, closed.Text)
		}
	}
}
