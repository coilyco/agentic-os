package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// noteRig is a daemon with one worker seat. A note asks for no coordinator role.
func noteRig(t *testing.T, options daemonOptions) (worker string) {
	t.Helper()
	t.Setenv(stateDirEnv, t.TempDir())
	testDaemonWith(t, options)
	hand := dialTest(t)
	hand.spawn("scientist-evie", "scientist", "Evie", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	return hand.token()
}

func noteFrame(t *testing.T, token, text string) (frame, error) {
	t.Helper()
	return dialTest(t).c.request(frame{Type: "send_note", Token: token, Text: text})
}

func TestNoteFromAnySeatReachesASubscribedClientAndIsKept(t *testing.T) {
	worker := noteRig(t, daemonOptions{})
	client := subscribedClient(t)
	nextFrame(t, client, "notes") // the replay a subscribe opens with, empty here
	reply, err := noteFrame(t, worker, "Please rotate the eco password.\nIt leaked in the log.")
	if err != nil || reply.Type != "noted" || reply.NoteID == "" || reply.Session != "scientist-evie" || reply.Delivered < 1 {
		t.Fatalf("send_note = %+v, %v, want noted with an id and a delivery count", reply, err)
	}
	notes := *nextFrame(t, client, "notes").Notes
	if len(notes) != 1 || notes[0].ID != reply.NoteID || notes[0].Identity != "Evie" || notes[0].Role != "scientist" ||
		notes[0].Text != "Please rotate the eco password.\nIt leaked in the log." {
		t.Fatalf("the client's notes = %+v", notes)
	}
	// Kept: a client that attaches afterwards is handed the note on subscribe.
	late := dialTest(t).c
	if _, err := late.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
		t.Fatal(err)
	}
	replayed := *nextFrame(t, late, "notes").Notes
	if len(replayed) != 1 || replayed[0].ID != reply.NoteID {
		t.Fatalf("a late subscriber was handed %+v, want the kept note", replayed)
	}
}

func TestNoteIsKeptWithNoClientAttached(t *testing.T) {
	worker := noteRig(t, daemonOptions{})
	reply, err := noteFrame(t, worker, "Danger: the disk is full.")
	if err != nil || reply.NoteID == "" {
		t.Fatalf("send_note = %+v, %v", reply, err)
	}
	late := dialTest(t).c
	if _, err := late.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
		t.Fatal(err)
	}
	if notes := *nextFrame(t, late, "notes").Notes; len(notes) != 1 || notes[0].Text != "Danger: the disk is full." {
		t.Fatalf("notes = %+v, want the one sent before anyone attached", notes)
	}
}

