package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var mcpToolNames = []string{"add_artifact", "ask_choice", "ask_page", "ask_secret", "clear_session", "close_session", "focus_artifact", "focus_media", "host_page", "list_agents", "list_pages", "list_seat_pins", "list_widgets", "notify_kai", "pin_page", "pin_seat", "publish_page", "read_messages", "read_page_store", "read_typed_page", "remove_artifact", "remove_page", "remove_widget", "save_widget", "send_message", "send_note", "send_user_question", "session_status", "set_artifact_waiting", "set_effort", "set_widget_data", "show_chart", "show_media", "stage_command", "stash_draft", "typed_page", "unpin_page", "unpin_seat", "unshare_page", "withdraw_question", "write_page_store"}

func fakeBackend() mcpBackend {
	return mcpBackend{
		listAgents: func() ([]sessionView, error) {
			return []sessionView{{Name: "eng-platform-beetle-ox", Role: "eng-platform"}}, nil
		},
		send: func(target, body string, opts sendOptions) (peerMessage, error) {
			if target == "nobody" {
				return peerMessage{}, errors.New("no live session answers to nobody")
			}
			state := "delivered"
			if body == "fail" {
				state = "failed"
			}
			return peerMessage{ID: "m1", Target: target, State: state, Reason: opts.Wait.String()}, nil
		},
		status: func(target string, lines int) (sessionStatus, error) {
			if target == "ox" {
				return sessionStatus{}, errors.New("status of " + target)
			}
			return sessionStatus{Name: target}, nil
		},
		stashDraft: func(target string) (string, string, error) {
			return target, "stashed", nil
		},
		clear: func(target string, force bool) (string, string, error) {
			return target, "/clear", nil
		},
		effort: func(target, level string) (string, string, error) {
			return target, level, nil
		},
		close: func(target string, force bool) (string, int, string, error) {
			return target, 0, "", nil
		},
		closeSelf: func(force bool) (string, string, error) {
			return "eng-platform-beetle-ox", "", nil
		},
		stage: func(command, note string) (stageResult, error) {
			if strings.Contains(command, "\n") {
				return stageResult{State: stageRefused, Reason: "the command may not carry U+000A"}, nil
			}
			return stageResult{State: stageStaged, Session: "terminal-abc", Reason: note}, nil
		},
		artifactAdd: func(address, title, source string, waiting, standing, focus bool) (frame, error) {
			if !strings.HasPrefix(address, "https://claude.ai/artifact/") {
				return frame{}, errors.New("an artifact address is exactly https://claude.ai/artifact/<id>")
			}
			return frame{ArtifactID: "abc", Delivered: 2}, nil
		},
		showMedia: func(path, title string, focus bool) (frame, error) {
			if strings.HasPrefix(path, "/outside") {
				return frame{}, errors.New("the file must be under this seat's working directory or scratchpad")
			}
			if !focus {
				return frame{Media: &mediaView{ID: "m1", Kind: "image", Name: filepath.Base(path), Size: 2048}, Delivered: 2}, nil
			}
			return frame{Media: &mediaView{ID: "m2", Kind: "image", Name: filepath.Base(path), Size: 2048}, Delivered: 1}, nil
		},
		showChart: func(spec chartSpec) (frame, error) {
			if err := spec.validate(); err != nil {
				return frame{}, err
			}
			return frame{Type: "chart_shown", ViewID: "v1", Text: spec.text()}, nil
		},
		focusMedia: func(id string) (frame, error) {
			if id != "m1" {
				return frame{}, withReason(reasonMediaUnknown, errors.New("no shared file"))
			}
			return frame{Type: "media_focused", MediaID: id, Delivered: 1}, nil
		},
		artifact: func(request frame) (frame, error) {
			if request.ArtifactID == "missing" {
				return frame{}, errors.New("no artifact \"missing\"")
			}
			if request.Type == "artifact_focus" {
				return frame{Type: "artifact_focused", ArtifactID: request.ArtifactID, Delivered: 1}, nil
			}
			return frame{}, nil
		},
		notify: func(args notifyArgs) (notifyResult, error) {
			if args.Title == "refused" {
				return notifyResult{}, errors.New("not_coordinator: only a coordinator role may notify Kai")
			}
			return notifyResult{ID: "n1", Session: "prod-director-griffin-goose", Offered: 2, Broker: brokerSent, Push: pushReport{State: pushSettled, Tried: 1, Accepted: 1}}, nil
		},
		seatPins: func(request frame) (frame, error) {
			if request.Session == "refused" {
				return frame{}, errors.New("not_coordinator: only a coordinator role may read or change Kai's pins")
			}
			set := pinSet{Pinned: []string{"prod-director-griffin-goose"}}
			if request.Type == "seat_pin" && request.Pinned != nil && !*request.Pinned {
				set = pinSet{Unpinned: []string{request.Session}}
			}
			return frame{Type: "pins", Pins: &set}, nil
		},
		note: func(text string) (noteResult, error) {
			if len(text) > maxNoteUnits {
				return noteResult{}, errors.New("bad_text: a note is at most 1024 characters")
			}
			return noteResult{ID: "note1", Session: "scientist-evie", Delivered: 0, Cap: maxNoteUnits}, nil
		},
		inbox: func(all bool) ([]inboxMessage, error) {
			if all {
				return nil, errors.New("inbox of all")
			}
			return []inboxMessage{{ID: "m9", From: "eng-platform Beetle-Ox", Text: "[from eng-platform Beetle-Ox] hi"}}, nil
		},
		withdraw: func(id string) (string, error) { return "withdrew 1", nil },
		ask: func(_ context.Context, asks []choiceAsk) (choiceAnswer, error) {
			ask := asks[0]
			if ask.Question == "cancel" {
				return choiceAnswer{State: "cancelled", Reason: "a client dismissed it"}, nil
			}
			if ask.Question == "later" {
				return choiceAnswer{State: "waiting", Reason: "still up", AskID: "abc"}, nil
			}
			seat := ""
			if ask.Relay {
				seat = "prod-director-griffin-goose"
			}
			return choiceAnswer{State: "answered", Picks: []int{0}, Labels: []string{ask.Options[0].Label}, CardSeat: seat}, nil
		},
	}
}

