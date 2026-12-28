package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// linearGateway serves the four tools the frames call. ABC-1 is a whole record, ABC-404
// is absent, ABC-403 is refused and ABC-429 is turned away for volume.
type linearGateway struct {
	mu      sync.Mutex
	calls   map[string]int
	filters []string
	posted  []string
	moved   []string
}

func (f *linearGateway) count(tool string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[tool]
}

func (f *linearGateway) seen(of *[]string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(*of)
}

func (f *linearGateway) note(tool string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[tool]++
}

// linearSay answers as the real gateway does (COI-6168): prose in content[0], the JSON
// only in structuredContent, and a refusal as words alone.
func linearSay(bad bool, value any) (*mcp.CallToolResult, any, error) {
	text, _ := json.Marshal(value)
	if bad {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}}, nil, nil
	}
	var plain any
	_ = json.Unmarshal(text, &plain)
	prose := "generatedFilter: {}\npage:\n offset: 0\n count: 2\n hasMore: true\nitems:\n -\n  id: not json\n"
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: prose}}, StructuredContent: plain}, nil, nil
}

func fakeRecord() map[string]any {
	state := func(id, name, kind string, position float64) map[string]any {
		return map[string]any{"id": id, "name": name, "stateType": kind, "position": position}
	}
	return map[string]any{
		"entityName": "Issue", "id": "uuid-abc-1", "identifier": "ABC-1", "title": "A real\x1b one",
		"url": "https://linear.app/example/issue/ABC-1/a-real-one", "status": "In Review", "statusType": "started",
		"assignee": map[string]any{"id": "u-1", "name": "Sam"}, "updatedAt": "2026-12-27T15:00:00.000Z",
		"description": "See <issue id=\"x\" label=\"ABC-2\" href=\"https://linear.app/example/issue/ABC-2/x\" /> and\r\nmore\x1b",
		"parentIssue": map[string]any{"id": "p", "identifier": "ABC-100", "title": "The parent"},
		"subIssues": map[string]any{"items": []any{map[string]any{"id": "c", "identifier": "ABC-3", "title": "A child", "status": "Todo", "statusType": "unstarted"}},
			"page": map[string]any{"count": 1, "hasMore": false, "offset": 0, "totalCount": 1}},
		"comments": map[string]any{"items": []any{map[string]any{"id": "cm-1", "author": map[string]any{"id": "u-1", "name": "Sam", "type": "User"}, "body": "first\x1b", "createdAt": "2026-12-27T14:00:00.000Z"}},
			"page": map[string]any{"count": 1, "hasMore": true, "offset": 0, "totalCount": 40}},
		"team": map[string]any{"id": "t", "issueStates": []any{
			state("s-done", "Done", "completed", 3), state("s-dup", "Duplicate", "duplicate", 5),
			state("s-block", "Blocked", "started", 2000), state("s-review", "In Review", "started", 1000),
			state("s-todo", "Todo", "unstarted", 1), state("s-back", "Backlog", "backlog", 0),
			state("s-prog", "In Progress", "started", 0), state("s-cancel", "Canceled", "canceled", 4),
		}},
	}
}