func TestNoteLengthIsCountedInUTF16UnitsLikeAndroid(t *testing.T) {
	worker := noteRig(t, daemonOptions{})
	for _, test := range []struct {
		name, text string
		refused    bool
	}{
		// 512 emoji are 1024 UTF-16 units and 512 runes.
		{"1024 units of emoji", strings.Repeat("😀", 512), false},
		{"1026 units of emoji", strings.Repeat("😀", 513), true},
		{"1025 ASCII", strings.Repeat("a", 1025), true},
		{"empty", " \n ", true},
	} {
		// One a gap, so each case uses its own seat's slot by waiting it out.
		reply, err := noteFrame(t, worker, test.text)
		if test.refused {
			if err == nil || reply.Reason != reasonBadText {
				t.Fatalf("%s = %+v, %v, want bad_text", test.name, reply, err)
			}
			if test.name != "empty" && !strings.Contains(err.Error(), "1024") {
				t.Fatalf("%s: the refusal %q must name the cap", test.name, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
	}
}

func TestNoteHoldsOnePerGapAndRefusesAnUnknownToken(t *testing.T) {
	worker := noteRig(t, daemonOptions{})
	if _, err := noteFrame(t, worker, "first"); err != nil {
		t.Fatal(err)
	}
	if reply, err := noteFrame(t, worker, "second"); err == nil || reply.Reason != reasonTooSoon {
		t.Fatalf("a second note at once = %+v, %v, want too_soon", reply, err)
	}
	if _, err := noteFrame(t, "not-a-token", "hello"); err == nil {
		t.Fatal("a token that names no seat should be refused")
	}
}

func TestNoteDismissRemovesItEverywhereAndKeepsTheOthers(t *testing.T) {
	worker := noteRig(t, daemonOptions{})
	first, _ := noteFrame(t, worker, "one")
	time.Sleep(10 * time.Millisecond)
	// Two seats, so the gap does not hold the second back.
	other := dialTest(t)
	other.spawn("scientist-ada", "scientist", "Ada", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	second, err := noteFrame(t, other.token(), "two")
	if err != nil {
		t.Fatal(err)
	}
	watcher := subscribedClient(t)
	if notes := *nextFrame(t, watcher, "notes").Notes; len(notes) != 2 || notes[0].ID != second.NoteID || notes[1].ID != first.NoteID {
		t.Fatalf("notes = %+v, want newest first", notes)
	}
	person := dialTest(t).c
	answer, err := person.request(frame{Type: "note_dismiss", NoteID: first.NoteID})
	if err != nil || answer.Type != "notes" || len(*answer.Notes) != 1 || (*answer.Notes)[0].ID != second.NoteID {
		t.Fatalf("note_dismiss = %+v, %v", answer, err)
	}
	if notes := *nextFrame(t, watcher, "notes").Notes; len(notes) != 1 || notes[0].ID != second.NoteID {
		t.Fatalf("the other client was told %+v", notes)
	}
	if _, err := person.request(frame{Type: "note_dismiss", NoteID: "!"}); err == nil {
		t.Fatal("a malformed id should be refused")
	}
}

func TestNotesSurviveARestartAndKeepOnlyTheNewestSixtyFour(t *testing.T) {
	path := filepath.Join(t.TempDir(), notesFile)
	var store noteStore
	if err := store.load(path); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for index := range maxNotes + 5 {
		id := "note" + strings.Repeat("0", 4) + string(rune('a'+index/26)) + string(rune('a'+index%26))
		ids = append(ids, id)
		if _, err := store.add(noteRecord{ID: id, Text: id, At: "t"}); err != nil {
			t.Fatal(err)
		}
	}
	var reopened noteStore
	if err := reopened.load(path); err != nil {
		t.Fatal(err)
	}
	notes := reopened.snapshot()
	if len(notes) != maxNotes || notes[0].ID != ids[len(ids)-1] || notes[len(notes)-1].ID != ids[5] {
		t.Fatalf("held %d notes, newest %q oldest %q, want %d from %q to %q", len(notes), notes[0].ID, notes[len(notes)-1].ID, maxNotes, ids[5], ids[len(ids)-1])
	}
	if !slices.Equal(notes, store.snapshot()) {
		t.Fatal("a reload should hold what was kept")
	}
}

func TestNoteStoreRefusesAFileOfAnotherFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), notesFile)
	if err := writeFileAtomic(path, []byte(`{"format":"other","notes":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var store noteStore
	if err := store.load(path); err == nil {
		t.Fatal("a record of another format should not load")
	}
}

func TestPushForANoteFitsOneRecord(t *testing.T) {
	// "<" is six bytes once JSON escapes it, so 1024 of them overflow a Web Push record.
	payload := fitPush(pushPayload{Kind: "note", Session: "s", Title: "t", Tag: "x", Body: strings.Repeat("<", 1024)})
	raw, _ := json.Marshal(payload)
	if len(raw) > maxNotePushBytes || payload.Body == "" {
		t.Fatalf("payload is %d bytes with body %d runes", len(raw), len([]rune(payload.Body)))
	}
	short := pushPayload{Kind: "note", Session: "s", Title: "t", Tag: "x", Body: "danger"}
	if fitPush(short) != short {
		t.Fatal("a short note should pass through whole")
	}
}

func TestNoteReachesABrowserThatIsNotConnectedAsAPush(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	bodies := standInPushService(t)
	worker := noteRig(t, daemonOptions{VAPIDKey: mustKey(t)})
	browser := dialTest(t).c
	sub, ua, auth := testSubscription(t, "https://fcm.googleapis.com/fcm/send/phone")
	if _, err := browser.request(frame{Type: "push_subscribe", Push: &sub}); err != nil {
		t.Fatal(err)
	}
	_ = browser.Close()
	reply, err := noteFrame(t, worker, "Please rotate the eco password.")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case body := <-bodies:
		var payload pushPayload
		if err := json.Unmarshal(decryptPush(t, ua, auth, body), &payload); err != nil {
			t.Fatal(err)
		}
		want := pushPayload{Kind: "note", Session: "scientist-evie", Role: "scientist", Identity: "Evie",
			Title: "Evie sent a note", Body: "Please rotate the eco password.", Tag: "treehouse-note-" + reply.NoteID}
		if payload != want {
			t.Fatalf("push = %+v, want %+v", payload, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no push reached the subscribed browser")
	}
}

func TestBrokerWithoutNoteEventGetsANotifyCutToItsBody(t *testing.T) {
	note := brokerMsg{Type: "treehouse.reg.event.v1", Kind: "note", SessionName: "s", Title: "Evie sent a note", Body: strings.Repeat("x", 900)}
	if got := noteForBroker(note, true); got.Kind != "note" || len(got.Body) != 900 {
		t.Fatalf("a broker that reads notes should get it whole: %+v", got)
	}
	got := noteForBroker(note, false)
	if got.Kind != "notify" || len([]rune(got.Body)) != notifyBodyChars || got.Title != "Evie sent a note" {
		t.Fatalf("an older broker should get a 140-character notify: kind %q, body %d", got.Kind, len([]rune(got.Body)))
	}
}

func TestWelcomeOffersNotes(t *testing.T) {
	testDaemon(t)
	if features := dialTest(t).c.features; !slices.Contains(features, notesFeature) {
		t.Fatalf("welcome features %v lack %q", features, notesFeature)
	}
}
