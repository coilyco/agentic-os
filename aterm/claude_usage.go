package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Claude plan usage (COI-6434): one HTTPS GET and no model turn, kept as a daemon-owned
// widget. See references/widgets.md in tooling-aterm-client.
const (
	claudeUsageURL   = "https://api.anthropic.com/api/oauth/usage"
	claudeUsageBeta  = "oauth-2025-04-20"
	claudeUsageAgent = "claude-code/2.1.0"
	claudeUsageEvery = 10 * time.Minute
	claudeUsageWait  = 10 * time.Second
	claudeUsageBody  = 64 << 10
	// claudeUsageBackoff is the wait after a 429 that names no Retry-After.
	claudeUsageBackoff = 30 * time.Minute
	claudeUsageWindow  = 24 * time.Hour
	claudeUsageSamples = 200
	claudeUsageFile    = "claude-usage.json"
	claudeUsageFormat  = "aterm.claude-usage.v1"
	// claudeWarnAt is the week's percent past which a tile says so.
	claudeWarnAt = 80.0
)

// The words a failed read is logged under. Never a body, a header or the token.
const (
	usageNoLogin      = "no login"
	usageExpired      = "token expired"
	usageUnauthorized = "unauthorized"
	usageRateLimited  = "rate limited"
	usageUnreachable  = "unreachable"
	usageUnexpected   = "unexpected answer"
)

// claudeLogin is the login a host holds. The token stays inside this package's one
// request, and the account is a digest, since the set it keys goes to peers.
type claudeLogin struct {
	token   string
	account string
	expires time.Time
}

// claudeCredentialPaths is where Claude Code keeps its login: the daemon's config
// directory, the shared seats directory, then the host's own.
func claudeCredentialPaths(home, configDir string) []string {
	var paths []string
	if configDir != "" {
		paths = append(paths, filepath.Join(configDir, ".credentials.json"))
	}
	return append(paths,
		filepath.Join(home, ".claude-seats", ".credentials.json"),
		filepath.Join(home, ".claude", ".credentials.json"))
}

// readClaudeLogin is the unexpired token that lasts longest. It never refreshes one:
// a refresh token is single use, so spending it would sign a running seat out.
func readClaudeLogin(paths []string, now time.Time) (claudeLogin, string) {
	var best claudeLogin
	word := usageNoLogin
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var file struct {
			OAuth struct {
				AccessToken string `json:"accessToken"`
				ExpiresAt   int64  `json:"expiresAt"`
				AccountUUID string `json:"accountUuid"`
			} `json:"claudeAiOauth"`
		}
		if json.Unmarshal(raw, &file) != nil || strings.TrimSpace(file.OAuth.AccessToken) == "" {
			continue
		}
		token := strings.TrimSpace(file.OAuth.AccessToken)
		expires := time.UnixMilli(file.OAuth.ExpiresAt)
		if !expires.After(now.Add(time.Minute)) {
			word = usageExpired
			continue
		}
		if best.token != "" && !expires.After(best.expires) {
			continue
		}
		best = claudeLogin{token: token, expires: expires, account: claudeAccountKey(file.OAuth.AccountUUID)}
		word = ""
	}
	return best, word
}

// claudeAccountKey is a digest of the account id, or "" when the file has none.
func claudeAccountKey(id string) string {
	if strings.TrimSpace(id) == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("claude-usage:" + strings.TrimSpace(id)))
	return hex.EncodeToString(sum[:8])
}

// usageWindow is one of the two windows a plan limits.
type usageWindow struct {
	Percent  float64
	Known    bool
	ResetsAt time.Time
}

// usageReading is one reading.
type usageReading struct {
	Week, FiveHour usageWindow
	Extra          bool
	At             time.Time
}