func startLinearGateway(t *testing.T) (*linearGateway, *httptest.Server) {
	t.Helper()
	f := &linearGateway{calls: map[string]int{}}
	server := mcp.NewServer(&mcp.Implementation{Name: "fake", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "ListIssues"}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
		View           map[string]any `json:"view"`
		Filter         map[string]any `json:"filter"`
		OrderBy        string         `json:"orderBy"`
		OrderDirection string         `json:"orderDirection"`
		Limit          int            `json:"limit"`
		Select         map[string]any `json:"select"`
	}) (*mcp.CallToolResult, any, error) {
		f.note("ListIssues")
		encoded, _ := json.Marshal(in.Filter)
		f.mu.Lock()
		f.filters = append(f.filters, string(encoded))
		f.mu.Unlock()
		issue := func(key, title string) map[string]any {
			return map[string]any{"id": "uuid-" + key, "identifier": key, "title": title, "url": "https://linear.app/example/issue/" + key,
				"status": "In Review", "statusType": "started", "assignee": map[string]any{"id": "u-1", "name": "Sam"}, "updatedAt": "2026-12-27T15:00:00.000Z"}
		}
		return linearSay(false, map[string]any{"issues": []any{issue("ABC-1", "A waiting\x1b one"), issue("ABC-2", "Another")}, "page": map[string]any{"count": 2, "hasMore": true, "offset": 0}})
	})
	mcp.AddTool(server, &mcp.Tool{Name: "RetrieveEntities"}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
		Entities []struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		} `json:"entities"`
		SelectByType map[string]map[string]any `json:"selectByType"`
	}) (*mcp.CallToolResult, any, error) {
		f.note("RetrieveEntities")
		switch in.Entities[0].ID {
		case "ABC-1":
			return linearSay(false, map[string]any{"entities": []any{fakeRecord()}})
		case "ABC-403":
			return linearSay(true, map[string]any{"error": "forbidden", "message": "You do not have access", "status": 403})
		case "ABC-429":
			return linearSay(true, map[string]any{"error": "rate_limited", "message": "Rate limited. Retry after 600 seconds", "retryAfter": 600})
		}
		return linearSay(false, map[string]any{"entities": []any{}})
	})
	mcp.AddTool(server, &mcp.Tool{Name: "PostComment"}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
		Target struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		} `json:"target"`
		Body string `json:"body"`
	}) (*mcp.CallToolResult, any, error) {
		f.note("PostComment")
		f.mu.Lock()
		f.posted = append(f.posted, in.Target.ID+"|"+in.Body)
		f.mu.Unlock()
		return linearSay(false, map[string]any{"comment": map[string]any{"id": "cm-new", "type": "Comment"}})
	})
	mcp.AddTool(server, &mcp.Tool{Name: "UpdateIssue"}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
		Issue struct {
			ID string `json:"id"`
		} `json:"issue"`
		State struct {
			ID string `json:"id"`
		} `json:"state"`
	}) (*mcp.CallToolResult, any, error) {
		f.note("UpdateIssue")
		f.mu.Lock()
		f.moved = append(f.moved, in.Issue.ID+"|"+in.State.ID)
		f.mu.Unlock()
		return linearSay(false, map[string]any{"issue": map[string]any{"id": in.Issue.ID}})
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return f, web
}

