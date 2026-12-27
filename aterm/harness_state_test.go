package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// claude-notices are 2.1.332 screens read off a PTY on 2026-11-30, but for startup-both
// (adds Kai's instruction-size line) and scrolled (a live seat's shape).
func noticeScreen(t *testing.T, name string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "claude-notices", name))
	if err != nil {
		raw, err = os.ReadFile(filepath.Join("testdata", "claude-screens", name))
	}
	if err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return strings.Split(string(raw), "\n")
}

func TestHarnessNoticesReadTheWarningsClaudePrints(t *testing.T) {
	mcp := "1 MCP server needs authentication · run /mcp"
	size := "3 instruction files add up to 157.7k chars, over the 150.0k-char total limit"
	for _, test := range []struct {
		fixture string
		seat    string
		want    []string
		whole   bool
	}{
		{"startup-both.txt", "claude", []string{mcp, size}, true},
		{"startup-mcp-auth.txt", "claude", []string{mcp}, true},
		// A normal startup has none, and a ⚠ a reply quotes is not the harness's.
		{"idle-fresh.txt", "claude", nil, true},
		{"scrolled.txt", "claude", nil, false},
		{"startup-both.txt", "codex", nil, false},
	} {
		got, whole := harnessNotices(test.seat, noticeScreen(t, test.fixture))
		if !slices.Equal(got, test.want) || whole != test.whole {
			t.Errorf("%s as %s: got %q whole=%v, want %q whole=%v", test.fixture, test.seat, got, whole, test.want, test.whole)
		}
	}
}

func TestNoticesHoldUntilDismissedOrCleared(t *testing.T) {
	start := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	var state noticeState
	observe := func(fixture string, at time.Duration) bool {
		found, whole := harnessNotices("claude", noticeScreen(t, fixture))
		return state.observe(found, whole, start.Add(at))
	}
	if !observe("startup-both.txt", 0) || len(state.view()) != 2 {
		t.Fatalf("both warnings should open, got %+v", state.view())
	}
	// A screen scrolled past the banner says nothing of whether a notice cleared.
	if observe("scrolled.txt", time.Second) || len(state.view()) != 2 {
		t.Fatalf("a scrolled screen cleared notices: %+v", state.view())
	}
	if !state.dismiss("1 MCP server needs authentication · run /mcp") || len(state.view()) != 1 {
		t.Fatalf("dismiss left %+v", state.view())
	}
	// Still on screen, a dismissed one stays dismissed, and the open one keeps its start.
	if observe("startup-both.txt", 2*time.Second) || state.view()[0].Since != start {
		t.Fatalf("a dismissed notice came back or the open one restarted: %+v", state.view())
	}
	// The banner is up and the size warning is gone, so it cleared.
	if !observe("startup-mcp-auth.txt", 3*time.Second) || state.view() != nil {
		t.Fatalf("a cleared notice stayed: %+v", state.view())
	}
	// Gone from the whole screen, a dismissed one is forgotten and raises again on return.
	observe("idle-fresh.txt", 4*time.Second)
	if !observe("startup-mcp-auth.txt", 5*time.Second) || len(state.view()) != 1 {
		t.Fatalf("a returning warning did not reopen: %+v", state.view())
	}
}

func TestScreenSettingsReadClaudesChrome(t *testing.T) {
	for _, test := range []struct {
		fixture string
		want    harnessView
	}{
		{"startup-mcp-auth.txt", harnessView{Mode: "bypassPermissions", Model: "Opus 5.5"}},
		{"model-switched.txt", harnessView{Mode: "bypassPermissions", Model: "Sonnet 5.5", Effort: "medium"}},
		{"idle-fresh.txt", harnessView{Mode: "default", Model: "Fable 5.2", Effort: "medium"}},
		{"scrolled.txt", harnessView{Mode: "plan"}},
		// A card replaces the footer, so the mode is not read off it.
		{"q1.txt", harnessView{Model: "Haiku 5.5"}},
	} {
		if got := screenSettings("claude", noticeScreen(t, test.fixture)); got != test.want {
			t.Errorf("%s: got %+v, want %+v", test.fixture, got, test.want)
		}
	}
}

