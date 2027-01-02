package main

import (
	"slices"
	"testing"
)

// COI-6524: a coordinator seat reads and changes Kai's pins, and her client hears it.
func TestACoordinatorSeatPinsAndUnpinsForThePerson(t *testing.T) {
	coordinator, _ := notifyRig(t, daemonOptions{})
	person := subscribedClient(t)
	_ = nextFrame(t, person, "pins")

	reply, err := dialTest(t).c.request(frame{Type: "seat_pin", Token: coordinator, Session: "scientist-evie", Pinned: yes()})
	if err != nil || reply.Pins == nil || !slices.Equal(reply.Pins.Pinned, []string{"scientist-evie"}) {
		t.Fatalf("seat_pin = %+v, %v", reply, err)
	}
	if heard := nextFrame(t, person, "pins").Pins; !slices.Equal(heard.Pinned, []string{"scientist-evie"}) {
		t.Fatalf("Kai's client hears the pin live: %+v", heard)
	}
	read, err := dialTest(t).c.request(frame{Type: "seat_pins", Token: coordinator})
	if err != nil || read.Pins == nil || !slices.Equal(read.Pins.Pinned, []string{"scientist-evie"}) {
		t.Fatalf("seat_pins = %+v, %v", read, err)
	}
	gone, err := dialTest(t).c.request(frame{Type: "seat_pin", Token: coordinator, Session: "scientist-evie", Pinned: no()})
	if err != nil || len(gone.Pins.Pinned) != 0 || !slices.Equal(gone.Pins.Unpinned, []string{"scientist-evie"}) {
		t.Fatalf("an unpin clears the pin and is kept against a role default: %+v, %v", gone, err)
	}
}

func TestASeatPinIsKeptAsAQuietNoticeNamingTheSeat(t *testing.T) {
	coordinator, _ := notifyRig(t, daemonOptions{})
	person := subscribedClient(t)
	if _, err := dialTest(t).c.request(frame{Type: "seat_pin", Token: coordinator, Session: "scientist-evie", Pinned: yes()}); err != nil {
		t.Fatal(err)
	}
	event := nextFrame(t, person, "notify").Notify
	if event == nil || !event.Quiet || event.Session != "eng-platform-beetle-ox" || event.Body != "Beetle-Ox pinned scientist-evie." {
		t.Fatalf("the pin leaves a quiet notice: %+v", event)
	}
}

func TestOnlyACoordinatorSeatMayReadOrChangeThePins(t *testing.T) {
	coordinator, worker := notifyRig(t, daemonOptions{})
	for _, c := range []struct {
		name, token, reason string
		message             frame
	}{
		{"a worker writes", worker, reasonNotCoordinator, frame{Type: "seat_pin", Session: "scientist-evie", Pinned: yes()}},
		{"a worker reads", worker, reasonNotCoordinator, frame{Type: "seat_pins"}},
		{"no live seat", "no-such-token", "", frame{Type: "seat_pins"}},
		{"a bad seat name", coordinator, "", frame{Type: "seat_pin", Session: "bad name", Pinned: yes()}},
		{"no pinned flag", coordinator, "", frame{Type: "seat_pin", Session: "scientist-evie"}},
	} {
		c.message.Token = c.token
		reply, err := dialTest(t).c.request(c.message)
		if err == nil || reply.Reason != c.reason {
			t.Errorf("%s: %+v, %v, want a refusal with reason %q", c.name, reply, err, c.reason)
		}
	}
	read, err := dialTest(t).c.request(frame{Type: "seat_pins", Token: coordinator})
	if err != nil || len(read.Pins.Pinned) != 0 {
		t.Fatalf("a refused write changes nothing: %+v, %v", read, err)
	}
}
