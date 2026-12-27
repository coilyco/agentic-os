package main

import "time"

// usageLimits is how one harness meets its plan's usage limit (COI-5603). Reading a
// limit and answering it differ by harness, and the rest of the daemon does not.
type usageLimits interface {
	// fromScreen reads a limit menu a waiting seat sits on, nil for none. since is
	// when the seat reached it.
	fromScreen(lines []string, since time.Time) *limitReading
	// fromRollout reads whether the harness's own record says the last turn stopped
	// on the limit, nil for no limit.
	fromRollout(lines [][]byte) *limitReading
	// dismissal is the keys that close the limit menu without choosing a row, and
	// their name. No keys means the daemon never answers it.
	dismissal() (keys []byte, name string)
}

// noUsageLimits reads nothing and answers nothing.
type noUsageLimits struct{}

func (noUsageLimits) fromScreen([]string, time.Time) *limitReading { return nil }
func (noUsageLimits) fromRollout([][]byte) *limitReading           { return nil }
func (noUsageLimits) dismissal() ([]byte, string)                  { return nil, "" }

type claudeUsageLimits struct{ noUsageLimits }

func (claudeUsageLimits) fromScreen(lines []string, since time.Time) *limitReading {
	return claudeLimitCard(lines, since)
}

// Escape is the menu's own cancel. Never Enter: the menu's other rows can switch the
// seat to paid usage.
func (claudeUsageLimits) dismissal() ([]byte, string) { return []byte{0x1b}, "Escape" }

type codexUsageLimits struct{ noUsageLimits }

func (codexUsageLimits) fromRollout(lines [][]byte) *limitReading { return codexLimit(lines) }

// goose is a stated no-op: no goose limit screen or record has been captured to match
// against, so guessing at one would send keys into a seat on a guess.
var harnessUsageLimits = map[string]usageLimits{
	"claude": claudeUsageLimits{},
	"codex":  codexUsageLimits{},
	"goose":  noUsageLimits{},
}

// usageLimitsFor is the seat's harness, or the no-op for one not listed.
func usageLimitsFor(seat string) usageLimits {
	if limits, ok := harnessUsageLimits[seat]; ok {
		return limits
	}
	return noUsageLimits{}
}
