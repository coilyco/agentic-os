package main

import (
	"cmp"
	"context"
	"errors"
)

// seatPinsFeature is how a client knows a coordinator seat may read and change the pins,
// which pinFrame refuses to any process inside a session (COI-6524).
const (
	seatPinsFeature  = "seat-pins"
	reasonNoSeatPins = "no_seat_pins"
)

// seatPinFrame is `seat_pins` (read) and `seat_pin` (pin or unpin one seat), for a
// coordinator seat on Kai's ask. Each change is kept as a quiet notice (COI-6524).
func (d *daemon) seatPinFrame(cl *client, message frame) error {
	sender := d.byToken(message.Token)
	if sender == nil {
		return withExit(exitUsage, errors.New("seat pins speak for a session treehouse launched, and this token names no live one"))
	}
	roster, err := d.roster(context.Background())
	if err != nil {
		return withReason(reasonRosterUnavailable, withExit(exitFailure,
			errors.New("the role roster could not be read, so no seat may change the pins")))
	}
	if !coordinatorRole(roster, sender.role) {
		return withReason(reasonNotCoordinator, withExit(exitUsage,
			errors.New("only a coordinator role may read or change Kai's pins, and this seat's role is not one")))
	}
	if message.Type == "seat_pins" {
		set := d.pins.snapshot()
		return cl.c.write(frame{Type: "pins", ID: message.ID, Pins: &set})
	}
	if !validSessionName(message.Session) || message.Pinned == nil {
		return withExit(exitUsage, errors.New("seat_pin needs a seat name in session and pinned true or false"))
	}
	set, err := d.pins.apply(pinChange(message.Session, *message.Pinned))
	if err != nil {
		return err
	}
	d.broadcast(frame{Type: "pins", Pins: &set})
	d.reconcileCanonicalPins()
	settled := d.pins.snapshot()
	verb := "unpinned"
	if *message.Pinned {
		verb = "pinned"
	}
	d.ping(sender, "A seat changed your pins", cleanLine(cmp.Or(sender.identity, sender.name)+" "+verb+" "+message.Session+".", maxNotifyBody), "", notifyAsk{Quiet: true})
	return cl.c.write(frame{Type: "pins", ID: message.ID, Pins: &settled})
}