// yesNo is the least an ask tool takes.
var yesNo = []map[string]any{{"label": "yes", "description": "ship it"}, {"label": "no", "description": "hold"}}

// mcpClient connects the SDK's own client to newMCPServer over in-memory
// transports, so what a harness would see is what the test asserts.
func mcpClient(t *testing.T, backend mcpBackend) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	serverSide, clientSide := mcp.NewInMemoryTransports()
	serverSession, err := newMCPServer(backend).Connect(ctx, serverSide, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func callTool(t *testing.T, session *mcp.ClientSession, name string, arguments any) (string, bool) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: a tool failure must be output, not a protocol error: %v", name, err)
	}
	var text strings.Builder
	for _, content := range result.Content {
		if block, ok := content.(*mcp.TextContent); ok {
			text.WriteString(block.Text)
		}
	}
	return text.String(), result.IsError
}

func TestMCPListsEveryToolWithTypedSchemas(t *testing.T) {
	listed, err := mcpClient(t, fakeBackend()).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var names []string
	required := map[string][]string{}
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
		if tool.Description == "" {
			t.Errorf("%s has no description", tool.Name)
		}
		if tool.Name == "close_session" && !strings.Contains(tool.Description, "ends its turn idle") {
			t.Errorf("close_session does not tell a waiting seat to end its turn idle: %s", tool.Description)
		}
		schema, _ := json.Marshal(tool.InputSchema)
		var decoded struct {
			Required             []string       `json:"required"`
			Properties           map[string]any `json:"properties"`
			AdditionalProperties any            `json:"additionalProperties"`
		}
		if err := json.Unmarshal(schema, &decoded); err != nil {
			t.Fatalf("%s schema: %v", tool.Name, err)
		}
		required[tool.Name] = decoded.Required
		if tool.Name == "ask_choice" || tool.Name == "send_user_question" {
			for _, field := range []string{"question", "questions", "options", "header", "allow_other", "multiSelect"} {
				if _, ok := decoded.Properties[field]; !ok {
					t.Errorf("%s schema lacks %q: %s", tool.Name, field, schema)
				}
			}
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != strings.Join(mcpToolNames, ",") {
		t.Fatalf("tools = %v, want %v", names, mcpToolNames)
	}
	if strings.Join(required["send_message"], ",") != "to,message" {
		t.Fatalf("send_message requires %v", required["send_message"])
	}
}

func TestMCPCallsEveryTool(t *testing.T) {
	session := mcpClient(t, fakeBackend())
	cases := []struct {
		tool      string
		arguments map[string]any
		want      string
	}{
		{"list_agents", map[string]any{}, `"name": "eng-platform-beetle-ox"`},
		{"send_message", map[string]any{"to": "ox", "message": "hi", "wait_seconds": 2}, "delivered m1 to ox: 2s"},
		{"send_message", map[string]any{"to": "frontend-eng", "message": "hi", "new": true, "effort": "xhigh"}, "delivered m1 to frontend-eng"},
		{"session_status", map[string]any{"to": "beetle", "lines": 5}, `"beetle"`},
		{"read_messages", map[string]any{}, `"text": "[from eng-platform Beetle-Ox] hi"`},
		{"clear_session", map[string]any{"to": "ox"}, "typed /clear into ox"},
		{"set_effort", map[string]any{"to": "self", "level": "xhigh"}, "set self to xhigh for this session only"},
		{"close_session", map[string]any{"to": "ox", "force": true}, "closed ox (exit 0)"},
		{"close_session", map[string]any{"self": true}, "closing eng-platform-beetle-ox"},
		{"stage_command", map[string]any{"command": "ls", "note": "check"}, "staged in terminal-abc. Nothing ran"},
		{"stash_draft", map[string]any{"to": "ox"}, "ox: stashed"},
		{"notify_kai", map[string]any{"title": "Decision", "body": "Ship it?"}, `"id": "n1"`},
		{"send_note", map[string]any{"text": "Please rotate the eco password."}, `"cap": 1024`},
		{"list_seat_pins", map[string]any{}, `"prod-director-griffin-goose"`},
		{"pin_seat", map[string]any{"session": "scientist-evie"}, `"pinned": [`},
		{"unpin_seat", map[string]any{"session": " scientist-evie "}, `"unpinned": [
    "scientist-evie"`},
		{"add_artifact", map[string]any{"url": "https://claude.ai/artifact/abc", "title": "T", "source": "/x/y.html"}, "added abc, shown to 2 clients"},
		{"show_media", map[string]any{"path": "/work/frame.png", "title": "T"}, `image "frame.png", 2048 bytes, shown to 2 clients, id m1`},
		{"show_media", map[string]any{"path": "/work/frame.png", "focus": true}, `shown to 1 clients, id m2`},
		{"focus_media", map[string]any{"media_id": "m1"}, "focused m1, shown to 1 clients"},
		{"show_chart", map[string]any{"kind": "bar", "title": "Logins by hour", "x_label": "Hour", "unit": "logins",
			"series": []any{map[string]any{"name": "Logins", "points": []any{map[string]any{"x": "00", "y": 3}, map[string]any{"x": "01", "y": 5.5}}}}},
			"Logins by hour (bar)\nHour | Logins\n00 | 3 logins\n01 | 5.5 logins"},
		{"set_artifact_waiting", map[string]any{"artifact": "abc", "waiting": true}, "waiting true"},
		{"remove_artifact", map[string]any{"artifact": "abc"}, "removed"},
		{"focus_artifact", map[string]any{"artifact": "abc"}, "focused abc, taken by 1 clients"},
		{"ask_choice", map[string]any{"question": "Ship?", "options": yesNo},
			`{"labels":["yes"],"picks":[0],"text":""}`},
		{"ask_choice", map[string]any{"question": "later", "options": yesNo}, `"state":"waiting"`},
		{"withdraw_question", map[string]any{"ask_id": "abc"}, "withdrew 1"},
		{"send_user_question", map[string]any{"question": "Ship?", "options": yesNo},
			`"shown_on":"prod-director-griffin-goose"`},
	}
	for _, c := range cases {
		out, failed := callTool(t, session, c.tool, c.arguments)
		if failed || !strings.Contains(out, c.want) {
			t.Errorf("%s: got %q failed=%v, want %q", c.tool, out, failed, c.want)
		}
	}
}

func TestMCPReportsToolFailuresAsOutputNotProtocolErrors(t *testing.T) {
	session := mcpClient(t, fakeBackend())
	cases := []struct {
		name      string
		tool      string
		arguments map[string]any
		want      string
	}{
		{"a refusal keeps its reason", "notify_kai", map[string]any{"title": "refused", "body": "x"}, "not_coordinator: only a coordinator"},
		{"a pin refusal keeps its reason", "pin_seat", map[string]any{"session": "refused"}, "not_coordinator: only a coordinator"},
		{"a note over the cap names it", "send_note", map[string]any{"text": strings.Repeat("a", 1025)}, "at most 1024 characters"},
		{"backend error", "send_message", map[string]any{"to": "nobody", "message": "hi"}, "no live session answers to nobody"},
		{"failed delivery", "send_message", map[string]any{"to": "ox", "message": "fail"}, "failed m1 to ox"},
		{"inbox error", "read_messages", map[string]any{"all": true}, "inbox of all"},
		{"status error", "session_status", map[string]any{"to": "ox"}, "status of ox"},
		{"close self and a name", "close_session", map[string]any{"self": true, "to": "ox"}, "give either self or to, not both"},
		{"close with no target", "close_session", map[string]any{}, "close_session needs to, or self"},
		{"cancelled ask", "ask_choice", map[string]any{"question": "cancel", "options": yesNo},
			"the ask was cancelled: a client dismissed it"},
		{"both ask shapes", "ask_choice", map[string]any{"question": "x", "options": yesNo,
			"questions": []map[string]any{{"question": "y", "options": yesNo}}},
			"give either question or questions, not both"},
		{"bad artifact address", "add_artifact", map[string]any{"url": "https://example.com/x", "title": "T", "source": "/x"}, "an artifact address is exactly"},
		{"show outside the roots", "show_media", map[string]any{"path": "/outside/x.png"}, "the file must be under this seat's working directory"},
		{"show needs a path", "show_media", map[string]any{"title": "T"}, "path"},
		{"a chart of no kind", "show_chart", map[string]any{"kind": "pie", "title": "T"}, "kind is bar, line or stat"},
		{"focus an unknown id", "focus_media", map[string]any{"media_id": "gone"}, "no shared file"},
		{"unknown artifact", "remove_artifact", map[string]any{"artifact": "missing"}, `no artifact "missing"`},
		{"focus an unknown artifact", "focus_artifact", map[string]any{"artifact": "missing"}, `no artifact "missing"`},
		{"refused stage", "stage_command", map[string]any{"command": "ls\nrm x"}, "refused: the command may not carry U+000A"},
		{"missing required field", "send_message", map[string]any{"message": "hi"}, "to"},
		{"wrong type", "session_status", map[string]any{"to": "ox", "lines": "many"}, "lines"},
	}
	for _, c := range cases {
		out, failed := callTool(t, session, c.tool, c.arguments)
		if !failed || !strings.Contains(out, c.want) {
			t.Errorf("%s: got %q failed=%v, want an isError result containing %q", c.name, out, failed, c.want)
		}
	}
}

func TestMCPUnknownToolIsAProtocolError(t *testing.T) {
	_, err := mcpClient(t, fakeBackend()).CallTool(context.Background(), &mcp.CallToolParams{Name: "nope"})
	if err == nil {
		t.Fatal("a tool that does not exist has no result to carry isError")
	}
}

// TestServeMCPSpeaksNewlineDelimitedJSONOnStdio drives serveMCP with raw lines,
// the way a harness's stdio launcher does, and holds stdout to JSON-RPC only.
func TestServeMCPSpeaksNewlineDelimitedJSONOnStdio(t *testing.T) {
	toServer, fromHarness := io.Pipe()
	toHarness, fromServer := io.Pipe()
	served := make(chan error, 1)
	go func() {
		served <- serveMCP(context.Background(), toServer, fromServer)
		_ = fromServer.Close()
	}()
	replies := bufio.NewScanner(toHarness)
	replies.Buffer(make([]byte, 64<<10), maxFrame)
	send := func(line string) {
		if _, err := io.WriteString(fromHarness, line+"\n"); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	read := func() map[string]json.RawMessage {
		t.Helper()
		if !replies.Scan() {
			t.Fatalf("server closed early: %v", replies.Err())
		}
		var frame map[string]json.RawMessage
		if err := json.Unmarshal(replies.Bytes(), &frame); err != nil || string(frame["jsonrpc"]) != `"2.0"` {
			t.Fatalf("stdout carried something other than JSON-RPC: %q", replies.Text())
		}
		return frame
	}

	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`)
	initialize := read()
	if !strings.Contains(string(initialize["result"]), `"protocolVersion":"2025-03-26"`) ||
		!strings.Contains(string(initialize["result"]), `"name":"treehouse"`) {
		t.Fatalf("initialize should negotiate the client's revision and name treehouse: %s", initialize["result"])
	}
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	list := read()
	for _, tool := range mcpToolNames {
		if !strings.Contains(string(list["result"]), `"name":"`+tool+`"`) {
			t.Fatalf("tools/list is missing %s: %s", tool, list["result"])
		}
	}
	send(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"send_message","arguments":{"message":"hi"}}}`)
	call := read()
	if call["error"] != nil || !strings.Contains(string(call["result"]), `"isError":true`) {
		t.Fatalf("a bad call is an isError result, not a JSON-RPC error: %v", call)
	}

	_ = fromHarness.Close()
	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("closing stdin is a clean end, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serveMCP did not return after its input closed")
	}
}

