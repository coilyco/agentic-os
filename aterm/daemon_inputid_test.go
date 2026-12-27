package main

import (
	"slices"
	"strings"
	"testing"
)

// typesWithID sends keys with the client's id and reports whether the link answers after.
func typesWithID(link *testClient, session, id, keys string) bool {
	_ = link.c.write(frame{Type: "input", Session: session, InputID: id, Data: []byte(keys)})
	_, err := link.c.request(frame{Type: "list"})
	return err == nil
}

// sixteen bytes is one od row, so each typing shows as one copy of it.
const inputRow = "abcdefghijklmnop"

// COI-5474: the dead link's frame is read before the newer dial's hello, so the daemon
// types it, and the resend on the new link carries the same id.
func TestARepeatedInputIDTypesOnce(t *testing.T) {
	testDaemon(t)
	seat := composeSeat(t, "scientist-evie")
	stale := attachLink(t, "page-one-1", 1, "scientist-evie")
	if !typesWithID(stale, "scientist-evie", "input-0001-a", inputRow) {
		t.Fatal("the first dial should be read")
	}
	fresh := attachLink(t, "page-one-1", 2, "scientist-evie")
	if !typesWithID(fresh, "scientist-evie", "input-0001-a", inputRow) {
		t.Fatal("a repeat is dropped, not an error")
	}
	if !typesWithID(fresh, "scientist-evie", "input-0002-a", "zyxwvutsrqponmlk") {
		t.Fatal("a new id should type")
	}
	seat.untilMatch("the later input", func(out string) bool { return strings.Contains(squeezed(out), "zyxwvutsrqponmlk") })
	if got := strings.Count(squeezed(seat.output.String()), inputRow); got != 1 {
		t.Fatalf("typed %d times, want once: %q", got, seat.output.String())
	}
}

func TestInputWithNoIDTypesEveryTime(t *testing.T) {
	testDaemon(t)
	seat := composeSeat(t, "scientist-evie")
	link := attachLink(t, "page-one-1", 1, "scientist-evie")
	types(link, "scientist-evie", inputRow)
	types(link, "scientist-evie", inputRow)
	seat.untilMatch("both", func(out string) bool { return strings.Count(squeezed(out), inputRow) == 2 })
}

func TestAnInputIDOnOtherBytesIsRefused(t *testing.T) {
	testDaemon(t)
	composeSeat(t, "scientist-evie")
	link := attachLink(t, "page-one-1", 1, "scientist-evie")
	if !typesWithID(link, "scientist-evie", "input-0003-a", "one") {
		t.Fatal("first input")
	}
	_, err := link.c.request(frame{Type: "input", Session: "scientist-evie", InputID: "input-0003-a", Data: []byte("two")})
	if err == nil || !strings.Contains(err.Error(), "already names other input") {
		t.Fatalf("err = %v, want the id refused", err)
	}
	_, err = link.c.request(frame{Type: "input", Session: "scientist-evie", InputID: "x", Data: []byte("one")})
	if err == nil || !strings.Contains(err.Error(), "8 to 64") {
		t.Fatalf("err = %v, want a bad id refused", err)
	}
}

func TestWelcomeNamesTheInputIDFeature(t *testing.T) {
	testDaemon(t)
	client := dialTest(t)
	if !slices.Contains(client.c.features, inputIDFeature) {
		t.Fatalf("welcome features = %v, want %s", client.c.features, inputIDFeature)
	}
}