func readWindow(raw *struct {
	Precise  *float64 `json:"utilization_precise"`
	Rounded  *float64 `json:"utilization"`
	ResetsAt string   `json:"resets_at"`
}) usageWindow {
	if raw == nil {
		return usageWindow{}
	}
	percent := raw.Precise
	if percent == nil {
		percent = raw.Rounded
	}
	if percent == nil || math.IsNaN(*percent) || math.IsInf(*percent, 0) || *percent < 0 || *percent > 1000 {
		return usageWindow{}
	}
	window := usageWindow{Percent: *percent, Known: true}
	if at, err := time.Parse(time.RFC3339, raw.ResetsAt); err == nil {
		window.ResetsAt = at.UTC()
	}
	return window
}

// fetchClaudeUsage is the poll's one request. It starts no process and asks no model, so
// it costs no plan usage. The last result is the wait a rate limit asked for.
func fetchClaudeUsage(ctx context.Context, client *http.Client, endpoint, token string, now time.Time) (usageReading, string, time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, claudeUsageWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return usageReading{}, usageUnreachable, 0
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("anthropic-beta", claudeUsageBeta)
	request.Header.Set("User-Agent", claudeUsageAgent)
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return usageReading{}, usageUnreachable, 0
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return usageReading{}, usageUnauthorized, 0
	case response.StatusCode == http.StatusTooManyRequests:
		wait := claudeUsageBackoff
		if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
			wait = min(time.Duration(seconds)*time.Second, time.Hour)
		}
		return usageReading{}, usageRateLimited, wait
	case response.StatusCode != http.StatusOK:
		return usageReading{}, usageUnexpected, 0
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, claudeUsageBody))
	if err != nil {
		return usageReading{}, usageUnreachable, 0
	}
	type window = struct {
		Precise  *float64 `json:"utilization_precise"`
		Rounded  *float64 `json:"utilization"`
		ResetsAt string   `json:"resets_at"`
	}
	var answer struct {
		FiveHour *window `json:"five_hour"`
		SevenDay *window `json:"seven_day"`
		Extra    struct {
			Enabled bool `json:"is_enabled"`
		} `json:"extra_usage"`
	}
	if json.Unmarshal(body, &answer) != nil {
		return usageReading{}, usageUnexpected, 0
	}
	reading := usageReading{Week: readWindow(answer.SevenDay), FiveHour: readWindow(answer.FiveHour), Extra: answer.Extra.Enabled, At: now.UTC()}
	if !reading.Week.Known && !reading.FiveHour.Known {
		return usageReading{}, usageUnexpected, 0
	}
	return reading, "", 0
}

// usageSample is one week reading kept for the pace line.
type usageSample struct {
	At       time.Time `json:"at"`
	Percent  float64   `json:"percent"`
	ResetsAt time.Time `json:"resets_at"`
}

type usageHistory struct {
	Format  string        `json:"format"`
	Samples []usageSample `json:"samples"`
}

// addSample keeps the last day of this week's readings. A new week starts the list over,
// which a reset time that moved, or a percent that fell, says.
func addSample(samples []usageSample, reading usageReading) []usageSample {
	if !reading.Week.Known {
		return samples
	}
	if n := len(samples); n > 0 {
		last := samples[n-1]
		moved := reading.Week.ResetsAt.Sub(last.ResetsAt).Abs() > time.Hour
		if moved || reading.Week.Percent < last.Percent-0.5 {
			samples = nil
		}
	}
	samples = append(samples, usageSample{At: reading.At, Percent: reading.Week.Percent, ResetsAt: reading.Week.ResetsAt})
	kept := samples[:0:0]
	for _, each := range samples {
		if reading.At.Sub(each.At) <= claudeUsageWindow {
			kept = append(kept, each)
		}
	}
	if len(kept) > claudeUsageSamples {
		kept = kept[len(kept)-claudeUsageSamples:]
	}
	return kept
}

func loadUsageHistory(path string) []usageSample {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var history usageHistory
	if json.Unmarshal(raw, &history) != nil || history.Format != claudeUsageFormat {
		return nil
	}
	return history.Samples
}

func keepUsageHistory(path string, samples []usageSample) error {
	encoded, err := json.Marshal(usageHistory{Format: claudeUsageFormat, Samples: samples})
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), 0o700)
	}
	if err == nil {
		err = writeFileAtomic(path, encoded, 0o600)
	}
	return err
}

