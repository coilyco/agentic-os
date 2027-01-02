package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const usageAnswer = `{"five_hour":{"utilization":11.0,"utilization_precise":10.2,"resets_at":"2027-01-02T21:20:00+00:00"},` +
	`"seven_day":{"utilization":9.0,"utilization_precise":%s,"resets_at":"2027-01-08T22:00:00+00:00"},` +
	`"extra_usage":{"is_enabled":false},"limits":[{"kind":"session"}]}`

// writeLogin writes a credentials file in the shape Claude Code keeps one, with made-up
// values, and returns its path.
func writeLogin(t *testing.T, dir, token, account string, expires time.Time) string {
	t.Helper()
	path := filepath.Join(dir, ".credentials.json")
	raw, _ := json.Marshal(map[string]any{"claudeAiOauth": map[string]any{
		"accessToken": token, "refreshToken": "refresh-" + token, "expiresAt": expires.UnixMilli(), "accountUuid": account,
	}})
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheLoginIsTheUnexpiredTokenThatLastsLongestAndNeverRefreshed(t *testing.T) {
	now := time.Now()
	short := writeLogin(t, t.TempDir(), "short-lived", "acct-1", now.Add(time.Hour))
	long := writeLogin(t, t.TempDir(), "long-lived", "acct-1", now.Add(5*time.Hour))
	lapsed := writeLogin(t, t.TempDir(), "lapsed", "acct-1", now.Add(-time.Hour))
	missing := filepath.Join(t.TempDir(), ".credentials.json")

	login, word := readClaudeLogin([]string{missing, short, lapsed, long}, now)
	if word != "" || login.token != "long-lived" {
		t.Fatalf("login = %+v, %q", login, word)
	}
	if login.account == "" || strings.Contains(login.account, "acct") {
		t.Fatalf("the account is a digest, never its id: %q", login.account)
	}
	if _, word := readClaudeLogin([]string{lapsed}, now); word != usageExpired {
		t.Fatalf("a lapsed token is not used, and not refreshed: %q", word)
	}
	if _, word := readClaudeLogin([]string{missing}, now); word != usageNoLogin {
		t.Fatalf("no file reads as no login: %q", word)
	}
	after, _ := os.ReadFile(lapsed)
	if !strings.Contains(string(after), "refresh-lapsed") {
		t.Fatal("the credentials file was rewritten")
	}
}

func TestOnePollIsOneRequestToTheUsageEndpointAndSpawnsNoClaude(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "claude-ran")
	bin := t.TempDir()
	stub := "#!/bin/sh\necho ran > " + marker + "\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	var mu sync.Mutex
	var requests []*http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r)
		mu.Unlock()
		_, _ = w.Write([]byte(strings.Replace(usageAnswer, "%s", "8.9", 1)))
	}))
	defer server.Close()

	d, _ := wsDaemon(t)
	credentials := writeLogin(t, t.TempDir(), "secret-token-value", "acct-1", time.Now().Add(time.Hour))
	d.claudeUsage.enabled, d.claudeUsage.endpoint, d.claudeUsage.client = true, server.URL+"/api/oauth/usage", server.Client()
	d.claudeUsage.every, d.claudeUsage.paths = claudeUsageEvery, func() []string { return []string{credentials} }
	var logged []string
	d.logf = func(format string, args ...any) { logged = append(logged, format) }

	d.pollClaudeUsage(context.Background(), time.Now())

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 1 {
		t.Fatalf("a poll is one request, got %d", len(requests))
	}
	request := requests[0]
	if request.Method != http.MethodGet || request.URL.Path != "/api/oauth/usage" ||
		request.Header.Get("Authorization") != "Bearer secret-token-value" ||
		request.Header.Get("anthropic-beta") != claudeUsageBeta || !strings.HasPrefix(request.Header.Get("User-Agent"), "claude-code/") {
		t.Fatalf("request = %s %s %v", request.Method, request.URL.Path, request.Header)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a poll started claude, which is a model turn")
	}

	tile := onlyWidget(t, d)
	if !tile.Builtin || tile.SeatEnded || tile.Error != "" || tile.DataAt == "" {
		t.Fatalf("the tile is the daemon's own and current: %+v", tile)
	}
	everything := string(tile.Data) + string(tile.Definition) + strings.Join(logged, "\n")
	if strings.Contains(everything, "secret-token-value") || strings.Contains(everything, "acct-1") {
		t.Fatal("the token or the account id reached a tile or a log")
	}
	var data struct {
		Week struct {
			Percent  float64 `json:"percent"`
			Label    string  `json:"label"`
			ResetsAt string  `json:"resets_at"`
		} `json:"week"`
		FiveHour struct {
			Percent float64 `json:"percent"`
		} `json:"five_hour"`
		Extra bool `json:"extra_usage"`
	}
	if err := json.Unmarshal(tile.Data, &data); err != nil || data.Week.Percent != 8.9 || data.FiveHour.Percent != 10.2 ||
		data.Week.Label != "Week 8.9%" || data.Week.ResetsAt != "2027-01-08T22:00:00Z" || data.Extra {
		t.Fatalf("data = %s, %v", tile.Data, err)
	}
	if _, _, err := canonicalObject(tile.Data, widgetDataMax); err != nil {
		t.Fatalf("the data is a widget's data: %v", err)
	}
}

