package main

import (
	"strings"
	"testing"
)

// COI-4808: a seat whose session root passes the host's mark is told, and a director.

// sizedSeat is a director, a seat and its token, on a daemon with a 5 GiB mark.
func sizedSeat(t *testing.T) (director, seat *testClient, token string) {
	t.Helper()
	testDaemonWith(t, daemonOptions{SessionWarnGB: 5})
	director = spawnDirector(t, pasteCat)
	seat = dialTest(t)
	seat.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; `+pasteCat)
	return director, seat, seat.token()
}

func sizeReport(t *testing.T, token string, gib int64, told bool) frame {
	t.Helper()
	reply, err := dialTest(t).c.request(frame{
		Type: sessionSizeFrame, Token: token, Size: gib << 30, Told: told,
		Path: "/tmp/aos/native/zv96", Body: "tmp/scratch/run 4.0 GiB\x1b]0;x",
	})
	if err != nil {
		t.Fatalf("session_size: %v", err)
	}
	return reply
}

func TestASeatOverTheMarkAndADirectorHearItsLargestDirectories(t *testing.T) {
	director, seat, token := sizedSeat(t)
	if reply := sizeReport(t, token, 6, false); !reply.Told {
		t.Fatalf("reply = %+v, want over", reply)
	}
	seat.until(`your session root "/tmp/aos/native/zv96" holds 6.0 GiB, over this host's 5.0 GiB mark`)
	seat.until("tmp/scratch/run 4.0 GiB^[")
	director.until("eng-platform-beetle-ox (eng-platform claude) holds 6.0 GiB")
	director.until("tmp/scratch/run 4.0 GiB")
}

func TestOnlyAnUntoldSeatOverTheMarkIsWarned(t *testing.T) {
	director, _, token := sizedSeat(t)
	for _, c := range []struct {
		gib        int64
		told, over bool
	}{{gib: 4}, {gib: 5}, {gib: 9, told: true, over: true}, {gib: 4, told: true}} {
		if reply := sizeReport(t, token, c.gib, c.told); reply.Told != c.over {
			t.Fatalf("%d GiB told=%v: reply = %+v, want over=%v", c.gib, c.told, reply, c.over)
		}
	}
	// The next report is the first that warns, so anything earlier would show before it.
	sizeReport(t, token, 7, false)
	director.until("holds 7.0 GiB")
	// Earlier warnings, which carry other sizes, would have arrived first.
	for _, early := range []string{"holds 4.0 GiB", "holds 5.0 GiB", "holds 9.0 GiB"} {
		if strings.Contains(director.output.String(), early) {
			t.Fatalf("director heard %q: %q", early, director.output.String())
		}
	}
}
