package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const pushWidget = `{"format":"treehouse.widget.v1","title":"Queue","source":{"kind":"push"},"every":"15m","blocks":[{"type":"stat","label":"open","value":"{open}"}]}`

func urlWidget(address string) []byte {
	return []byte(`{"format":"treehouse.widget.v1","title":"Price","source":{"kind":"url","url":"` + address +
		`"},"every":"15m","blocks":[{"type":"stat","label":"price","value":"{price}"}]}`)
}

func mcpWidget(server, tool string) []byte {
	return []byte(`{"format":"treehouse.widget.v1","title":"Market","source":{"kind":"mcp","server":"` + server +
		`","tool":"` + tool + `","arguments":{"item":"iron"}},"every":"1h","blocks":[{"type":"text","text":"{item}"}]}`)
}

// fakeSeat is a live session of role with a token, without a process behind it.
func fakeSeat(d *daemon, name, role string) *ptySession {
	s := &ptySession{d: d, name: name, role: role, seat: "claude", token: "token-" + randomID(12), started: time.Now()}
	d.mu.Lock()
	d.sessions[name], d.tokens[s.token] = s, s
	d.mu.Unlock()
	return s
}

func endSeat(d *daemon, s *ptySession) {
	d.mu.Lock()
	delete(d.sessions, s.name)
	delete(d.tokens, s.token)
	d.mu.Unlock()
}

// readDue runs what the scheduler would at now, and says how many reads that was.
func readDue(d *daemon, now time.Time) int {
	jobs := d.dueWidgets(now)
	for _, job := range jobs {
		d.readWidget(context.Background(), job)
	}
	return len(jobs)
}

func onlyWidget(t *testing.T, d *daemon) widgetView {
	t.Helper()
	views := d.widgetViews(nil)
	if len(views) != 1 {
		t.Fatalf("want one widget, got %+v", views)
	}
	return views[0]
}