func TestAFailedPollKeepsTheLastReadingAndSaysSoWithoutTheBody(t *testing.T) {
	status, body := http.StatusOK, strings.Replace(usageAnswer, "%s", "50.0", 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "120")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	d, _ := wsDaemon(t)
	credentials := writeLogin(t, t.TempDir(), "tok", "", time.Now().Add(time.Hour))
	d.claudeUsage.enabled, d.claudeUsage.endpoint, d.claudeUsage.client = true, server.URL, server.Client()
	d.claudeUsage.every, d.claudeUsage.paths = claudeUsageEvery, func() []string { return []string{credentials} }

	status, body = http.StatusUnauthorized, `{"error":"bad token tok"}`
	d.pollClaudeUsage(context.Background(), time.Now())
	if len(d.widgetViews(nil)) != 0 {
		t.Fatal("a host that never read the account draws no tile")
	}
	status, body = http.StatusOK, strings.Replace(usageAnswer, "%s", "50.0", 1)
	d.pollClaudeUsage(context.Background(), time.Now())
	good := onlyWidget(t, d)

	status, body = http.StatusTooManyRequests, `{"error":"slow down"}`
	if wait := d.pollClaudeUsage(context.Background(), time.Now()); wait != claudeUsageEvery {
		t.Fatalf("a 2 minute Retry-After is shorter than the poll interval, so the interval holds: %s", wait)
	}
	failed := onlyWidget(t, d)
	if failed.Error != widgetErrorFailed || failed.FailedAt == "" || string(failed.Data) != string(good.Data) || failed.DataAt != good.DataAt {
		t.Fatalf("the last good reading stays: %+v", failed)
	}
	status, body = http.StatusOK, `not json`
	if _, word, _ := fetchClaudeUsage(context.Background(), server.Client(), server.URL, "tok", time.Now()); word != usageUnexpected {
		t.Fatalf("an answer that is not the usage shape is unexpected, got %q", word)
	}
	status = http.StatusTooManyRequests
	if _, word, wait := fetchClaudeUsage(context.Background(), server.Client(), server.URL, "tok", time.Now()); word != usageRateLimited || wait != 2*time.Minute {
		t.Fatalf("a 429 waits as long as it asked: %q, %s", word, wait)
	}
}

func TestOneHostPollsAnAccountAndTheOthersYield(t *testing.T) {
	now := time.Now()
	claim := func(host string, age time.Duration) json.RawMessage {
		raw, _ := json.Marshal(claudeClaim{Host: host, At: now.Add(-age)})
		return raw
	}
	for name, test := range map[string]struct {
		held    json.RawMessage
		present bool
		want    bool
	}{
		"no claim yet":                   {nil, false, true},
		"its own claim":                  {claim("ser8", time.Minute), true, true},
		"a fresh claim by a lower name":  {claim("aaa", time.Minute), true, false},
		"a fresh claim by a higher name": {claim("zzz", time.Minute), true, true},
		"a lower name gone quiet":        {claim("aaa", claudeClaimFresh+time.Minute), true, true},
		"a claim that cannot be read":    {json.RawMessage(`[]`), true, true},
	} {
		if got := mayPollClaude(test.held, test.present, "ser8", now); got != test.want {
			t.Errorf("%s: may poll = %v", name, got)
		}
	}
}

func TestAHostThatYieldsTakesItsTileDown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Replace(usageAnswer, "%s", "20.0", 1)))
	}))
	defer server.Close()
	d, _ := wsDaemon(t)
	credentials := writeLogin(t, t.TempDir(), "tok", "acct-1", time.Now().Add(time.Hour))
	d.claudeUsage.enabled, d.claudeUsage.endpoint, d.claudeUsage.client = true, server.URL, server.Client()
	d.claudeUsage.every, d.claudeUsage.paths = claudeUsageEvery, func() []string { return []string{credentials} }
	d.pollClaudeUsage(context.Background(), time.Now())
	onlyWidget(t, d)
	held := 0
	for _, entry := range d.claudeSet.live() {
		if strings.HasPrefix(entry.Key, "account/") && !strings.Contains(entry.Key, "acct") {
			held++
		}
	}
	if held != 1 {
		t.Fatalf("the polling host claims the account by digest: %+v", d.claudeSet.live())
	}

	login, _ := readClaudeLogin([]string{credentials}, time.Now())
	lower, _ := json.Marshal(claudeClaim{Host: "\x00", At: time.Now()})
	if _, err := d.claudeSet.put("account/"+login.account, lower); err != nil {
		t.Fatal(err)
	}
	d.pollClaudeUsage(context.Background(), time.Now())
	if len(d.widgetViews(nil)) != 0 {
		t.Fatal("a host another reads the account for keeps no tile")
	}
}

