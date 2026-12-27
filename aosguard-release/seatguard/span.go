//go:build unix

// One OTLP span per refusal (COI-5420). Contract: tooling-aosguard
// references/refusal-telemetry.md, shared with fs-shims/refusal_span.py.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// argv[0] of the detached child that posts the span.
const spanSender = "seat-guard-span"

// Ordered: the first needle found in the reason names the rule.
var spanRules = map[string][][2]string{
	"kube": {{"admin", "admin-credential"}, {"cannot be read", "unreadable-config"}, {"role is", "role-gated"}},
	"ssh":  {{"cannot be read", "unreadable-config"}, {"fleet host", "fleet-host-role"}},
}

// classify is a stable rule slug for a free-text reason, so the board groups by rule.
func classify(layer, reason string) string {
	for _, rule := range spanRules[layer] {
		if strings.Contains(reason, rule[0]) {
			return rule[1]
		}
	}
	return "other"
}

func spanEndpoint() string {
	env := func(name string) string { return strings.TrimSpace(os.Getenv(name)) }
	if strings.EqualFold(env("OTEL_SDK_DISABLED"), "true") {
		return ""
	}
	// umbra's name for the endpoint, which survives a launcher clearing the OTEL_ ones.
	fallback := env("UMBRA_OTEL_ENDPOINT")
	// A launcher sets exporter=none for its own telemetry, not for this one.
	if fallback == "" && strings.EqualFold(env("OTEL_TRACES_EXPORTER"), "none") {
		return ""
	}
	if direct := env("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"); direct != "" {
		return direct
	}
	base := env("OTEL_EXPORTER_OTLP_ENDPOINT")
	if base == "" {
		base = fallback
	}
	if base != "" {
		return strings.TrimRight(base, "/") + "/v1/traces"
	}
	return ""
}

// pairsOf splits "key=value,key=value", trimming each pair and key.
func pairsOf(list string, each func(key, value string)) {
	for _, pair := range strings.Split(list, ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(pair), "=")
		if key = strings.TrimSpace(key); key != "" && value != "" {
			each(key, strings.TrimSpace(value))
		}
	}
}

func attribute(key string, value any) map[string]any {
	wrapped := map[string]any{"stringValue": value}
	switch v := value.(type) {
	case bool:
		wrapped = map[string]any{"boolValue": v}
	case int:
		wrapped = map[string]any{"intValue": strconv.Itoa(v)}
	}
	return map[string]any{"key": key, "value": wrapped}
}

func randomHex(bytesLong int) string {
	raw := make([]byte, bytesLong)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

// spanPayload is the OTLP/JSON body for one refusal.
func spanPayload(layer, rule, tool, verb string) ([]byte, error) {
	host, _ := os.Hostname()
	resource := map[string]string{"service.name": "aos-guard-" + layer, "host.name": host}
	pairsOf(os.Getenv("UMBRA_OTEL_ATTR_ENV"), func(key, variable string) {
		if value := strings.TrimSpace(os.Getenv(variable)); value != "" {
			resource[key] = value
		}
	})
	// One host is one row on a board, whichever source spelled its name (COI-5471).
	resource["host.name"] = strings.ToLower(resource["host.name"])
	var resourceAttrs []any
	for key, value := range resource {
		resourceAttrs = append(resourceAttrs, attribute(key, value))
	}
	name := layer
	for _, part := range []string{tool, verb} {
		if part != "" {
			name += "." + part
		}
	}
	attrs := []any{
		attribute("umbra.verb", name), attribute("umbra.outcome", "refused"),
		attribute("umbra.refused", true), attribute("umbra.exit_code", 2),
		attribute("guard.layer", layer), attribute("guard.rule", rule),
	}
	if tool != "" {
		attrs = append(attrs, attribute("guard.tool", tool))
	}
	if verb != "" {
		attrs = append(attrs, attribute("guard.verb", verb))
	}
	now := strconv.FormatInt(time.Now().UnixNano(), 10)
	// A refusal is a successful boundary, so the status stays OK as in umbra.
	span := map[string]any{
		"traceId": randomHex(16), "spanId": randomHex(8), "name": layer + " refused", "kind": 1,
		"startTimeUnixNano": now, "endTimeUnixNano": now,
		"status": map[string]any{"code": 1}, "attributes": attrs,
	}
	return json.Marshal(map[string]any{"resourceSpans": []any{map[string]any{
		"resource":   map[string]any{"attributes": resourceAttrs},
		"scopeSpans": []any{map[string]any{"scope": map[string]any{"name": "aos.guard"}, "spans": []any{span}}},
	}}})
}

// emitSpan returns at once and never fails the refusal it records.
func emitSpan(layer, rule, tool, verb string) {
	if spanEndpoint() == "" {
		return
	}
	self, err := os.Executable()
	if err != nil {
		return
	}
	body, err := spanPayload(layer, rule, tool, verb)
	if err != nil {
		return
	}
	child := &exec.Cmd{Path: self, Args: []string{spanSender}, SysProcAttr: &syscall.SysProcAttr{Setsid: true}}
	pipe, err := child.StdinPipe()
	if err != nil || child.Start() != nil {
		return
	}
	_, _ = pipe.Write(body)
	_ = pipe.Close()
}

// sendSpan posts the body on stdin. The result is discarded by design.
func sendSpan(stdin io.Reader) {
	url := spanEndpoint()
	body, err := io.ReadAll(stdin)
	if url == "" || err != nil {
		return
	}
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	request.Header.Set("Content-Type", "application/json")
	pairsOf(os.Getenv("OTEL_EXPORTER_OTLP_HEADERS"), request.Header.Set)
	response, err := (&http.Client{Timeout: 3 * time.Second}).Do(request)
	if err == nil {
		_ = response.Body.Close()
	}
}
