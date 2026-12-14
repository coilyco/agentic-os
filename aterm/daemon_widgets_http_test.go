package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func getWidgets(t *testing.T, client *http.Client, method, address string) (*http.Response, string) {
	t.Helper()
	request, err := http.NewRequest(method, address+widgetsPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	return response, string(body)
}

func TestAnAdmittedDeviceReadsTheWidgetSetWithNoSocket(t *testing.T) {
	base, client, d := tailnetServer(t, func(string) (tailnetPeer, error) { return peerWith("kai@example.com"), nil })
	response, body := getWidgets(t, client, http.MethodGet, base)
	if response.StatusCode != http.StatusOK || strings.TrimSpace(body) != `{"type":"widgets","widgets":[]}` {
		t.Fatalf("an empty set: %d %q", response.StatusCode, body)
	}
	seat := fakeSeat(d, "analyst-ox", "analyst")
	if _, err := d.saveWidget(seat, "", []byte(pushWidget)); err != nil {
		t.Fatal(err)
	}
	response, body = getWidgets(t, client, http.MethodGet, base)
	var got struct {
		Type    string       `json:"type"`
		Widgets []widgetView `json:"widgets"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil || got.Type != "widgets" || len(got.Widgets) != 1 {
		t.Fatalf("one widget: %v %q", err, body)
	}
	if got.Widgets[0].Session != "analyst-ox" {
		t.Fatalf("the view should name its seat: %q", body)
	}
	header := response.Header
	if header.Get("Cache-Control") != "no-store" || header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("headers: %v", header)
	}
	if response, body = getWidgets(t, client, http.MethodPost, base); response.StatusCode != http.StatusMethodNotAllowed || strings.Contains(body, "analyst-ox") {
		t.Fatalf("only GET reads: %d %q", response.StatusCode, body)
	}
}

func TestARefusedPeerGetsNoWidgets(t *testing.T) {
	base, client, _ := tailnetServer(t, func(string) (tailnetPeer, error) { return peerWith("guest@example.com"), nil })
	if response, body := getWidgets(t, client, http.MethodGet, base); response.StatusCode != http.StatusForbidden || strings.Contains(body, `"widgets"`) {
		t.Fatalf("another user must get the refusal: %d %q", response.StatusCode, body)
	}
}

// The loopback listener holds no more than its socket does, and a rebound name or a
// proxied request with no policy is refused there too.
func TestALoopbackListenerReadsWidgetsForALoopbackHostOnly(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	d.clientDir = t.TempDir()
	local := httptest.NewServer(d.websocketHandler())
	t.Cleanup(local.Close)
	if response, body := getWidgets(t, local.Client(), http.MethodGet, local.URL); response.StatusCode != http.StatusOK || !strings.Contains(body, `"widgets":[]`) {
		t.Fatalf("a loopback reader: %d %q", response.StatusCode, body)
	}
	for header, value := range map[string]string{"Host": "rebound.example.com", "X-Forwarded-For": "100.64.0.9"} {
		request, _ := http.NewRequest(http.MethodGet, local.URL+widgetsPath, nil)
		if header == "Host" {
			request.Host = value
		} else {
			request.Header.Set(header, value)
		}
		response, err := local.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusForbidden {
			t.Errorf("%s %s = %d, want 403", header, value, response.StatusCode)
		}
	}
}
