package main

import (
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestStampAgeDatesAPeerLineAsItIsRead(t *testing.T) {
	sent := time.Date(2026, 12, 14, 15, 35, 40, 0, time.UTC)
	line := envelope("game-dev", "Resolute Whale@ser8", "done")
	for name, c := range map[string]struct {
		after time.Duration
		stamp string
	}{
		"at once":          {time.Second, "sent 15:35Z, <1m ago"},
		"at the threshold": {lateAfter, "sent 15:35Z, 5m ago"},
		"past it":          {lateAfter + time.Second, "sent 15:35Z, 5m ago, late"},
		"hours":            {4*time.Hour + 40*time.Minute, "sent 15:35Z, 4h40m ago, late"},
		"another day":      {28 * time.Hour, "sent 2026-12-14 15:35Z, 1d4h ago, late"},
		"a trailing clock": {-time.Minute, "sent 15:35Z, <1m ago"},
	} {
		want := "[from game-dev Resolute Whale@ser8, " + c.stamp + "] done"
		if got := stampAge(line, sent, sent.Add(c.after)); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestStampAgeRestampsAndLeavesUnstampedLinesAlone(t *testing.T) {
	sent := time.Date(2026, 12, 14, 15, 35, 0, 0, time.UTC)
	once := stampAge(envelope("eng-platform", "Beetle-Ox", "a] b"), sent, sent.Add(time.Hour))
	want := "[from eng-platform Beetle-Ox, sent 15:35Z, 2h ago, late] a] b"
	if got := stampAge(once, sent, sent.Add(2*time.Hour)); got != want {
		t.Fatalf("restamped = %q, want %q", got, want)
	}
	for _, line := range []string{"merge it [today]", `\[from eng-platform Beetle-Ox] escaped`} {
		if got := stampAge(line, sent, sent.Add(time.Hour)); got != line {
			t.Fatalf("%q became %q", line, got)
		}
	}
}

func TestATranscriptReadsSendTimeAndLateOffTheStamp(t *testing.T) {
	sent := time.Date(2026, 12, 14, 23, 58, 10, 0, time.UTC)
	for name, c := range map[string]struct {
		typed, taken time.Duration
		want         string
		late         bool
	}{
		"the same day":                       {time.Second, time.Second, "2026-12-14T23:58:00Z", false},
		"typed before midnight, taken after": {time.Second, 3 * time.Minute, "2026-12-14T23:58:00Z", false},
		"typed days later":                   {50 * time.Hour, 50 * time.Hour, "2026-12-14T23:58:00Z", true},
	} {
		text := stampAge(envelope("game-dev", "Resolute Whale", "done"), sent, sent.Add(c.typed))
		item := transcriptItem{At: sent.Add(c.taken).Format(time.RFC3339Nano)}
		body, ok := item.takeStamp(text)
		if !ok || body != "done" || item.From.Identity != "Resolute Whale" || item.SentAt != c.want || item.Late != c.late {
			t.Errorf("%s: %q read as %q %+v sent %q late %v", name, text, body, item.From, item.SentAt, item.Late)
		}
	}
}

func TestAnInboxReadCarriesTheAgeAtTheRead(t *testing.T) {
	sent := time.Now().Add(-90 * time.Minute).UTC()
	box := &inbox{}
	box.add(inboxMessage{ID: "a", Text: envelope("aterm", "daemon", "goose-evie went idle"), Received: sent})
	got := box.take(false)
	if len(got) != 1 || !got[0].SentAt.Equal(sent) || !strings.Contains(got[0].Text, "1h30m ago, late] goose-evie") {
		t.Fatalf("read = %+v", got)
	}
	if kept := box.all()[0].Text; strings.Contains(kept, " ago") {
		t.Fatalf("the kept line took the age of one read: %q", kept)
	}
}

// The reported case: a message that waited hours says so when it is typed.
func TestAMessageTypedHoursAfterItWasSentSaysSo(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	_, senderToken := mailSeat(t, "prod-director-owl", "prod-director", "Owl", "sleep 60")
	target, _ := mailSeat(t, "goose-evie", "goose", "Evie", `printf 'READY\033[?2004h\n'; cat`)
	target.until("READY")
	// Something in the inbox, so there is a mail file to age.
	if state := sendAs(t, senderToken, "goose-evie", "first"); state.State != "delivered" {
		t.Fatalf("state = %+v", state)
	}
	rig.killDaemon(syscall.SIGTERM)
	path := mailFileOf(t, rig, "goose-evie")
	mail, err := readMail(path)
	if err != nil {
		t.Fatalf("read the kept mail: %v", err)
	}
	mail.Pending = []savedSend{{
		Msg:  peerMessage{ID: "cafe03", Session: "goose-evie", State: "queued", Accepted: time.Now().Add(-4*time.Hour - 40*time.Minute).UTC()},
		Text: "[from prod-director Owl] ship it",
	}}
	if err := writeMail(path, mail); err != nil {
		t.Fatal(err)
	}

	rig.startDaemon()
	seen := dialTest(t)
	if _, err := seen.c.request(frame{Type: "attach", Session: "goose-evie", Replay: true, Rows: 24, Cols: 200}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	seen.until("4h40m ago, late] ship it")
}
