package main

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// pageSize reads innerWidth x innerHeight from a real browser the daemon launched,
// the number a page's layout is computed against.
func pageSize(t *testing.T) string {
	t.Helper()
	link, err := launchChromium(testHoldDir(t), "emulation", browserProfile{})
	if err != nil {
		t.Fatalf("launch the browser: %v", err)
	}
	t.Cleanup(link.stop)
	client := newCDPClient(link.r, link.w, func(string, string, json.RawMessage) {})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, session, err := attachPage(ctx, client)
	if err != nil {
		t.Fatalf("attach the page: %v", err)
	}
	raw, err := client.call(ctx, session, "Runtime.evaluate", map[string]any{
		"expression":    "innerWidth + 'x' + innerHeight",
		"returnByValue": true,
	})
	if err != nil {
		t.Fatalf("read the page size: %v", err)
	}
	var result struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("read the page size from %s: %v", raw, err)
	}
	return result.Result.Value
}

// Headless Chrome floors --window-size at a 500 wide window, so only the CDP override
// can make the page 390 wide. Skips where the host has no Chrome or Chromium.
func TestARealBrowserReportsThePhoneViewportToItsPage(t *testing.T) {
	if chromiumPath() == "" {
		t.Skip("needs a Chrome or Chromium on this host")
	}
	for _, setting := range []struct{ env, want string }{
		{"", fmt.Sprintf("%dx%d", defaultViewportWidth, defaultViewportHeight)},
		{"320x640", "320x640"},
		{"1280x800", "1280x800"},
	} {
		t.Setenv(browserViewportEnv, setting.env)

		if got := pageSize(t); got != setting.want {
			t.Errorf("%q: the page reports %s, want %s", setting.env, got, setting.want)
		}
	}
}