// COI-4677: the tool takes a page with no path, and hands it on as written.
func TestPublishPageToolAcceptsInlineHTML(t *testing.T) {
	var got []string
	session := mcpClient(t, mcpBackend{publishPage: func(title, path, html, page string, _ *publicAsk, _ pageNeeds) (frame, error) {
		got = []string{title, path, html, page}
		return frame{Page: &pageItem{Page: "pg_abcdefghijklmnopqrst", Files: 1}}, nil
	}})
	text, failed := callTool(t, session, "publish_page", map[string]any{"title": "T", "html": "<p>i</p>"})
	if failed || !strings.HasPrefix(text, "published pg_abcdefghijklmnopqrst") || !slices.Equal(got, []string{"T", "", "<p>i</p>", ""}) {
		t.Fatalf("inline publish: %q %v %v", text, failed, got)
	}
}

func TestHostPagePassesAnInlinePage(t *testing.T) {
	var got []string
	session := mcpClient(t, mcpBackend{hostPage: func(title, source, html, page string, _, _ bool) (frame, error) {
		got = []string{title, source, html, page}
		return frame{PageID: "pg_abcdefghijklmnopqrst"}, nil
	}})
	text, failed := callTool(t, session, "host_page", map[string]any{"title": "T", "html": "<p>i</p>"})
	if failed || !slices.Equal(got, []string{"T", "", "<p>i</p>", ""}) {
		t.Fatalf("inline host: %q %v %v", text, failed, got)
	}
}