// claudeSettingsLines are transcript lines shaped as Claude Code 2.1.332 wrote them on
// 2026-11-30, cut to the fields read.
var claudeSettingsLines = [][]byte{
	[]byte(`{"type":"permission-mode","permissionMode":"bypassPermissions","sessionId":"s"}`),
	[]byte(`{"type":"assistant","isSidechain":false,"timestamp":"2026-11-30T20:10:00.000Z","effort":"high","requestedModel":"claude-opus-5-5","message":{"model":"claude-opus-5-5"}}`),
	[]byte(`{"type":"assistant","isSidechain":true,"timestamp":"2026-11-30T20:11:00.000Z","effort":"low","requestedModel":"claude-haiku-5-5","message":{}}`),
	[]byte(`{"type":"user","isSidechain":false,"timestamp":"2026-11-30T20:14:01.209Z","message":{"role":"user","content":"<local-command-stdout>Set model to ` + "`Sonnet 5.5`" + ` for this session only</local-command-stdout>"}}`),
	[]byte(`{"type":"user","isSidechain":false,"timestamp":"2026-11-30T20:14:14.203Z","message":{"role":"user","content":"<local-command-stdout>Set effort level to low (saved as your default for new sessions): Quick</local-command-stdout>"}}`),
	[]byte(`{"type":"user","isSidechain":false,"timestamp":"2026-11-30T20:15:00.000Z","message":{"role":"user","content":[{"type":"text","text":"Set model to x"}]}}`),
}

func TestClaudeSettingsReadTheTranscript(t *testing.T) {
	got := claudeSettingsOf(claudeSettingsLines)
	want := fileSettings{
		mode:          "bypassPermissions",
		model:         reading{"Sonnet 5.5", time.Date(2026, 11, 30, 20, 14, 1, 209e6, time.UTC)},
		effort:        reading{"low", time.Date(2026, 11, 30, 20, 14, 14, 203e6, time.UTC)},
		requestModel:  "claude-opus-5-5",
		requestEffort: "high",
	}
	if got != want {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestSettingsViewTakesTheNewestSource(t *testing.T) {
	start := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	var state settingsState
	if state.view() != nil {
		t.Fatalf("nothing read should be absent, got %+v", state.view())
	}
	// Only a request read: the transcript's own fields stand in.
	state.file = fileSettings{mode: "bypassPermissions", requestModel: "claude-opus-5-5", requestEffort: "high"}
	if got := *state.view(); got != (harnessView{"bypassPermissions", "claude-opus-5-5", "high"}) {
		t.Fatalf("request fallback: %+v", got)
	}
	// The banner shows Opus at start, then scrolls away and the reading sticks.
	state.observe(screenSettings("claude", noticeScreen(t, "startup-mcp-auth.txt")), start)
	state.observe(screenSettings("claude", noticeScreen(t, "scrolled.txt")), start.Add(time.Minute))
	if got := *state.view(); got != (harnessView{"plan", "Opus 5.5", "high"}) {
		t.Fatalf("sticky screen: %+v", got)
	}
	// /model with the banner off screen: the transcript line is newer, so it wins.
	state.file.model = reading{"Sonnet 5.5", start.Add(2 * time.Minute)}
	if got := state.view().Model; got != "Sonnet 5.5" {
		t.Fatalf("a newer /model lost to the stale banner: %q", got)
	}
	// The banner redraws later with a different model, and the screen wins again.
	if !state.observe(harnessView{Model: "Haiku 5.5"}, start.Add(3*time.Minute)) || state.view().Model != "Haiku 5.5" {
		t.Fatalf("a newer screen lost: %+v", state.view())
	}
	if state.observe(harnessView{Model: "Haiku 5.5"}, start.Add(4*time.Minute)) {
		t.Fatal("an unchanged screen reading moved the view")
	}
}

func TestDismissNoticeClosesItOnTheSeatsView(t *testing.T) {
	d, c, _ := reopenRig(t, nil)
	s := &ptySession{d: d, name: "eng-platform-beetle-ox", seat: "claude", started: time.Now()}
	found, whole := harnessNotices("claude", noticeScreen(t, "startup-both.txt"))
	s.notices.observe(found, whole, time.Now())
	d.mu.Lock()
	d.sessions[s.name] = s
	d.mu.Unlock()
	if view := s.view(); len(view.Notices) != 2 {
		t.Fatalf("view before = %+v, want two notices", view)
	}
	reply, err := c.request(frame{Type: "dismiss_notice", Session: s.name, Text: found[0]})
	if err != nil || reply.Type != "notice_dismissed" {
		t.Fatalf("dismiss_notice = %+v, %v", reply, err)
	}
	if view := s.view(); len(view.Notices) != 1 || view.Notices[0].Text != found[1] {
		t.Fatalf("view after = %+v, want only the size warning", view.Notices)
	}
	if _, err := c.request(frame{Type: "dismiss_notice", Session: "no-such-seat"}); err == nil {
		t.Fatal("a dismiss for no live seat should be refused")
	}
	phone := pipeClient(t, d, peerStanding{web: true, remote: true})
	nextFrame(t, phone, "welcome")
	if _, err := phone.request(frame{Type: "dismiss_notice", Session: s.name}); err == nil || !strings.Contains(err.Error(), "unlock this device") {
		t.Fatalf("a locked phone's dismiss_notice = %v, want the unlock refusal", err)
	}
}
