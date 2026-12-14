package main

import (
	"strings"
	"syscall"
	"testing"
	"time"
)

func promptRow(id, text string, at time.Time) transcriptItem {
	item := transcriptItem{ID: id, Kind: transcriptKindPrompt, At: at.Format(time.RFC3339Nano)}
	item.setText(text)
	return item
}

func typeComposed(s *ptySession, id, body string, sent, now time.Time, paths ...string) {
	s.noteTyped(&pendingSend{msg: peerMessage{ID: id, Accepted: sent}, text: body, paths: paths, human: true}, now)
}

func TestAComposerRowSaysWhenItWasSent(t *testing.T) {
	sent := time.Date(2026, 12, 14, 15, 35, 20, 0, time.UTC)
	typed := sent.Add(4*time.Hour + 40*time.Minute)
	s := &ptySession{}
	typeComposed(s, "held-send", "ship it\nnow", sent, typed)

	items := []transcriptItem{promptRow("row", "ship it now", typed.Add(time.Second))}
	if !s.markSent(items) {
		t.Fatal("the row was not tied to its send")
	}
	if items[0].SentAt != "2026-12-14T15:35:00Z" || !items[0].Late {
		t.Fatalf("row = %+v, want its send time and late", items[0])
	}
	again := []transcriptItem{promptRow("row", "ship it now", typed.Add(time.Second))}
	if s.markSent(again) || again[0].SentAt != items[0].SentAt {
		t.Fatalf("a reread must read the same: %+v", again[0])
	}
}

func TestOnlyTheRowAComposerSendTypedIsDated(t *testing.T) {
	now := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	s := &ptySession{}
	typeComposed(s, "one", "yes", now, now)
	typeComposed(s, "two", "yes", now.Add(10*time.Minute), now.Add(10*time.Minute))

	peer := promptRow("peer", "yes", now)
	peer.From = &transcriptFrom{Role: "game-dev"}
	items := []transcriptItem{
		promptRow("before", "yes", now.Add(-time.Minute)),
		promptRow("first", "yes", now.Add(time.Second)),
		promptRow("other", "no", now.Add(time.Second)),
		peer,
		promptRow("second", "yes", now.Add(10*time.Minute+time.Second)),
		promptRow("by-hand", "yes", now.Add(12*time.Minute)),
	}
	s.markSent(items)
	got := map[string]string{}
	for _, item := range items {
		got[item.ID] = item.SentAt
		if item.Late {
			t.Fatalf("a send typed at once is not late: %+v", item)
		}
	}
	want := map[string]string{"before": "", "first": "2026-12-14T15:00:00Z", "other": "", "peer": "", "second": "2026-12-14T15:10:00Z", "by-hand": ""}
	for id, sentAt := range want {
		if got[id] != sentAt {
			t.Fatalf("%s sent_at = %q, want %q (all %v)", id, got[id], sentAt, got)
		}
	}
}

func TestAComposerRowMatchesEveryRendering(t *testing.T) {
	now := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	const path = "/s/images/seat/0a1b.png"
	long := strings.Repeat("word ", transcriptTextCap/4)
	for _, one := range []struct {
		name, body, row string
		paths           []string
	}{
		{"claude image and words", "look here", "[Image #6][Attached image: " + path + "] look here", []string{path}},
		{"opencode marker", "look here", "[Image 1] look here", []string{path}},
		{"bare path, no bracketed paste", "look here", path + " look here", []string{path}},
		{"pasted wrapper", "one\ntwo", "<pasted_content id=\"9a\">\none\ntwo\n</pasted_content id=\"9a\">", nil},
		{"shell line", "! ls -la", "<bash-input>ls -la</bash-input>", nil},
		{"only a picture, named", "", "[Attached image: " + path + "]", []string{path}},
		{"only a picture, marked", "", "[Image #2]", []string{path}},
		{"longer than a row carries", long, long, nil},
	} {
		s := &ptySession{}
		typeComposed(s, "send", one.body, now, now, one.paths...)
		items := []transcriptItem{promptRow("row", one.row, now.Add(time.Second))}
		if s.markSent(items); items[0].SentAt == "" {
			t.Errorf("%s: no send time on %.80q", one.name, items[0].Text)
		}
	}
}

func TestAComposerSendsTimeOutlivesARestart(t *testing.T) {
	rig := newHoldRig(t)
	rig.startDaemon()
	target, _ := mailSeat(t, "goose-evie", "goose", "Evie", `printf 'READY\033[?2004h\n'; cat`)
	target.until("READY")
	phone := dialTest(t)
	if _, err := phone.c.request(frame{Type: "compose", Session: "goose-evie", SendID: "phone-send-0001", Body: "ship it"}); err != nil {
		t.Fatalf("compose: %v", err)
	}
	target.until("ship it")

	// Twice, since a restarted daemon rewrites the file from what it read back.
	for range 2 {
		rig.killDaemon(syscall.SIGTERM)
		mail, err := readMail(mailFileOf(t, rig, "goose-evie"))
		if err != nil || len(mail.Typed) != 1 || mail.Typed[0].ID != "phone-send-0001" || mail.Typed[0].Sent.IsZero() {
			t.Fatalf("kept = %+v (%v), want the composer send", mail.Typed, err)
		}
		rig.startDaemon()
	}
}
