package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// `treehouse.widget.v1` as the daemon accepts it. aterm-client/src/lib/widgets.ts
// decodes it, and references/widgets.md in tooling-aterm-client holds the rules.
const (
	widgetFormat        = "treehouse.widget.v1"
	widgetDefinitionMax = 8 << 10
	widgetDataMax       = 64 << 10
	widgetBlocksMax     = 8
	widgetRowsMax       = 8
	widgetValueMax      = 200
	widgetEveryMin      = 15 * time.Minute
	widgetEveryMax      = 24 * time.Hour
	widgetSourcePush    = "push"
	widgetSourceURL     = "url"
	widgetSourceMCP     = "mcp"
)

var widgetEveryPattern = regexp.MustCompile(`^([1-9]\d{0,3})([mh])$`)

// widgetSource is where a widget's data comes from.
type widgetSource struct {
	Kind      string         `json:"kind"`
	URL       string         `json:"url,omitempty"`
	Server    string         `json:"server,omitempty"`
	Tool      string         `json:"tool,omitempty"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

// widgetSpec is what the daemon acts on. Every is zero for push, which it only carries.
type widgetSpec struct {
	Source widgetSource
	Every  time.Duration
}

// widgetBlockKeys is each block type's string keys, true for the ones it needs.
var widgetBlockKeys = map[string]map[string]bool{
	"stat":     {"label": true, "value": true},
	"text":     {"text": true},
	"rows":     {"each": true, "title": true, "detail": false},
	"progress": {"label": true, "value": true, "of": true},
}

// canonicalObject reads one JSON object and writes it back compact, so a size cap and a
// secret check see the same bytes whatever escapes arrived.
func canonicalObject(raw []byte, limit int) (map[string]any, json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil || object == nil {
		return nil, nil, errors.New("it must be one JSON object")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("it must be one JSON object")
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(object); err != nil {
		return nil, nil, err
	}
	encoded := bytes.TrimSuffix(out.Bytes(), []byte("\n"))
	if len(encoded) > limit {
		return nil, nil, fmt.Errorf("it is %d bytes, over the %d allowed", len(encoded), limit)
	}
	return object, encoded, nil
}

func onlyKeys(what string, object map[string]any, known ...string) error {
	for key := range object {
		if !slices.Contains(known, key) {
			return fmt.Errorf("%s has no key %q", what, key)
		}
	}
	return nil
}

// widgetString is object[key], capped, and present unless optional.
func widgetString(what string, object map[string]any, key string, needed bool) (string, error) {
	value, present := object[key]
	if !present {
		if needed {
			return "", fmt.Errorf("%s needs %s", what, key)
		}
		return "", nil
	}
	text, ok := value.(string)
	if !ok || (needed && strings.TrimSpace(text) == "") {
		return "", fmt.Errorf("%s %s must be text", what, key)
	}
	if utf8.RuneCountInString(text) > widgetValueMax {
		return "", fmt.Errorf("%s %s is over %d characters", what, key, widgetValueMax)
	}
	return text, nil
}

// parseWidgetDefinition refuses anything a client would not draw as written.
func parseWidgetDefinition(raw []byte) (json.RawMessage, widgetSpec, error) {
	var spec widgetSpec
	object, encoded, err := canonicalObject(raw, widgetDefinitionMax)
	if err != nil {
		return nil, spec, fmt.Errorf("widget definition: %w", err)
	}
	if err := onlyKeys("a widget", object, "format", "title", "source", "every", "blocks", "link"); err != nil {
		return nil, spec, err
	}
	if object["format"] != widgetFormat {
		return nil, spec, fmt.Errorf("a widget's format is %q", widgetFormat)
	}
	if _, err := widgetString("a widget", object, "title", true); err != nil {
		return nil, spec, err
	}
	if spec.Source, err = parseWidgetSource(object["source"]); err != nil {
		return nil, spec, err
	}
	if spec.Every, err = parseWidgetEvery(object, spec.Source.Kind); err != nil {
		return nil, spec, err
	}
	if err := checkWidgetBlocks(object["blocks"]); err != nil {
		return nil, spec, err
	}
	link, err := widgetString("a widget", object, "link", false)
	if err != nil {
		return nil, spec, err
	}
	if _, present := object["link"]; present {
		parsed, err := url.Parse(link)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return nil, spec, errors.New("a widget link is an https address with no name or password")
		}
	}
	return encoded, spec, nil
}

func parseWidgetSource(value any) (widgetSource, error) {
	var source widgetSource
	object, ok := value.(map[string]any)
	if !ok {
		return source, errors.New("a widget needs a source")
	}
	var err error
	if source.Kind, err = widgetString("a source", object, "kind", true); err != nil {
		return source, err
	}
	switch source.Kind {
	case widgetSourcePush:
		return source, onlyKeys("a push source", object, "kind")
	case widgetSourceURL:
		if source.URL, err = widgetString("a url source", object, "url", true); err != nil {
			return source, err
		}
		return source, onlyKeys("a url source", object, "kind", "url")
	case widgetSourceMCP:
		if source.Server, err = widgetString("an mcp source", object, "server", true); err != nil {
			return source, err
		}
		if source.Tool, err = widgetString("an mcp source", object, "tool", true); err != nil {
			return source, err
		}
		if arguments, present := object["arguments"]; present {
			if source.Arguments, ok = arguments.(map[string]any); !ok {
				return source, errors.New("an mcp source's arguments are an object")
			}
		}
		return source, onlyKeys("an mcp source", object, "kind", "server", "tool", "arguments")
	}
	return source, errors.New("a source kind is push, url or mcp")
}

// parseWidgetEvery requires an interval of a source the daemon reads. On push it is the
// seat's promise of how often it writes, which only the client reads.
func parseWidgetEvery(object map[string]any, kind string) (time.Duration, error) {
	text, err := widgetString("a widget", object, "every", kind != widgetSourcePush)
	if err != nil {
		return 0, err
	}
	if _, present := object["every"]; !present {
		return 0, nil
	}
	match := widgetEveryPattern.FindStringSubmatch(text)
	if match == nil {
		return 0, errors.New("every is minutes or hours, such as 15m or 2h")
	}
	count, _ := strconv.Atoi(match[1])
	every := time.Duration(count) * time.Minute
	if match[2] == "h" {
		every = time.Duration(count) * time.Hour
	}
	if every < widgetEveryMin || every > widgetEveryMax {
		return 0, errors.New("every is from 15m to 24h")
	}
	if kind == widgetSourcePush {
		return 0, nil
	}
	return every, nil
}

func checkWidgetBlocks(value any) error {
	blocks, ok := value.([]any)
	if !ok || len(blocks) == 0 || len(blocks) > widgetBlocksMax {
		return fmt.Errorf("a widget has 1 to %d blocks", widgetBlocksMax)
	}
	for _, each := range blocks {
		object, ok := each.(map[string]any)
		if !ok {
			return errors.New("a block is an object")
		}
		kind, _ := object["type"].(string)
		keys, known := widgetBlockKeys[kind]
		if !known {
			return errors.New("a block type is stat, rows, progress or text")
		}
		allowed := []string{"type"}
		for key, needed := range keys {
			allowed = append(allowed, key)
			if _, err := widgetString("a "+kind+" block", object, key, needed); err != nil {
				return err
			}
		}
		if kind == "rows" {
			allowed = append(allowed, "max")
			if value, present := object["max"]; present {
				number, ok := value.(json.Number)
				count, err := number.Int64()
				if !ok || err != nil || count < 1 || count > widgetRowsMax {
					return fmt.Errorf("a rows block's max is 1 to %d", widgetRowsMax)
				}
			}
		}
		if err := onlyKeys("a "+kind+" block", object, allowed...); err != nil {
			return err
		}
	}
	return nil
}