// usageWhen is a moment as this tile words it. A tile cannot format for the device it
// lands on, so the writer says UTC, and the client home draws the raw time in local.
func usageWhen(at time.Time) string { return at.UTC().Format("Mon 15:04") + " UTC" }

// usagePace words the week's rate over the last day of readings, and gives the moment it
// reaches 100 when that comes before the week resets.
func usagePace(samples []usageSample, reading usageReading) (string, time.Time) {
	if !reading.Week.Known {
		return "No week reading", time.Time{}
	}
	if reading.Week.Percent >= 100 {
		return "The week is used up // resets " + usageWhen(reading.Week.ResetsAt), time.Time{}
	}
	var first *usageSample
	for i := range samples {
		if reading.At.Sub(samples[i].At) <= claudeUsageWindow {
			first = &samples[i]
			break
		}
	}
	if first == nil || reading.At.Sub(first.At) < 30*time.Minute {
		return "Pace needs a few more readings", time.Time{}
	}
	rate := (reading.Week.Percent - first.Percent) / reading.At.Sub(first.At).Hours()
	if rate <= 0.01 {
		return "At today's rate the week never runs out", time.Time{}
	}
	out := reading.At.Add(time.Duration((100 - reading.Week.Percent) / rate * float64(time.Hour)))
	if !reading.Week.ResetsAt.IsZero() && !out.Before(reading.Week.ResetsAt) {
		return "At today's rate the week lasts until it resets", time.Time{}
	}
	return "At today's rate the week runs out around " + usageWhen(out), out
}

// windowData is one window as the widget's data holds it. Percent is a number, so the
// bar draws, and it is left out of an unknown window, which draws no bar.
func windowData(name string, window usageWindow) map[string]any {
	if !window.Known {
		return map[string]any{"label": name + " // no reading", "resets": ""}
	}
	data := map[string]any{"percent": math.Round(window.Percent*10) / 10}
	label := fmt.Sprintf("%s %.1f%%", name, window.Percent)
	if name == "Week" && window.Percent >= claudeWarnAt {
		label += fmt.Sprintf(" // over %.0f%%", claudeWarnAt)
	}
	data["label"] = label
	data["resets"] = ""
	if !window.ResetsAt.IsZero() {
		data["resets_at"] = window.ResetsAt.Format(time.RFC3339)
		data["resets"] = "resets " + usageWhen(window.ResetsAt)
	}
	return data
}

// usageData is the widget's data object, and all a client of any host is given. It holds
// numbers and words, never the token, the account or a header.
func usageData(reading usageReading, samples []usageSample) json.RawMessage {
	pace, out := usagePace(samples, reading)
	data := map[string]any{
		"week":        windowData("Week", reading.Week),
		"five_hour":   windowData("5-hour", reading.FiveHour),
		"extra_usage": reading.Extra,
		"pace":        pace,
		"warn":        reading.Week.Known && reading.Week.Percent >= claudeWarnAt,
		"read_at":     reading.At.Format(time.RFC3339),
	}
	if !out.IsZero() {
		data["runs_out_at"] = out.UTC().Format(time.RFC3339)
	}
	encoded, _ := json.Marshal(data)
	return encoded
}

// claudeUsageDefinition is the tile. Its source is push because no seat and no url feeds
// it: the daemon writes it itself, and a seat is refused it.
const claudeUsageDefinition = `{"format":"treehouse.widget.v1","title":"Claude plan usage","source":{"kind":"push"},"every":"15m","blocks":[` +
	`{"type":"progress","label":"{week.label}","value":"{week.percent}","of":"100"},` +
	`{"type":"text","text":"{week.resets}"},` +
	`{"type":"progress","label":"{five_hour.label}","value":"{five_hour.percent}","of":"100"},` +
	`{"type":"text","text":"{five_hour.resets}"},` +
	`{"type":"text","text":"{pace}"},` +
	`{"type":"stat","label":"Extra usage","value":"{extra_usage}"}]}`
