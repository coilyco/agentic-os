package main

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// COI-5701: a refused request leaves a journal line with its reason and channel, once per
// connection and frame type, and no error text.
func TestTheDaemonLogsEachRefusalOnceWithItsReasonAndChannel(t *testing.T) {
	d, _ := wsDaemon(t)
	var mu sync.Mutex
	var lines []string
	d.logf = func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(format, args...))
	}
	device := pipeClient(t, d, peerStanding{web: true, remote: true, brokered: true})
	nextFrame(t, device, "welcome")
	for range 3 {
		if _, err := device.request(frame{Type: "list"}); err == nil {
			t.Fatal("a locked device's list must be refused")
		}
	}
	device.request(frame{Type: "roster"})
	mu.Lock()
	defer mu.Unlock()
	var got []string
	for _, line := range lines {
		if strings.HasPrefix(line, "refused ") {
			got = append(got, line)
		}
	}
	want := []string{
		"refused list: reason=passkey_required channel=brokered+remote+web",
		"refused roster: reason=passkey_required channel=brokered+remote+web",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("refusal lines = %q, want %q", got, want)
	}
}
