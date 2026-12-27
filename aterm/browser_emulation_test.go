package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// overrideParams is what Emulation.setDeviceMetricsOverride carried.
type overrideParams struct {
	Width             int     `json:"width"`
	Height            int     `json:"height"`
	DeviceScaleFactor float64 `json:"deviceScaleFactor"`
	Mobile            bool    `json:"mobile"`
}

func attachedOverrides(t *testing.T, targets ...string) []cdpMessage {
	t.Helper()
	link, fake := newFakeBrowser(t)
	client := newCDPClient(link.r, link.w, func(string, string, json.RawMessage) {})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, target := range targets {
		if _, err := attachTarget(ctx, client, target); err != nil {
			t.Fatalf("attach %s: %v", target, err)
		}
	}
	return fake.called("Emulation.setDeviceMetricsOverride")
}

func decodeOverride(t *testing.T, call cdpMessage) overrideParams {
	t.Helper()
	var params overrideParams
	if err := json.Unmarshal(call.Params, &params); err != nil {
		t.Fatalf("override params %s: %v", call.Params, err)
	}
	return params
}

func TestAttachingAPageSetsThePortraitPhoneMetrics(t *testing.T) {
	t.Setenv(browserViewportEnv, "")

	calls := attachedOverrides(t, "T1")

	if len(calls) != 1 {
		t.Fatalf("setDeviceMetricsOverride calls = %d, want 1", len(calls))
	}
	want := overrideParams{Width: 390, Height: 844, DeviceScaleFactor: 1, Mobile: false}
	if got := decodeOverride(t, calls[0]); got != want {
		t.Fatalf("override = %+v, want %+v", got, want)
	}
	if calls[0].SessionID != "PAGE" {
		t.Fatalf("override went to session %q, want the attached page's", calls[0].SessionID)
	}
}

func TestTheMetricsFollowTheViewportSetting(t *testing.T) {
	t.Setenv(browserViewportEnv, "1280x800")

	calls := attachedOverrides(t, "T1")

	if len(calls) != 1 {
		t.Fatalf("setDeviceMetricsOverride calls = %d, want 1", len(calls))
	}
	want := overrideParams{Width: 1280, Height: 800, DeviceScaleFactor: 1, Mobile: false}
	if got := decodeOverride(t, calls[0]); got != want {
		t.Fatalf("override = %+v, want %+v", got, want)
	}
}

func TestEveryAttachedTabGetsTheMetricsOnce(t *testing.T) {
	t.Setenv(browserViewportEnv, "")

	calls := attachedOverrides(t, "T1", "T2")

	if len(calls) != 2 {
		t.Fatalf("setDeviceMetricsOverride calls = %d, want one per attach", len(calls))
	}
	if calls[0].SessionID == calls[1].SessionID {
		t.Fatalf("both overrides went to session %q", calls[0].SessionID)
	}
}
