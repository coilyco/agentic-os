package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The fixture is a real rollout's last turn, cut to the fields read, no account values.
func TestARolloutStoppedOnTheUsageLimitReadsAsLimitedUntilItsReset(t *testing.T) {
	lines, err := fileTailLines(filepath.Join("testdata", "codex-rollouts", "usage-limit.jsonl"), contextTail)
	if err != nil {
		t.Fatal(err)
	}
	reading := codexLimit(lines)
	reset := time.Date(2026, 11, 29, 21, 50, 37, 0, time.UTC)
	if reading == nil || !reading.until.Equal(reset) {
		t.Fatalf("reading = %+v, want limited until %s", reading, reset)
	}
	if view := reading.view(reset.Add(-time.Minute)); view.Until == nil || !view.Until.Equal(reset) || view.Over {
		t.Fatalf("before the reset: %+v", view)
	}
	if view := reading.view(reset); !view.Over {
		t.Fatalf("at the reset the limit is over: %+v", view)
	}
	if got := limitWords(reading.view(reset.Add(-time.Minute)), time.FixedZone("PST", -8*3600)); got != "usage limit until 1:50PM" {
		t.Fatalf("agents line = %q", got)
	}
	if context := codexContextOf(lines, ""); context == nil || context.Tokens != 62421 {
		t.Fatalf("the same read still finds the context: %+v", context)
	}
}

func TestATurnStartedAfterTheLimitOrEndedCleanlyIsNotLimited(t *testing.T) {
	stopped, err := os.ReadFile(filepath.Join("testdata", "codex-rollouts", "usage-limit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	resumed := append(stopped, []byte(`{"type":"event_msg","payload":{"type":"task_started"}}`+"\n")...)
	path := filepath.Join(t.TempDir(), "r.jsonl")
	if err := os.WriteFile(path, resumed, 0o600); err != nil {
		t.Fatal(err)
	}
	lines, _ := fileTailLines(path, contextTail)
	if reading := codexLimit(lines); reading != nil {
		t.Fatalf("a new turn ends the limit reading: %+v", reading)
	}
	clean := [][]byte{
		[]byte(`{"type":"event_msg","payload":{"type":"token_count","rate_limits":{"limit_id":"codex","primary":{"used_percent":100,"resets_at":1795989037}}}}`),
		[]byte(`{"type":"event_msg","payload":{"type":"task_complete","error":null}}`),
	}
	if reading := codexLimit(clean); reading != nil {
		t.Fatalf("a full window with a turn that ended cleanly is not a stop: %+v", reading)
	}
}

func TestALimitWithNoFullWindowStillReadsLimitedWithNoResetTime(t *testing.T) {
	lines := [][]byte{
		[]byte(`{"type":"event_msg","payload":{"type":"token_count","rate_limits":{"limit_id":"codex","primary":{"used_percent":40,"resets_at":1795989037}}}}`),
		[]byte(`{"type":"event_msg","payload":{"type":"task_complete","error":{"codex_error_info":"usage_limit_exceeded"}}}`),
	}
	reading := codexLimit(lines)
	if reading == nil || !reading.until.IsZero() {
		t.Fatalf("reading = %+v", reading)
	}
	if view := reading.view(time.Now()); view.Until != nil || view.Over || limitWords(view, time.UTC) != "usage limit, reset time unknown" {
		t.Fatalf("view = %+v", view)
	}
}

// Through the daemon's own refresh: the rollout's stop reaches the seat's view, and so
// the agents list and every session frame, and a turn after it clears the mark.
func TestACodexSeatStoppedOnItsLimitCarriesItInItsViewUntilANewTurn(t *testing.T) {
	c := newContextDaemon(t)
	fixture, err := os.ReadFile(filepath.Join("testdata", "codex-rollouts", "usage-limit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	meta, err := os.ReadFile(c.codexF)
	if err != nil {
		t.Fatal(err)
	}
	// The rollout's session_meta line is how the daemon finds it, so it stays first.
	meta = meta[:strings.IndexByte(string(meta), '\n')+1]
	writeLines(t, c.codexF, string(meta)+strings.TrimSpace(string(fixture)))
	c.d.refreshContexts()
	view := c.codex.view()
	if view.Limit == nil || view.Limit.Until == nil || view.Limit.Until.Unix() != 1795989037 {
		t.Fatalf("limit = %+v", view.Limit)
	}
	if raw, _ := json.Marshal(view); !strings.Contains(string(raw), `"limit":{"until":"2026-11-29T21:50:37Z","over":true}`) {
		t.Fatalf("the frame should carry the limit, over by now: %s", raw)
	}
	if c.claude.view().Limit != nil {
		t.Fatal("a claude seat reads no codex limit")
	}
	writeLines(t, c.codexF, string(meta)+string(fixture)+`{"type":"event_msg","payload":{"type":"task_started"}}`)
	c.d.refreshContexts()
	if got := c.codex.view().Limit; got != nil {
		t.Fatalf("a new turn clears the limit: %+v", got)
	}
}
