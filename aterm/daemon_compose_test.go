package main

import (
	"strings"
	"testing"
	"time"
)

// composeSeat spawns a seat in bracketed paste that shows each byte it reads, with no
// offsets, so a marker and the words read as one run once spaces are cut.
func composeSeat(t *testing.T, name string) *testClient {
	t.Helper()
	seat := dialTest(t)
	seat.spawn(name, "scientist", "Evie", `printf 'READY\033[?2004h\n'; stty raw -echo; `+odRows("-An -c"))
	seat.until("READY")
	return seat
}

func squeezed(output string) string { return strings.Join(strings.Fields(output), "") }

// settle retries the same send_id, as a redialed client does, until the send is final.
// Which of the frame and the retry is read first is not fixed, and it is one send.
func settle(t *testing.T, id, session, body string) peerMessage {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		retry := dialTest(t)
		reply, err := retry.c.request(frame{Type: "compose", Session: session, SendID: id, Body: body})
		if err != nil {
			t.Fatalf("retry: %v", err)
		}
		if finalState(reply.Message.State) {
			return *reply.Message
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the send never settled")
	return peerMessage{}
}

// COI-4411: a phone that sends and then suspends, before it reads the receipt or
// types anything more, still lands the words and the Enter, once, however it retries.
func TestComposeLandsOnceWhenTheClientSuspendsBetweenSendAndEnter(t *testing.T) {
	testDaemon(t)
	seat := composeSeat(t, "scientist-evie")
	phone := dialTest(t)
	if err := phone.c.write(frame{Type: "compose", Session: "scientist-evie", SendID: "pixel-send-0001", Body: "frompixel9"}); err != nil {
		t.Fatalf("compose: %v", err)
	}
	_ = phone.c.Close() // the app goes to the background, so no receipt is read and nothing follows

	state := settle(t, "pixel-send-0001", "scientist-evie", "frompixel9")
	if state.State != "delivered" {
		t.Fatalf("state = %+v, want delivered", state)
	}
	// od prints a row per 16 bytes, so padding pushes the Enter out.
	if err := seat.c.write(frame{Type: "input", Session: "scientist-evie", Data: []byte("zzzzzzzzzzzzzzzz")}); err != nil {
		t.Fatalf("pad: %v", err)
	}
	seat.until(`\r`)
	// A late retry, and a redialed phone asking again, must type nothing more.
	settle(t, "pixel-send-0001", "scientist-evie", "frompixel9")
	time.Sleep(700 * time.Millisecond)
	seen := squeezed(seat.output.String())
	for _, want := range []string{`033[200~frompixel9033[201~`, `\r`} {
		if strings.Count(seen, want) != 1 {
			t.Fatalf("the seat read %q %d times, want once:\n%s", want, strings.Count(seen, want), seat.output.String())
		}
	}
}

func TestComposeTheSameIDFromTwoConnectionsIsOneSend(t *testing.T) {
	testDaemon(t)
	seat := composeSeat(t, "scientist-evie")
	replies := make(chan frame, 2)
	for _, name := range []string{"first", "second"} {
		go func() {
			tc := dialTest(t)
			reply, err := tc.c.request(frame{Type: "compose", Session: "scientist-evie", SendID: "retry-0001-a", Body: "onlyonce"})
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			replies <- reply
		}()
	}
	one, two := <-replies, <-replies
	if one.Duplicate == two.Duplicate || one.Message.ID != "retry-0001-a" || two.Message.ID != one.Message.ID {
		t.Fatalf("receipts = %+v and %+v, want exactly one taken and one duplicate, both with the client's id", one.Message, two.Message)
	}
	settle(t, "retry-0001-a", "scientist-evie", "onlyonce")
	if err := seat.c.write(frame{Type: "input", Session: "scientist-evie", Data: []byte("zzzzzzzzzzzzzzzz")}); err != nil {
		t.Fatalf("pad: %v", err)
	}
	seat.until(`\r`)
	time.Sleep(500 * time.Millisecond)
	if got := strings.Count(squeezed(seat.output.String()), "onlyonce"); got != 1 {
		t.Fatalf("the seat read the words %d times, want once:\n%s", got, seat.output.String())
	}
}

func TestComposeTellsTheSendingConnectionWhenItSettles(t *testing.T) {
	testDaemon(t)
	composeSeat(t, "scientist-evie")
	phone := dialTest(t)
	reply, err := phone.c.request(frame{Type: "compose", Session: "scientist-evie", SendID: "state-0001-a", Body: "tellme"})
	if err != nil {
		t.Fatalf("compose: %v", err)
	}
	if finalState(reply.Message.State) {
		return // delivered before the receipt was written, so nothing is owed
	}
	if final := untilFrame(t, phone, "compose_state"); final.Message.State != "delivered" || final.SendID != "state-0001-a" {
		t.Fatalf("compose_state = %+v, want delivered for the same send", final)
	}
}

func untilFrame(t *testing.T, tc *testClient, kind string) frame {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		_ = tc.c.raw.SetReadDeadline(deadline)
		message, err := tc.c.read()
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if message.Type == kind {
			return message
		}
	}
	t.Fatalf("no %s frame", kind)
	return frame{}
}

