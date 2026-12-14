package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// enrollPushRig is a test daemon with Web Push on, one subscriber, and a stand-in
// push service that records every payload and every log line.
type enrollPushRig struct {
	d        *daemon
	mu       sync.Mutex
	payloads []pushPayload
	logs     []string
}

func newEnrollPushRig(t *testing.T, subscribed bool) *enrollPushRig {
	t.Helper()
	d, _ := wsDaemon(t)
	r := &enrollPushRig{d: d}
	d.logf = func(format string, args ...any) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.logs = append(r.logs, fmt.Sprintf(format, args...))
	}
	store, _ := loadPushStore("")
	if err := d.local().setupPush(mustKey(t), store); err != nil {
		t.Fatal(err)
	}
	if subscribed {
		sub, _, _ := testSubscription(t, "https://fcm.googleapis.com/fcm/send/kai-phone")
		_ = store.add(sub)
	}
	d.local().name = "test-host"
	d.local().push.send = func(_ context.Context, _ *vapidKey, _ pushSubscription, raw []byte) (int, error) {
		var payload pushPayload
		_ = json.Unmarshal(raw, &payload)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.payloads = append(r.payloads, payload)
		return 201, nil
	}
	return r
}

// waitLogs returns the log lines once count of them contain want.
func (r *enrollPushRig) waitLogs(t *testing.T, want string, count int) []string {
	t.Helper()
	for range 200 {
		r.mu.Lock()
		var found []string
		for _, line := range r.logs {
			if strings.Contains(line, want) {
				found = append(found, line)
			}
		}
		r.mu.Unlock()
		if len(found) >= count {
			return found
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	t.Fatalf("wanted %d log lines with %q, have %q", count, want, r.logs)
	return nil
}

func TestMintThenEnrollPushesTwiceAndLogsBothSendsWithoutTheCode(t *testing.T) {
	r := newEnrollPushRig(t, true)
	code := mintCode(t, r.d)
	device := pipeClient(t, r.d, peerStanding{web: true, remote: true})
	nextFrame(t, device, "welcome")
	begin, err := device.request(frame{Type: "passkey_enroll_begin", EnrollCode: code})
	if err != nil {
		t.Fatal(err)
	}
	if done, err := device.request(frame{Type: "passkey_enroll_finish", Credential: newSoftKey(t).register(begin.Options)}); err != nil || done.Type != "passkey_enrolled" {
		t.Fatalf("enroll: %+v, %v", done, err)
	}
	sends := r.waitLogs(t, "1 of 1 push services took it", 2)
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.payloads) != 2 {
		t.Fatalf("mint and enroll should push twice: %+v", r.payloads)
	}
	// The two pushes are sent concurrently, so each is found by its words, in any order.
	for _, want := range []string{"an enrollment code was minted", "a passkey was enrolled"} {
		i := slices.IndexFunc(r.payloads, func(p pushPayload) bool { return strings.Contains(p.Title, want) })
		logged := slices.ContainsFunc(sends, func(line string) bool { return strings.Contains(line, want) })
		if i < 0 || !logged {
			t.Errorf("no push and log for %q: %+v, logs %q", want, r.payloads, sends)
			continue
		}
		got := r.payloads[i]
		if got.Kind != "enroll" || !strings.Contains(got.Title, "test-host") {
			t.Errorf("push %d: %+v, want %q on test-host", i, got, want)
		}
		bare := strings.ReplaceAll(code, "-", "")
		if raw, _ := json.Marshal(got); strings.Contains(string(raw), code) || strings.Contains(string(raw), bare) {
			t.Errorf("push %d carries the code: %s", i, raw)
		}
	}
	if r.payloads[0].Tag == r.payloads[1].Tag {
		t.Error("the enroll push would replace the mint push in the tray")
	}
}

func TestAnEnrollmentEventWithNoWayToPushSaysWhyInTheLog(t *testing.T) {
	r := newEnrollPushRig(t, false)
	mintCode(t, r.d)
	r.waitLogs(t, "no browser is subscribed", 1)

	off := newEnrollPushRig(t, true)
	off.d.local().push = pushState{}
	terminal := pipeClient(t, off.d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, terminal, "welcome")
	if _, err := terminal.request(frame{Type: "passkey_mint"}); err != nil {
		t.Fatal(err)
	}
	off.waitLogs(t, "this daemon has no VAPID key", 1)
}