func TestThePaceFollowsTheLastDayOfThisWeeksReadings(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	resets := now.Add(5 * 24 * time.Hour)
	reading := func(at time.Time, percent float64) usageReading {
		return usageReading{At: at, Week: usageWindow{Percent: percent, Known: true, ResetsAt: resets}}
	}
	var samples []usageSample
	samples = addSample(samples, reading(now.Add(-10*time.Hour), 40))
	if words, _ := usagePace(samples, reading(now.Add(-10*time.Hour), 40)); !strings.Contains(words, "more readings") {
		t.Fatalf("one reading makes no pace: %q", words)
	}
	samples = addSample(samples, reading(now, 50))
	words, out := usagePace(samples, reading(now, 50))
	if !out.Equal(now.Add(50*time.Hour)) || !strings.HasSuffix(words, "around Mon 14:00 UTC") {
		t.Fatalf("1 point an hour from 50 runs out 50 hours on: %q at %s", words, out)
	}
	slow := addSample(nil, reading(now.Add(-10*time.Hour), 50))
	slow = addSample(slow, reading(now, 50.05))
	if words, out := usagePace(slow, reading(now, 50.05)); !out.IsZero() || !strings.Contains(words, "never runs out") {
		t.Fatalf("a flat week never runs out: %q", words)
	}
	fast := addSample(nil, reading(now.Add(-2*time.Hour), 10))
	fast = addSample(fast, reading(now, 12))
	fast = addSample(fast, reading(now.Add(time.Hour), 14))
	if words, out := usagePace(fast, reading(now.Add(time.Hour), 14)); out.IsZero() || !strings.Contains(words, "runs out around") {
		t.Fatalf("a fast week runs out before its reset: %q", words)
	}
	lasting := addSample(nil, reading(now.Add(-10*time.Hour), 50))
	lasting = addSample(lasting, reading(now, 50.5))
	if words, out := usagePace(lasting, reading(now, 50.5)); !out.IsZero() || !strings.Contains(words, "until it resets") {
		t.Fatalf("a week that resets first says so: %q", words)
	}

	next := reading(now.Add(time.Hour), 3)
	next.Week.ResetsAt = resets.Add(7 * 24 * time.Hour)
	if kept := addSample(samples, next); len(kept) != 1 {
		t.Fatalf("a new week starts the readings over: %d kept", len(kept))
	}
	old := addSample(samples, reading(now.Add(30*time.Hour), 55))
	for _, each := range old {
		if each.At.Before(now.Add(6 * time.Hour)) {
			t.Fatalf("a reading over a day old is dropped: %+v", each)
		}
	}
}

func TestTheTileIsAWidgetTheDaemonAcceptsAndAWarnedWeekSaysSo(t *testing.T) {
	if _, _, err := parseWidgetDefinition([]byte(claudeUsageDefinition)); err != nil {
		t.Fatalf("the tile is a definition the client draws: %v", err)
	}
	now := time.Now()
	hot := usageReading{At: now, Week: usageWindow{Percent: 86.8, Known: true, ResetsAt: now.Add(time.Hour)}}
	var data struct {
		Week struct {
			Label string `json:"label"`
		} `json:"week"`
		FiveHour struct {
			Label string `json:"label"`
		} `json:"five_hour"`
		Warn bool `json:"warn"`
	}
	if err := json.Unmarshal(usageData(hot, nil), &data); err != nil || !data.Warn ||
		data.Week.Label != "Week 86.8% // over 80%" || !strings.Contains(data.FiveHour.Label, "no reading") {
		t.Fatalf("data = %+v, %v", data, err)
	}
}

func TestASeatCannotWriteOrRemoveTheDaemonsOwnTile(t *testing.T) {
	d, _ := wsDaemon(t)
	d.keepUsageWidget(usageData(usageReading{At: time.Now(), Week: usageWindow{Percent: 1, Known: true}}, nil), "")
	tile := onlyWidget(t, d)
	s := fakeSeat(d, "scientist-evie", "scientist")
	if err := d.setWidgetData(s, tile.ID, []byte(`{"week":{"percent":99}}`)); err == nil {
		t.Fatal("a seat wrote the daemon's data")
	}
	if _, err := d.saveWidget(s, tile.ID, []byte(pushWidget)); err == nil {
		t.Fatal("a seat replaced the daemon's tile")
	}
	if err := d.removeWidget(tile.ID, s); err == nil {
		t.Fatal("a seat removed the daemon's tile")
	}
	if err := d.removeWidget(tile.ID, nil); err == nil {
		t.Fatal("a client removed a tile the next poll would put back")
	}
	if !d.widgets.scheduled() {
		t.Fatal("the daemon stays up while it keeps the tile")
	}
}