// Her composer send waits too, since its Enter would submit her draft with it (COI-4618).
func TestComposeWaitsBehindADraftInTheBox(t *testing.T) {
	testDaemon(t)
	seat := dialTest(t)
	seat.spawn("scientist-evie", "scientist", "Evie", `printf 'READY\033[?2004h\n'; cat`)
	seat.until("READY")
	time.Sleep(1600 * time.Millisecond)
	if err := seat.c.write(frame{Type: "input", Session: "scientist-evie", Data: []byte("half a thou")}); err != nil {
		t.Fatalf("type: %v", err)
	}
	seat.until("half a thou")
	phone := dialTest(t)
	send := frame{Type: "compose", Session: "scientist-evie", SendID: "draft-0001-a", Body: "sent from the phone"}
	var state frame
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		reply, err := phone.c.request(send)
		if err != nil {
			t.Fatalf("compose: %v", err)
		}
		if state = reply; state.Message.State == "held" || time.Now().After(deadline) {
			break
		}
	}
	if state.Message.State != "held" || !strings.Contains(state.Message.Reason, "unsent draft") {
		t.Fatalf("a composer send over a draft = %+v, want held", state.Message)
	}
	if err := seat.c.write(frame{Type: "input", Session: "scientist-evie", Data: []byte("\r")}); err != nil {
		t.Fatalf("send the draft: %v", err)
	}
	seat.until("sent from the phone")
	if strings.Contains(seat.output.String(), "half a thousent") {
		t.Fatalf("the draft went in with the composer send: %q", seat.output.String())
	}
}

func TestComposeRefusesAnotherMessageUnderTheSameID(t *testing.T) {
	testDaemon(t)
	composeSeat(t, "scientist-evie")
	phone := dialTest(t)
	if _, err := phone.c.request(frame{Type: "compose", Session: "scientist-evie", SendID: "reuse-0001-a", Body: "first"}); err != nil {
		t.Fatalf("compose: %v", err)
	}
	if _, err := phone.c.request(frame{Type: "compose", Session: "scientist-evie", SendID: "reuse-0001-a", Body: "second"}); err == nil ||
		!strings.Contains(err.Error(), "already names another message") {
		t.Fatalf("the same id with other words must be refused, got %v", err)
	}
}

func TestComposeRefusesWhatItCannotHold(t *testing.T) {
	testDaemon(t)
	composeSeat(t, "scientist-evie")
	phone := dialTest(t)
	for name, f := range map[string]frame{
		"no id":         {Session: "scientist-evie", Body: "hi"},
		"short id":      {Session: "scientist-evie", SendID: "abc", Body: "hi"},
		"empty":         {Session: "scientist-evie", SendID: "empty-0001-a", Body: "  "},
		"no such seat":  {Session: "ghost", SendID: "ghost-0001-a", Body: "hi"},
		"foreign image": {Session: "scientist-evie", SendID: "image-0001-a", Paths: []string{"/etc/passwd"}},
	} {
		f.Type = "compose"
		if _, err := phone.c.request(f); err == nil {
			t.Errorf("%s: compose was taken, want a refusal", name)
		}
	}
}

func TestComposedTextPastesEachPathAloneThenTheWords(t *testing.T) {
	lead, text := composedText("look", []string{"/i/a b.png", "/i/c.png"}, true)
	if len(lead) != 2 || lead[0] != "\x1b[200~/i/a b.png\x1b[201~" {
		t.Fatalf("lead = %q, want each path pasted alone", lead)
	}
	if want := "[Attached image 1 of 2: /i/a b.png] [Attached image 2 of 2: /i/c.png] look"; text != want {
		t.Fatalf("text = %q, want %q", text, want)
	}
	if lead, text := composedText("look", []string{"/i/a b.png"}, false); lead != nil || text != `/i/a\ b.png look` {
		t.Fatalf("no paste: lead %q text %q, want the path escaped and joined", lead, text)
	}
	if _, text := composedText("", []string{"/i/a.png"}, true); text != "[Attached image: /i/a.png]" {
		t.Fatalf("a path alone still gets its words: %q", text)
	}
}

// A restarted daemon must recognise a retry of a send it settled before.
func TestComposedIDsSurviveARestart(t *testing.T) {
	before := newDaemon(func(string, ...any) {})
	settled := &pendingSend{msg: peerMessage{ID: "kept-0001-a", State: "delivered", Target: "scientist-evie"}, text: "hi", d: before, human: true, done: make(chan struct{})}
	close(settled.done)
	before.rememberComposed("scientist-evie", settled)
	kept := before.composedFor("scientist-evie")
	if len(kept) != 1 || kept[0].State != "delivered" {
		t.Fatalf("kept = %+v, want the settled send", kept)
	}
	if other := before.composedFor("someone-else"); len(other) != 0 {
		t.Fatalf("another seat's file kept %+v", other)
	}
	after := newDaemon(func(string, ...any) {})
	after.restoreComposed("scientist-evie", kept)
	entry := after.composed["kept-0001-a"]
	if entry == nil || entry.p.snapshot().State != "delivered" || entry.digest != kept[0].Digest {
		t.Fatalf("restored = %+v, want the same send, settled", entry)
	}
}