func linearConfigFile(t *testing.T, server string, more map[string]any) string {
	t.Helper()
	config := map[string]any{"url": server}
	for name, value := range more {
		config[name] = value
	}
	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "linear.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func testLinear(t *testing.T, path string) *linearRecords {
	t.Helper()
	linear, err := loadLinear(path, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(linear.close)
	return linear
}

func linearAsk(t *testing.T, client *testClient, message frame) (*linearReply, error) {
	t.Helper()
	reply, err := client.c.request(message)
	if err != nil {
		return nil, err
	}
	if reply.Linear == nil {
		t.Fatalf("%s answered with no linear object: %+v", message.Type, reply)
	}
	return reply.Linear, nil
}

func TestLinearListAsksForTheUsersFilterAndNeverAFinishedRecord(t *testing.T) {
	fake, server := startLinearGateway(t)
	mine := map[string]any{"labels": map[string]any{"$any": []string{"needs-me"}}}
	testDaemonWith(t, daemonOptions{LinearFile: linearConfigFile(t, server.URL, map[string]any{"waiting_filter": mine})})
	client := dialTest(t)

	got, err := linearAsk(t, client, frame{Type: "linear_list", List: linearWaiting})
	if err != nil || got.State != linkOK || got.Records == nil || len(*got.Records) != 2 || !got.More {
		t.Fatalf("list: %+v, %v", got, err)
	}
	row := (*got.Records)[0]
	if row.Key != "ABC-1" || row.Title != "A waiting one" || row.Status == nil || row.Status.Type != "started" || row.Assignee != "Sam" {
		t.Fatalf("row: %+v", row)
	}
	want := `{"$and":[{"labels":{"$any":["needs-me"]}},{"statusType":{"$not":["completed","canceled","duplicate"]}}]}`
	if filters := fake.seen(&fake.filters); len(filters) != 1 || filters[0] != want {
		t.Fatalf("filter sent: %v, want %s", filters, want)
	}
	if _, err := linearAsk(t, client, frame{Type: "linear_list", List: "everything"}); err == nil {
		t.Fatal("a list this daemon does not know is refused")
	}
}

func TestLinearListWithNoFilterIsAssignedToTheSignInsUser(t *testing.T) {
	fake, server := startLinearGateway(t)
	testDaemonWith(t, daemonOptions{LinearFile: linearConfigFile(t, server.URL, nil)})
	if _, err := linearAsk(t, dialTest(t), frame{Type: "linear_list", List: linearWaiting}); err != nil {
		t.Fatal(err)
	}
	want := `{"$and":[{"assignee":{"$is":"current"}},{"statusType":{"$not":["completed","canceled","duplicate"]}}]}`
	if filters := fake.seen(&fake.filters); len(filters) != 1 || filters[0] != want {
		t.Fatalf("filter sent: %v, want %s", filters, want)
	}
}

func TestLinearRecordIsWholeAndItsWordsAreCleaned(t *testing.T) {
	fake, server := startLinearGateway(t)
	testDaemonWith(t, daemonOptions{LinearFile: linearConfigFile(t, server.URL, nil)})
	client := dialTest(t)

	got, err := linearAsk(t, client, frame{Type: "linear_record", Key: "abc-1"})
	if err != nil || got.State != linkOK || got.Record == nil {
		t.Fatalf("record: %+v, %v", got, err)
	}
	record := got.Record
	if record.Key != "ABC-1" || record.Title != "A real one" || record.Description != "See ABC-2 and\nmore" {
		t.Fatalf("record: %+v", record)
	}
	if record.Parent == nil || record.Parent.Key != "ABC-100" || len(record.Children) != 1 || record.Children[0].Status.Name != "Todo" {
		t.Fatalf("parent and children: %+v", record)
	}
	if len(record.Comments) != 1 || record.Comments[0].Author != "Sam" || record.Comments[0].Body != "first" || !got.MoreComments {
		t.Fatalf("comments: %+v more=%v", record.Comments, got.MoreComments)
	}
	var next []string
	for _, status := range record.NextStatuses {
		next = append(next, status.Name)
	}
	if want := []string{"Backlog", "Todo", "In Progress", "Blocked", "Done", "Canceled"}; !slices.Equal(next, want) {
		t.Fatalf("next statuses %v, want %v: the current status and the duplicate type are left out, the rest in workflow order", next, want)
	}

	// A second read inside the fresh window spends no call.
	if _, err := linearAsk(t, client, frame{Type: "linear_record", Key: "ABC-1"}); err != nil || fake.count("RetrieveEntities") != 1 {
		t.Fatalf("a held read asked again: %d calls, %v", fake.count("RetrieveEntities"), err)
	}
}

func TestLinearRecordSaysEveryState(t *testing.T) {
	_, server := startLinearGateway(t)
	testDaemonWith(t, daemonOptions{LinearFile: linearConfigFile(t, server.URL, nil)})
	client := dialTest(t)
	for key, want := range map[string]string{"ABC-404": linkNotFound, "ABC-403": linkNoAccess} {
		if got, err := linearAsk(t, client, frame{Type: "linear_record", Key: key}); err != nil || got.State != want || got.Record != nil {
			t.Errorf("%s: %+v, %v, want %s", key, got, err, want)
		}
	}
	if _, err := linearAsk(t, client, frame{Type: "linear_record", Key: "not a key"}); err == nil {
		t.Error("a malformed key is refused")
	}
}

func TestLinearWritesNeedTheUsersWordAndLandOnTheRecord(t *testing.T) {
	fake, server := startLinearGateway(t)
	file := linearConfigFile(t, server.URL, nil)
	testDaemonWith(t, daemonOptions{LinearFile: file})
	client := dialTest(t)

	for _, message := range []frame{{Type: "linear_comment", Key: "ABC-1", Body: "hi"}, {Type: "linear_status", Key: "ABC-1", To: "Done"}} {
		refusal, err := linearAsk(t, client, message)
		if err == nil || refusal != nil {
			t.Fatalf("%s on a read-only host: %+v, %v", message.Type, refusal, err)
		}
	}
	if fake.count("PostComment")+fake.count("UpdateIssue") != 0 || fake.count("RetrieveEntities") != 0 {
		t.Fatal("a refused write reached the connector")
	}
}

func TestLinearWriteCommentsMovesAndDropsWhatItMadeUntrue(t *testing.T) {
	fake, server := startLinearGateway(t)
	testDaemonWith(t, daemonOptions{LinearFile: linearConfigFile(t, server.URL, map[string]any{"write": true, "comment_suffix": "-- from Treehouse"})})
	client := dialTest(t)

	if _, err := linearAsk(t, client, frame{Type: "linear_record", Key: "ABC-1"}); err != nil {
		t.Fatal(err)
	}
	comment, err := linearAsk(t, client, frame{Type: "linear_comment", Key: "ABC-1", Body: "looks right"})
	if err != nil || comment.State != linkOK || comment.Comment == nil || comment.Comment.ID != "cm-new" {
		t.Fatalf("comment: %+v, %v", comment, err)
	}
	if posted := fake.seen(&fake.posted); len(posted) != 1 || posted[0] != "uuid-abc-1|looks right\n\n-- from Treehouse" {
		t.Fatalf("posted %q", posted)
	}
	before := fake.count("RetrieveEntities")
	if _, err := linearAsk(t, client, frame{Type: "linear_record", Key: "ABC-1"}); err != nil || fake.count("RetrieveEntities") != before+1 {
		t.Fatalf("a write must drop the held read, got %d calls after %d: %v", fake.count("RetrieveEntities"), before, err)
	}

	moved, err := linearAsk(t, client, frame{Type: "linear_status", Key: "ABC-1", To: "done"})
	if err != nil || moved.State != linkOK || moved.Status == nil || moved.Status.Name != "Done" || moved.Status.Type != "completed" {
		t.Fatalf("status: %+v, %v", moved, err)
	}
	if moved := fake.seen(&fake.moved); len(moved) != 1 || moved[0] != "uuid-abc-1|s-done" {
		t.Fatalf("moved %q", moved)
	}
	refusal, err := client.c.request(frame{Type: "linear_status", Key: "ABC-1", To: "Shipped"})
	if err == nil || refusal.Reason != reasonUnknownStatus || fake.count("UpdateIssue") != 1 {
		t.Fatalf("a status the team lacks: %+v, %v, %d moves", refusal, err, fake.count("UpdateIssue"))
	}
	if refusal, err := client.c.request(frame{Type: "linear_comment", Key: "ABC-1", Body: "  "}); err == nil || fake.count("PostComment") != 1 {
		t.Fatalf("an empty comment: %+v, %v", refusal, err)
	}
}

func TestLinearForgetDropsLinkResolvesHeldAnswer(t *testing.T) {
	t.Setenv("TEST_LINK_KEY", "Bearer yes")
	var calls atomic.Int32
	links := testLinks(t, linksConfig(t, fakeIssues(t, &calls, "Bearer yes").URL, nil))
	if got := links.resolve([]string{"ABC-1"}); got[0].State != linkOK {
		t.Fatalf("resolve: %+v", got)
	}
	settleLinks(t, links)
	_, server := startLinearGateway(t)
	linear := testLinear(t, linearConfigFile(t, server.URL, nil))
	linear.links = links
	linear.forget("ABC-1")
	links.mu.Lock()
	held := links.cache.held["linear ABC-1"]
	links.mu.Unlock()
	if held != nil {
		t.Fatal("a write left link_resolve's answer for the record in place")
	}
}

func TestLinearRateLimitPausesEveryCall(t *testing.T) {
	fake, server := startLinearGateway(t)
	testDaemonWith(t, daemonOptions{LinearFile: linearConfigFile(t, server.URL, nil)})
	client := dialTest(t)
	if got, err := linearAsk(t, client, frame{Type: "linear_record", Key: "ABC-429"}); err != nil || got.State != linkUnavailable {
		t.Fatalf("a call turned away: %+v, %v", got, err)
	}
	asked := fake.count("RetrieveEntities")
	if got, err := linearAsk(t, client, frame{Type: "linear_record", Key: "ABC-1"}); err != nil || got.State != linkUnavailable || fake.count("RetrieveEntities") != asked {
		t.Fatalf("a paused source took a call: %+v, %v, %d then %d", got, err, asked, fake.count("RetrieveEntities"))
	}
}

func TestLinearIsOfferedOnlyWithAConnectorAndNeedsAPasskey(t *testing.T) {
	d, _ := wsDaemon(t)
	d.local().passkeys, _ = newPasskeyStore("", passkeyRPID, []string{passkeyOrigin})
	bare := pipeClient(t, d, peerStanding{})
	if welcome := nextFrame(t, bare, "welcome"); slices.Contains(welcome.Features, linearRecordsFeature) {
		t.Fatalf("no connector, no feature: %+v", welcome.Features)
	}
	if refusal, err := bare.request(frame{Type: "linear_list", List: linearWaiting}); err == nil || refusal.Reason != reasonNotConfigured {
		t.Fatalf("unconfigured: %+v, %v", refusal, err)
	}

	fake, server := startLinearGateway(t)
	d.linear = testLinear(t, linearConfigFile(t, server.URL, nil))
	device := pipeClient(t, d, peerStanding{web: true, remote: true})
	welcome := nextFrame(t, device, "welcome")
	if !slices.Contains(welcome.Features, linearRecordsFeature) || slices.Contains(welcome.Features, linearWriteFeature) {
		t.Fatalf("a read-only connector offers records and not write: %+v", welcome.Features)
	}
	encoded, _ := json.Marshal(welcome)
	if strings.Contains(string(encoded), "127.0.0.1") {
		t.Fatalf("no connector address reaches a client: %s", encoded)
	}
	for _, message := range []frame{{Type: "linear_list", List: linearWaiting}, {Type: "linear_record", Key: "ABC-1"}, {Type: "linear_comment", Key: "ABC-1", Body: "x"}, {Type: "linear_status", Key: "ABC-1", To: "Done"}} {
		refusal, err := device.request(message)
		if err == nil || refusal.Reason != reasonPasskeyRequired {
			t.Fatalf("a locked device on %s: %+v, %v", message.Type, refusal, err)
		}
	}
	if total := fake.count("ListIssues") + fake.count("RetrieveEntities") + fake.count("PostComment") + fake.count("UpdateIssue"); total != 0 {
		t.Fatalf("a locked device reached the connector %d times", total)
	}

	d.linear.config.Write = true
	if features := d.linear.features(); !slices.Contains(features, linearWriteFeature) {
		t.Fatalf("a write sign-in offers linear-write: %v", features)
	}
}

func TestLoadLinearReadsOneFileAndRefusesTheRest(t *testing.T) {
	if linear, err := loadLinear(filepath.Join(t.TempDir(), "none.json"), t.Logf); linear != nil || err != nil {
		t.Errorf("no file is no feature and no complaint: %v %v", linear, err)
	}
	for name, config := range map[string]string{
		"a field it does not know": `{"url":"http://127.0.0.1:1","surprise":true}`,
		"no connector at all":      `{}`,
		"a url that is not http":   `{"url":"file:///etc/passwd"}`,
	} {
		path := filepath.Join(t.TempDir(), "linear.json")
		if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
		if linear, err := loadLinear(path, t.Logf); err == nil || linear != nil {
			t.Errorf("%s: %v %v", name, linear, err)
		}
	}
}

func TestLinearBodyKeepsLinesAndCutsToSize(t *testing.T) {
	got, cut := linearBody("one\r\ntwo\x1b\tthree <issue id=\"i\" label=\"ABC-7\" href=\"https://x\" />", 100)
	if got != "one\ntwo\tthree ABC-7" || cut {
		t.Fatalf("got %q cut=%v", got, cut)
	}
	if got, cut := linearBody(strings.Repeat("é", 10), 4); got != "ééé…" || !cut {
		t.Fatalf("got %q cut=%v", got, cut)
	}
}
