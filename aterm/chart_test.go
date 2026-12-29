package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func logins() chartSpec {
	points := make([]chartPoint, 24)
	for hour := range points {
		points[hour] = chartPoint{X: string(rune('0'+hour/10)) + string(rune('0'+hour%10)), Y: float64(hour*3 + 1)}
	}
	return chartSpec{Kind: "bar", Title: "Logins by hour", Source: "accounts log", XLabel: "Hour", Unit: "logins",
		Series: []chartSeries{{Name: "Logins", Points: points}}}
}

func TestAChartIsRefusedPastItsCaps(t *testing.T) {
	long := strings.Repeat("a", 121)
	many := make([]chartPoint, maxChartPoints+1)
	for i := range many {
		many[i] = chartPoint{X: strings.Repeat("x", 3) + string(rune('A'+i%26)) + string(rune('a'+i/26)), Y: 1}
	}
	cases := []struct {
		name   string
		change func(*chartSpec)
		want   string
	}{
		{"a kind it does not draw", func(c *chartSpec) { c.Kind = "pie" }, "kind is bar, line or stat"},
		{"no title", func(c *chartSpec) { c.Title = "  " }, "title is needed"},
		{"a long title", func(c *chartSpec) { c.Title = long }, "title is over 120"},
		{"no series", func(c *chartSpec) { c.Series = nil }, "takes 1 to 4 series"},
		{"five series", func(c *chartSpec) { c.Series = append(c.Series, c.Series[0], c.Series[0], c.Series[0], c.Series[0]) }, "takes 1 to 4 series"},
		{"too many points", func(c *chartSpec) { c.Series[0].Points = many }, "takes 1 to 200 points"},
		{"a repeated x", func(c *chartSpec) { c.Series[0].Points[1].X = c.Series[0].Points[0].X }, "twice"},
		{"stats on a bar", func(c *chartSpec) { c.Stats = []chartStat{{Label: "a", Value: "1"}} }, "series and no stats"},
		{"a stat with series", func(c *chartSpec) { c.Kind = "stat" }, "stats and no series"},
	}
	for _, one := range cases {
		spec := logins()
		one.change(&spec)
		err := spec.validate()
		if err == nil || !strings.Contains(err.Error(), one.want) {
			t.Errorf("%s: got %v, want %q", one.name, err, one.want)
		}
	}
	whole := logins()
	for range 4 {
		whole.Series = append(whole.Series[:1], whole.Series...)
	}
	if err := whole.validate(); err == nil {
		t.Errorf("more than %d points in all is refused", maxChartTotal)
	}
}

func TestAChartCleansItsTextAndSaysItAsATable(t *testing.T) {
	spec := logins()
	spec.Title = "Logins\x1b[31m by hour\n"
	spec.Series[0].Points = spec.Series[0].Points[:2]
	if err := spec.validate(); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsFunc(spec.Title, func(r rune) bool { return r < ' ' }) {
		t.Errorf("a control character left in %q", spec.Title)
	}
	want := "Logins [31m by hour (bar). Source: accounts log\nHour | Logins\n00 | 1 logins\n01 | 4 logins"
	if got := spec.text(); got != want {
		t.Errorf("text table:\n%s\nwant:\n%s", got, want)
	}
	stat := chartSpec{Kind: "stat", Title: "Today", Stats: []chartStat{{Label: "Logins", Value: "1,284", Note: "up 4%"}}}
	if err := stat.validate(); err != nil {
		t.Fatal(err)
	}
	if got := stat.text(); got != "Today (stat)\nLogins: 1,284 (up 4%)" {
		t.Errorf("stat text: %q", got)
	}
}

func TestShowChartMakesAViewForAnySeatAndAnswersTheTable(t *testing.T) {
	h := newAppsHarness(t)
	watcher := h.watcher()
	spec := logins()
	reply := h.client.reply(frame{Type: "chart_show", Token: h.token, Chart: &spec})
	if reply.Type != "chart_shown" || reply.ViewID == "" || !strings.HasPrefix(reply.Text, "Logins by hour (bar)") {
		t.Fatalf("reply = %+v", reply)
	}
	view := watcher.next("view")
	if view.Session != h.seat || view.View == nil || view.View.ID != reply.ViewID {
		t.Fatalf("view frame = %+v", view)
	}
	if v := view.View; v.Server != chartServer || v.Tool != chartTool || v.ResourceURI != chartResourceURI || v.HTML != chartHTML {
		t.Fatalf("a chart is the daemon's own view, paired with mcp__treehouse__show_chart: %+v", v)
	}
	var input chartSpec
	if err := json.Unmarshal(view.View.ToolInput, &input); err != nil || len(input.Series[0].Points) != 24 {
		t.Fatalf("the view's input is the normalized spec: %v %s", err, view.View.ToolInput)
	}
	update := watcher.following()
	if update.Type != "view_update" || update.ViewID != reply.ViewID || !strings.Contains(string(update.ToolResult), "Logins by hour (bar)") {
		t.Fatalf("the result follows, carrying the table: %+v", update)
	}
	if call := h.client.reply(frame{Type: "view_call", ID: "c", ViewID: reply.ViewID, Method: "tools/call", Params: json.RawMessage(`{"name":"x"}`)}); call.Type != "error" || !strings.Contains(call.Error, "no server to call") {
		t.Fatalf("a chart view takes no call: %+v", call)
	}
}

func TestShowChartSpeaksOnlyForALiveSeatAndRefusesABadSpec(t *testing.T) {
	h := newAppsHarness(t)
	spec := logins()
	if got := h.client.reply(frame{Type: "chart_show", Token: "not-a-token", Chart: &spec}); got.Type != "error" || !strings.Contains(got.Error, "names no live one") {
		t.Fatalf("a stranger's token: %+v", got)
	}
	bad := logins()
	bad.Kind = "pie"
	if got := h.client.reply(frame{Type: "chart_show", Token: h.token, Chart: &bad}); got.Type != "error" || !strings.Contains(got.Error, "kind is bar, line or stat") {
		t.Fatalf("a bad kind: %+v", got)
	}
	if got := h.client.reply(frame{Type: "chart_show", Token: h.token}); got.Type != "error" {
		t.Fatalf("no chart: %+v", got)
	}
}

func TestAChartViewReplaysToALateWatcher(t *testing.T) {
	h := newAppsHarness(t)
	spec := logins()
	reply := h.client.reply(frame{Type: "chart_show", Token: h.token, Chart: &spec})
	late := h.watcher()
	if got := late.next("view"); got.View == nil || got.View.ID != reply.ViewID {
		t.Fatalf("a late watcher gets the chart: %+v", got)
	}
	if got := late.following(); got.Type != "view_update" || got.ViewID != reply.ViewID {
		t.Fatalf("then its result: %+v", got)
	}
}
