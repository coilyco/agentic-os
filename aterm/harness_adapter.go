package main

import "regexp"

// What aterm reads of a harness and how it drives one (COI-5602). A harness has what it
// can read, and a missing capability reads as unknown, as in usage_limit_harness.go.

// screenReader is a harness's words on screen: the cards that hold it for a person, a
// mark only a running turn shows, and its empty input box.
type screenReader interface {
	heldScreens() []screenSignature
	busyMark() *regexp.Regexp
	idleMark() *regexp.Regexp
}

// liveBoxReader tells a live input box from a dialog drawn over a stale one.
type liveBoxReader interface{ liveInputBox(text string) bool }

// noticeReader reads the warnings and settings a harness's chrome shows its user.
type noticeReader interface {
	notices(lines []string) (found []string, whole bool)
	screenSettings(lines []string) harnessView
}

// backgroundReader counts the tasks a harness's footer says it is running.
type backgroundReader interface {
	backgroundCount(lines []string) (count int, known bool)
}

// boxReader finds a harness's input box and says whether it still holds text.
type boxReader interface {
	boxHolds(lines []string, text string) (readable, holds bool)
}

// commandWords are the lines a harness reads as "quit cleanly" and "start over". An empty
// one means none, so no exit gets the signal alone and no clear is refused.
type commandWords interface {
	exitCommand() string
	clearCommand() string
}

// harnessAdapters is every harness aterm knows, by seat name. An unlisted seat reads
// unknown everywhere.
var harnessAdapters = map[string]any{
	"claude":   claudeAdapter{},
	"codex":    codexAdapter{},
	"goose":    gooseAdapter{},
	"opencode": opencodeAdapter{},
}

// capability is the seat's adapter as one capability, and whether it has it.
func capability[T any](seat string) (T, bool) {
	found, ok := harnessAdapters[seat].(T)
	return found, ok
}

// heldScreensOf are the screens that hold a seat for a person, or none.
func heldScreensOf(seat string) []screenSignature {
	if reader, ok := capability[screenReader](seat); ok {
		return reader.heldScreens()
	}
	return nil
}

// busyMarkOf is the text a seat shows only while a turn runs, or nil.
func busyMarkOf(seat string) *regexp.Regexp {
	if reader, ok := capability[screenReader](seat); ok {
		return reader.busyMark()
	}
	return nil
}

// idleMarkOf is a seat's empty input box, or nil.
func idleMarkOf(seat string) *regexp.Regexp {
	if reader, ok := capability[screenReader](seat); ok {
		return reader.idleMark()
	}
	return nil
}

// exitCommandOf is the line that has a seat quit cleanly, and whether it has one.
func exitCommandOf(seat string) (string, bool) {
	if words, ok := capability[commandWords](seat); ok {
		return words.exitCommand(), words.exitCommand() != ""
	}
	return "", false
}

// clearCommandOf is the line that has a seat start over, and whether it has one.
func clearCommandOf(seat string) (string, bool) {
	if words, ok := capability[commandWords](seat); ok {
		return words.clearCommand(), words.clearCommand() != ""
	}
	return "", false
}
