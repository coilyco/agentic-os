package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// limitView is a seat whose last turn stopped on its plan's usage limit, with when it
// resets if known. See references/seat-state.md in tooling-aterm-client.
type limitView struct {
	Until *time.Time `json:"until,omitempty"`
	Over  bool       `json:"over,omitempty"`
	// Card is a claude seat sitting at the usage-limit menu, which no one has answered.
	Card bool `json:"card,omitempty"`
}

// limitReading is what the rollout said, kept on the session until it is read again.
type limitReading struct {
	until time.Time
	card  bool
}

// view is the reading as a client sees it at now, nil for no limit.
func (r *limitReading) view(now time.Time) *limitView {
	if r == nil {
		return nil
	}
	if r.until.IsZero() {
		return &limitView{Card: r.card}
	}
	until := r.until.UTC()
	return &limitView{Until: &until, Over: !now.Before(r.until), Card: r.card}
}

func sameLimit(a, b *limitReading) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.until.Equal(b.until) && a.card == b.card
}

// codexUsageLimitExceeded is codex's error code for a turn its plan's limit stopped.
const codexUsageLimitExceeded = `"usage_limit_exceeded"`

// codexLimitLine is the part of a rollout line that says a turn began or ended, and
// what the plan's rate-limit windows read.
type codexLimitLine struct {
	Type    string `json:"type"`
	Payload struct {
		Type  string `json:"type"`
		Error *struct {
			Info json.RawMessage `json:"codex_error_info"`
		} `json:"error"`
		RateLimits *struct {
			LimitID   string       `json:"limit_id"`
			Primary   *codexWindow `json:"primary"`
			Secondary *codexWindow `json:"secondary"`
		} `json:"rate_limits"`
	} `json:"payload"`
}

type codexWindow struct {
	Used   float64 `json:"used_percent"`
	Resets int64   `json:"resets_at"`
}

// codexLimit reads whether the latest turn ended on the usage limit, and when it resets.
// A premium count with null windows follows the codex one, so it is skipped.
func codexLimit(lines [][]byte) *limitReading {
	var stopped *limitReading
	for index := len(lines) - 1; index >= 0; index-- {
		var line codexLimitLine
		if json.Unmarshal(lines[index], &line) != nil || line.Type != "event_msg" {
			continue
		}
		switch line.Payload.Type {
		case "task_started":
			return stopped
		case "task_complete":
			if stopped != nil {
				return stopped
			}
			if line.Payload.Error == nil || !bytes.Equal(bytes.TrimSpace(line.Payload.Error.Info), []byte(codexUsageLimitExceeded)) {
				return nil
			}
			stopped = &limitReading{}
		case "token_count":
			limits := line.Payload.RateLimits
			if stopped == nil || limits == nil || (limits.LimitID != "" && limits.LimitID != "codex") {
				continue
			}
			for _, window := range []*codexWindow{limits.Primary, limits.Secondary} {
				if window != nil && window.Used >= 100 && window.Resets > 0 {
					stopped.until = latest(stopped.until, time.Unix(window.Resets, 0).UTC())
				}
			}
			if limits.Primary != nil || limits.Secondary != nil {
				return stopped
			}
		}
	}
	return stopped
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// claudeLimitMenu is the row claude's usage-limit menu leads with. It never times out
// (COI-5354).
const claudeLimitMenu = "Stop and wait for limit to reset"

// claudeLimitReset reads the line the menu sits under: "resets Dec 18, 10pm (UTC)", or
// "resets 3pm (UTC)" for a limit that clears the same day.
var claudeLimitReset = regexp.MustCompile(`resets (?:([A-Z][a-z]{2}) (\d{1,2}), )?(\d{1,2})(?::(\d{2}))?\s?([ap]m)(?: \(([^)]+)\))?`)

// claudeLimitCard reads whether the screen is the usage-limit menu, and when it resets.
// since is when the seat reached it, which a reset with no date counts forward from.
func claudeLimitCard(lines []string, since time.Time) *limitReading {
	// Joined, since a narrow screen wraps "resets Dec" from "18, 10pm (UTC)".
	text := strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
	if !strings.Contains(text, claudeLimitMenu) {
		return nil
	}
	reading := &limitReading{card: true}
	if all := claudeLimitReset.FindAllStringSubmatch(text, -1); len(all) > 0 {
		reading.until = claudeResetTime(all[len(all)-1], since)
	}
	return reading
}

// claudeResetTime is the moment a match of claudeLimitReset names, zero when its zone is
// not one this host knows.
func claudeResetTime(m []string, since time.Time) time.Time {
	zone := time.UTC
	if m[6] != "" {
		loaded, err := time.LoadLocation(m[6])
		if err != nil {
			return time.Time{}
		}
		zone = loaded
	}
	hour, _ := strconv.Atoi(m[3])
	minute, _ := strconv.Atoi(m[4])
	hour %= 12
	if m[5] == "pm" {
		hour += 12
	}
	local := since.In(zone)
	if m[1] == "" {
		at := time.Date(local.Year(), local.Month(), local.Day(), hour, minute, 0, 0, zone)
		if at.Before(since) {
			at = at.AddDate(0, 0, 1)
		}
		return at.UTC()
	}
	month, ok := monthNumber(m[1])
	if !ok {
		return time.Time{}
	}
	day, _ := strconv.Atoi(m[2])
	at := time.Date(local.Year(), month, day, hour, minute, 0, 0, zone)
	if at.Before(since.AddDate(0, 0, -1)) {
		at = at.AddDate(1, 0, 0)
	}
	return at.UTC()
}

func monthNumber(abbreviation string) (time.Month, bool) {
	for month := time.January; month <= time.December; month++ {
		if month.String()[:3] == abbreviation {
			return month, true
		}
	}
	return 0, false
}
