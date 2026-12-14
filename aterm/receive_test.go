package main

import (
	"testing"
	"time"
)

// receiveWait is long enough for a loaded host and far short of the suite's own limit.
const receiveWait = 30 * time.Second

// receive is a channel receive with a deadline, so one missed event fails its test
// instead of hanging the whole suite until Go kills it (COI-4803).
func receive[T any](t testing.TB, events <-chan T, what string) T {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(receiveWait):
		t.Fatalf("no %s within %s", what, receiveWait)
		panic("unreachable")
	}
}
