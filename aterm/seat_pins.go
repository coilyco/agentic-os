package main

import "errors"

// seatPinsCall is the one path the seat-pin MCP tools use: read the set, or pin or unpin
// one seat, as the token's seat. A refusal returns the daemon's reason in front.
func seatPinsCall(request frame) (frame, error) {
	return seatCall(request, withReason(reasonNoSeatPins, errors.New("the running treehouse daemon predates seat pins. "+
		"It restarts on the upgraded binary after five idle minutes")), seatPinsFeature)
}

// seatPinsView is the set as a seat reads it. A pinned_by_default role starts pinned
// unless its seat is in unpinned.
type seatPinsView struct {
	Pinned   []string `json:"pinned"`
	Unpinned []string `json:"unpinned"`
}

func seatPinsViewOf(reply frame) seatPinsView {
	view := seatPinsView{Pinned: []string{}, Unpinned: []string{}}
	if reply.Pins != nil {
		view.Pinned = append(view.Pinned, reply.Pins.Pinned...)
		view.Unpinned = append(view.Unpinned, reply.Pins.Unpinned...)
	}
	return view
}
