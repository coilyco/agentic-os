package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

const (
	claudeUsageWidgetID = "wg_claude_usage"
	claudeUsageSetName  = "claude-usage"
	claudeUsageReplica  = "replica-claude-usage.json"
	// claudeClaimFresh is how long a peer's claim on an account holds. Two missed polls
	// free it, so a host that went away does not silence the account.
	claudeClaimFresh = 25 * time.Minute
)

// claudeUsagePoller is the state of this host's poll. A zero value is off.
type claudeUsagePoller struct {
	enabled  bool
	endpoint string
	client   *http.Client
	// paths is where the login is looked for, and historyPath where the week's readings
	// are kept. Empty keeps them in memory.
	paths       func() []string
	historyPath string
	every       time.Duration

	mu      sync.Mutex
	samples []usageSample
}

// enable points the poller at Anthropic and at the login of the host the daemon runs on.
func (p *claudeUsagePoller) enable() {
	p.enabled, p.endpoint, p.every = true, claudeUsageURL, claudeUsageEvery
	p.client = &http.Client{CheckRedirect: noRedirect}
	p.paths = func() []string {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		return claudeCredentialPaths(home, os.Getenv("CLAUDE_CONFIG_DIR"))
	}
}

// claudeClaim is one host's hold on an account's poll, shared with the peers.
type claudeClaim struct {
	Host string    `json:"host"`
	At   time.Time `json:"at"`
}

// mayPollClaude leaves the lowest host name that can read an account polling it. A host
// that cannot read it writes no claim, so the others take over once its claim is stale.
func mayPollClaude(held json.RawMessage, present bool, me string, now time.Time) bool {
	var claim claudeClaim
	if !present || json.Unmarshal(held, &claim) != nil || claim.Host == "" || claim.Host == me {
		return true
	}
	return now.Sub(claim.At) > claudeClaimFresh || claim.Host > me
}

// pollClaudeUsage is one turn of the poll. It returns how long to wait for the next.
func (d *daemon) pollClaudeUsage(ctx context.Context, now time.Time) time.Duration {
	p := &d.claudeUsage
	login, word := readClaudeLogin(p.paths(), now)
	if word != "" {
		d.dropUsageWidget("this host has no usable Claude login: " + word)
		return p.every
	}
	me := d.replicaName()
	key := "account/" + login.account
	if login.account != "" {
		held, present := d.claudeSet.get(key)
		if !mayPollClaude(held, present, me, now) {
			d.dropUsageWidget("another host reads this account")
			return p.every
		}
	}
	reading, word, wait := fetchClaudeUsage(ctx, p.client, p.endpoint, login.token, now)
	if word != "" {
		d.logf("claude usage: %s", word)
		d.keepUsageWidget(nil, widgetErrorFailed)
		return max(p.every, wait)
	}
	p.mu.Lock()
	p.samples = addSample(p.samples, reading)
	samples := slices.Clone(p.samples)
	p.mu.Unlock()
	if p.historyPath != "" {
		if err := keepUsageHistory(p.historyPath, samples); err != nil {
			d.logf("claude usage history: %v", err)
		}
	}
	d.keepUsageWidget(usageData(reading, samples), "")
	if login.account != "" {
		value, _ := json.Marshal(claudeClaim{Host: me, At: now.UTC()})
		if _, err := d.claudeSet.put(key, value); err != nil {
			d.logf("claude usage claim: %v", err)
		}
	}
	return p.every
}

// watchClaudeUsage polls once at start and then on its interval.
func (d *daemon) watchClaudeUsage(done <-chan struct{}) {
	defer d.guard("claude usage")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-done:
			return
		case <-timer.C:
			timer.Reset(d.pollClaudeUsage(ctx, time.Now()))
		}
	}
}

// loadClaudeUsage brings back the week's readings and the peers' claims.
func (d *daemon) loadClaudeUsage() {
	if d.ledgerDir == "" {
		return
	}
	state := filepath.Dir(d.ledgerDir)
	d.claudeUsage.historyPath = filepath.Join(state, claudeUsageFile)
	d.claudeUsage.samples = loadUsageHistory(d.claudeUsage.historyPath)
	if err := d.claudeSet.load(filepath.Join(state, claudeUsageReplica)); err != nil {
		d.logf("claude usage claims start empty: %v", err)
	}
}

// keepUsageWidget writes the daemon's own tile. A failed read keeps the last good data,
// and with none before it no tile is made, so it never sits empty beside a peer's.
func (d *daemon) keepUsageWidget(data json.RawMessage, word string) {
	definition, spec, err := parseWidgetDefinition([]byte(claudeUsageDefinition))
	if err != nil {
		d.logf("claude usage tile: %v", err)
		return
	}
	d.widgets.mu.Lock()
	at := d.widgets.find(claudeUsageWidgetID)
	if at < 0 {
		if data == nil || len(d.widgets.list) >= widgetsMax {
			d.widgets.mu.Unlock()
			return
		}
		d.widgets.list = append(d.widgets.list, &widgetRecord{ID: claudeUsageWidgetID, Builtin: true})
		at = len(d.widgets.list) - 1
	}
	record := d.widgets.list[at]
	now := pageStamp(time.Now())
	record.Definition, record.spec, record.TriedAt = definition, spec, now
	record.Builtin, record.Session, record.Started = true, "", time.Time{}
	if word == "" {
		record.Data, record.DataAt, record.FailedAt, record.Error = data, now, "", ""
	} else {
		record.FailedAt, record.Error = now, word
	}
	err = d.widgets.keep()
	d.widgets.mu.Unlock()
	if err != nil {
		d.logf("%v", err)
	}
	d.pushWidgets()
}

// dropUsageWidget takes this host's tile away when it no longer reads the account, and
// says why once.
func (d *daemon) dropUsageWidget(why string) {
	d.widgets.mu.Lock()
	at := d.widgets.find(claudeUsageWidgetID)
	if at < 0 {
		d.widgets.mu.Unlock()
		return
	}
	d.widgets.list = slices.Delete(d.widgets.list, at, at+1)
	err := d.widgets.keep()
	d.widgets.mu.Unlock()
	d.logf("claude usage tile removed: %s", why)
	if err != nil {
		d.logf("%v", err)
	}
	d.pushWidgets()
}
