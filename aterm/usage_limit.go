package main

import (
	"bytes"
	"encoding/json"
	"time"
)

// limitView is a seat whose last turn stopped on its plan's usage limit, with when it
// resets if known. See references/seat-state.md in tooling-aterm-client.
type limitView struct {
	Until *time.Time `json:"until,omitempty"`
	Over  bool       `json:"over,omitempty"`
}

// limitReading is what the rollout said, kept on the session until it is read again.
type limitReading struct {
	until time.Time
}

// view is the reading as a client sees it at now, nil for no limit.
func (r *limitReading) view(now time.Time) *limitView {
	if r == nil {
		return nil
	}
	if r.until.IsZero() {
		return &limitView{}
	}
	until := r.until.UTC()
	return &limitView{Until: &until, Over: !now.Before(r.until)}
}

func sameLimit(a, b *limitReading) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.until.Equal(b.until)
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