func TestAWidgetDefinitionTheClientCannotDrawIsRefused(t *testing.T) {
	if _, _, err := parseWidgetDefinition([]byte(pushWidget)); err != nil {
		t.Fatalf("a push widget may name how often it is written: %v", err)
	}
	for name, change := range map[string][2]string{
		"another format":   {`treehouse.widget.v1`, `treehouse.widget.v2`},
		"an unknown key":   {`"title"`, `"color":"red","title"`},
		"no title":         {`"Queue"`, `" "`},
		"an unknown block": {`"type":"stat"`, `"type":"chart"`},
		"a block key":      {`"label":"open"`, `"label":"open","unit":"x"`},
		"a long value":     {`"open","value"`, `"` + strings.Repeat("a", 201) + `","value"`},
		"too often":        {`"15m"`, `"5m"`},
		"too seldom":       {`"15m"`, `"25h"`},
		"a source kind":    {`"kind":"push"`, `"kind":"command"`},
		"a push url":       {`"kind":"push"`, `"kind":"push","url":"https://a.example.com"`},
		"an http link":     {`"blocks"`, `"link":"http://a.example.com","blocks"`},
		"a url every":      {`"source":{"kind":"push"},"every":"15m"`, `"source":{"kind":"url","url":"https://a.example.com"}`},
	} {
		changed := strings.Replace(pushWidget, change[0], change[1], 1)
		if changed == pushWidget {
			t.Fatalf("%s changed nothing", name)
		}
		if _, _, err := parseWidgetDefinition([]byte(changed)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestASeatsWidgetReachesEveryClientAndOutlivesIt(t *testing.T) {
	_, token := askingSeat(t)
	watcher := subscribed(t)
	if first := nextFrame(t, watcher, "widgets"); first.Widgets == nil || len(*first.Widgets) != 0 {
		t.Fatalf("a subscriber hears the set even when it is empty: %+v", first.Widgets)
	}
	ask := dialTest(t).c
	saved, err := ask.request(frame{Type: "widget_save", Token: token, Definition: json.RawMessage(pushWidget)})
	if err != nil || !strings.HasPrefix(saved.WidgetID, "wg_") {
		t.Fatalf("save = %+v, %v", saved, err)
	}
	nextFrame(t, watcher, "widgets")
	if _, err := ask.request(frame{Type: "widget_data", Token: token, WidgetID: saved.WidgetID, WidgetData: json.RawMessage(`{"open":3}`)}); err != nil {
		t.Fatalf("data: %v", err)
	}
	got := (*nextFrame(t, watcher, "widgets").Widgets)[0]
	if string(got.Data) != `{"open":3}` || got.DataAt == "" || got.SeatEnded || got.Session != "eng-platform-beetle-ox" {
		t.Fatalf("the client reads the data and its owner: %+v", got)
	}

	if _, err := dialTest(t).c.request(frame{Type: "close", Target: "eng-platform-beetle-ox", Force: true}); err != nil {
		t.Fatalf("close: %v", err)
	}
	if after := (*nextFrame(t, watcher, "widgets").Widgets)[0]; !after.SeatEnded {
		t.Fatalf("an ended seat's widget stays and says so: %+v", after)
	}

	person := dialTest(t).c
	refused, err := person.request(frame{Type: "widget_remove", WidgetID: "wg_missing"})
	if err == nil || refused.Reason != reasonUnknownWidget {
		t.Fatalf("an unknown widget is refused with a reason: %+v, %v", refused, err)
	}
	removed, err := person.request(frame{Type: "widget_remove", WidgetID: saved.WidgetID})
	if err != nil || removed.Widgets == nil || len(*removed.Widgets) != 0 {
		t.Fatalf("remove = %+v, %v", removed, err)
	}
}

func TestOnlyTheOwnerWritesALiveSeatsWidgetAndTheSaverBecomesItsScope(t *testing.T) {
	d, _ := wsDaemon(t)
	owner, other := fakeSeat(d, "scientist-evie", "scientist"), fakeSeat(d, "analyst-ox", "analyst")
	id, err := d.saveWidget(owner, "", []byte(pushWidget))
	if err != nil {
		t.Fatal(err)
	}
	for name, attempt := range map[string]func() error{
		"data":   func() error { return d.setWidgetData(other, id, []byte(`{}`)) },
		"save":   func() error { _, err := d.saveWidget(other, id, []byte(pushWidget)); return err },
		"remove": func() error { return d.removeWidget(id, other) },
	} {
		if err := attempt(); err == nil || reasonFor(err) != reasonWidgetOwned {
			t.Fatalf("%s by another seat while the owner lives = %v", name, err)
		}
	}
	endSeat(d, owner)
	if _, err := d.saveWidget(other, id, []byte(pushWidget)); err != nil {
		t.Fatalf("any seat edits once the owner ended: %v", err)
	}
	if record := d.widgets.list[0]; record.Role != "analyst" || record.Session != "analyst-ox" {
		t.Fatalf("the saver is the new owner and scope: %+v", record)
	}
}

func TestAWidgetRefusesATokenAndTheHostKeepsOnlySoMany(t *testing.T) {
	d, _ := wsDaemon(t)
	s := fakeSeat(d, "scientist-evie", "scientist")
	// Escaped, so the check must read the decoded bytes.
	escaped := `t` + strings.TrimPrefix(s.token, "t")
	if _, err := d.saveWidget(s, "", []byte(strings.Replace(pushWidget, "Queue", escaped, 1))); reasonFor(err) != reasonWidgetRefused {
		t.Fatalf("a token in a definition = %v", err)
	}
	id, err := d.saveWidget(s, "", []byte(pushWidget))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.setWidgetData(s, id, []byte(`{"open":"`+s.token+`"}`)); reasonFor(err) != reasonWidgetRefused {
		t.Fatalf("a token in data = %v", err)
	}
	for _, body := range []string{`[1]`, `{"a":"` + strings.Repeat("a", widgetDataMax) + `"}`} {
		if err := d.setWidgetData(s, id, []byte(body)); err == nil {
			t.Fatalf("%.20s was accepted", body)
		}
	}
	for i := 1; i < widgetsMax; i++ {
		if _, err := d.saveWidget(s, "", []byte(pushWidget)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.saveWidget(s, "", []byte(pushWidget)); reasonFor(err) != reasonWidgetsFull {
		t.Fatalf("over the cap = %v", err)
	}
}

func TestAURLWidgetIsReadOnScheduleWithNoSeatAndSurvivesARestart(t *testing.T) {
	price := "1"
	web := newFakeWeb(t, func(w http.ResponseWriter, _ *http.Request) {
		if price == "" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"price":` + price + `}`))
	})
	path := filepath.Join(t.TempDir(), widgetsFile)
	d, _ := wsDaemon(t)
	d.widgets.web = web.previewer()
	if err := d.widgets.load(path); err != nil {
		t.Fatal(err)
	}
	s := fakeSeat(d, "scientist-evie", "scientist")
	if _, err := d.saveWidget(s, "", urlWidget("https://data.example.com/price")); err != nil {
		t.Fatal(err)
	}
	endSeat(d, s)
	now := time.Now()
	if readDue(d, now) != 1 || string(onlyWidget(t, d).Data) != `{"price":1}` {
		t.Fatalf("the daemon reads it with no seat alive: %+v", onlyWidget(t, d))
	}
	if readDue(d, now.Add(time.Minute)) != 0 {
		t.Fatal("it is read once an interval")
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the file is the owner's only: %v %v", info, err)
	}

	restarted, _ := wsDaemon(t)
	restarted.widgets.web = web.previewer()
	if err := restarted.widgets.load(path); err != nil {
		t.Fatal(err)
	}
	if !restarted.widgets.scheduled() || string(onlyWidget(t, restarted).Data) != `{"price":1}` {
		t.Fatalf("a restart keeps the widget and its data: %+v", onlyWidget(t, restarted))
	}
	price = "2"
	if readDue(restarted, now.Add(16*time.Minute)) != 1 || string(onlyWidget(t, restarted).Data) != `{"price":2}` {
		t.Fatalf("the data changes on schedule: %+v", onlyWidget(t, restarted))
	}
	price = ""
	readDue(restarted, now.Add(32*time.Minute))
	if got := onlyWidget(t, restarted); string(got.Data) != `{"price":2}` || got.Error != widgetErrorFailed || got.FailedAt == "" {
		t.Fatalf("a failure keeps the last good data: %+v", got)
	}
	_, asked := web.saw()
	for _, request := range asked {
		if request.Header.Get("Authorization") != "" || request.Header.Get("Cookie") != "" {
			t.Fatalf("no credential is ever sent: %v", request.Header)
		}
	}
}

func TestAURLWidgetNeverReachesAnAddressThatIsNotPublic(t *testing.T) {
	web := newFakeWeb(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://inside.example.com/secret", http.StatusFound)
	})
	for name, addresses := range map[string]string{"loop.example.com": "127.0.0.1", "lan.example.com": "192.168.1.5", "tailnet.example.com": "100.100.1.2", "inside.example.com": "10.0.0.1"} {
		web.names[name] = [][]string{{addresses}}
	}
	for _, host := range []string{"loop.example.com", "lan.example.com", "tailnet.example.com", "public.example.com"} {
		if _, word := fetchWidgetURL(context.Background(), web.previewer(), "https://"+host+"/x"); word != widgetErrorRefused {
			t.Errorf("%s = %q, want refused", host, word)
		}
	}
	dialed, _ := web.saw()
	if len(dialed) != 1 {
		t.Fatalf("only the public first hop is ever dialed: %v", dialed)
	}
	d, _ := wsDaemon(t)
	s := fakeSeat(d, "scientist-evie", "scientist")
	if _, err := d.saveWidget(s, "", urlWidget("https://data.example.com/")); reasonFor(err) != reasonWidgetRefused {
		t.Fatalf("a host with url widgets off refuses one: %v", err)
	}
	d.widgets.web = web.previewer()
	for _, address := range []string{"http://data.example.com/", "https://data.example.com:8443/", withPassword("data.example.com")} {
		if _, err := d.saveWidget(s, "", urlWidget(address)); reasonFor(err) != reasonWidgetRefused {
			t.Errorf("%s = %v", address, err)
		}
	}
}

type marketInput struct {
	Item string `json:"item"`
}

// fakeToolServer is an MCP server over HTTP with one read-only and one writing tool,
// and mcp-beaver's info tool when beaver.
func fakeToolServer(t *testing.T, beaver bool, writes *int) string {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "fake", Version: "1"}, nil)
	echo := func(_ context.Context, _ *mcp.CallToolRequest, input marketInput) (*mcp.CallToolResult, any, error) {
		return nil, map[string]any{"item": input.Item}, nil
	}
	if beaver {
		mcp.AddTool(server, &mcp.Tool{Name: beaverTool, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, echo)
	}
	mcp.AddTool(server, &mcp.Tool{Name: "get_market", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, echo)
	mcp.AddTool(server, &mcp.Tool{Name: "buy"}, func(context.Context, *mcp.CallToolRequest, marketInput) (*mcp.CallToolResult, any, error) {
		*writes++
		return nil, map[string]any{}, nil
	})
	web := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil))
	t.Cleanup(web.Close)
	return web.URL
}

func writeInventory(t *testing.T, path string, servers map[string]any) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"mcpServers": servers})
	if err == nil {
		err = os.WriteFile(path, raw, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestAnMCPWidgetIsReadUnderTheRoleThatSavedIt(t *testing.T) {
	writes := 0
	beaver, plain := fakeToolServer(t, true, &writes), fakeToolServer(t, false, &writes)
	inventory := filepath.Join(t.TempDir(), "mcporter.json")
	scoped := func(role string) map[string]any {
		return map[string]any{"baseUrl": beaver, "x-aos": map[string]any{"seat_profile": role}}
	}
	servers := map[string]any{
		"market": scoped("scientist"),
		"hosted": map[string]any{"baseUrl": plain},
		"local":  map[string]any{"command": "true"},
		"keyed":  map[string]any{"baseUrl": beaver, "headers": map[string]any{"Authorization": "${HOME}"}},
		"codex":  map[string]any{"baseUrl": beaver, "x-aos": map[string]any{"harnesses": []string{"codex"}}},
	}
	writeInventory(t, inventory, servers)
	d, _ := wsDaemon(t)
	d.widgets.inventory = inventory
	scientist, analyst := fakeSeat(d, "scientist-evie", "scientist"), fakeSeat(d, "analyst-ox", "analyst")
	for name, each := range map[string]struct {
		seat         *ptySession
		server, tool string
		reason       string
	}{
		"a writing tool":     {scientist, "market", "buy", widgetErrorNotAllowed},
		"a missing tool":     {scientist, "market", "sell", widgetErrorNotAllowed},
		"another role":       {analyst, "market", "get_market", widgetErrorNotAllowed},
		"another harness":    {scientist, "codex", "get_market", widgetErrorNotAllowed},
		"not mcp-beaver":     {scientist, "hosted", "get_market", widgetErrorNotAllowed},
		"a stdio server":     {scientist, "local", "get_market", widgetErrorNotAllowed},
		"no such server":     {scientist, "gone", "get_market", widgetErrorNotAllowed},
		"a header to expand": {scientist, "keyed", "get_market", reasonWidgetRefused},
	} {
		if _, err := d.saveWidget(each.seat, "", mcpWidget(each.server, each.tool)); reasonFor(err) != each.reason {
			t.Errorf("%s = %v", name, err)
		}
	}
	if _, err := d.saveWidget(scientist, "", mcpWidget("market", "get_market")); err != nil {
		t.Fatal(err)
	}
	endSeat(d, scientist)
	now := time.Now()
	readDue(d, now)
	if got := onlyWidget(t, d); string(got.Data) != `{"item":"iron"}` || got.Error != "" {
		t.Fatalf("it refreshes with no seat alive: %+v", got)
	}
	reads := func(s *ptySession) bool {
		reply := d.widgetViews(func(record *widgetRecord) bool {
			server, word := loadMCPServer(inventory, record.spec.Source.Server)
			return word == "" && scopeMay(s.role, s.seat)(server)
		})
		return reply[0].Data != nil
	}
	if reads(analyst) || !reads(fakeSeat(d, "scientist-two", "scientist")) {
		t.Fatal("a seat lists an mcp widget's data only when its role has the server")
	}
	servers["market"] = scoped("analyst")
	writeInventory(t, inventory, servers)
	readDue(d, now.Add(2*time.Hour))
	if got := onlyWidget(t, d); got.Error != widgetErrorNotAllowed || string(got.Data) != `{"item":"iron"}` {
		t.Fatalf("a narrowed scope stops the refresh and keeps the last data: %+v", got)
	}
	if writes != 0 {
		t.Fatalf("the daemon called a writing tool %d times", writes)
	}
}

// The four tools over a real daemon, as a seat's harness calls them.
func TestASeatKeepsAWidgetThroughMCP(t *testing.T) {
	_, token := askingSeat(t)
	t.Setenv(sessionTokenEnv, token)
	session := mcpClient(t, liveBackend)
	call := func(tool string, arguments map[string]any) string {
		t.Helper()
		out, failed := callTool(t, session, tool, arguments)
		if failed {
			t.Fatalf("%s: %s", tool, out)
		}
		return out
	}
	var definition map[string]any
	if err := json.Unmarshal([]byte(pushWidget), &definition); err != nil {
		t.Fatal(err)
	}
	id := strings.TrimPrefix(call("save_widget", map[string]any{"definition": definition}), "saved ")
	definition["title"] = "Backlog"
	call("save_widget", map[string]any{"definition": definition, "id": id})
	call("set_widget_data", map[string]any{"id": id, "data": map[string]any{"open": 7}})
	listed := call("list_widgets", map[string]any{})
	for _, want := range []string{id, "Backlog", `"open": 7`} {
		if !strings.Contains(listed, want) {
			t.Fatalf("list lacks %q: %s", want, listed)
		}
	}
	call("remove_widget", map[string]any{"id": id})
	if after := call("list_widgets", map[string]any{}); strings.Contains(after, id) {
		t.Fatalf("the widget is still listed: %s", after)
	}
}
