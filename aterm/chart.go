package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// chartFeature is how a client or tool knows the daemon takes chart_show (COI-6373).
const chartFeature = "chart-views"

const (
	chartResourceURI = "ui://treehouse/chart"
	chartServer      = "treehouse"
	chartTool        = "show_chart"

	maxChartSeries   = 4
	maxChartPoints   = 200
	maxChartTotal    = 800
	maxChartStats    = 6
	maxChartTitle    = 120
	maxChartSource   = 200
	maxChartLabel    = 60
	maxChartName     = 60
	maxChartValue    = 40
	maxChartStatNote = 120
)

//go:embed chart_view.html
var chartHTML string // the one renderer: data in, never markup (references/charts.md)

type chartPoint struct {
	X string  `json:"x" jsonschema:"the category of a bar, or the position along a line, as a label"`
	Y float64 `json:"y" jsonschema:"the value, a finite number"`
}

type chartSeries struct {
	Name   string       `json:"name" jsonschema:"what this series is, shown in the legend"`
	Points []chartPoint `json:"points"`
}

type chartStat struct {
	Label string `json:"label" jsonschema:"what the number is, in sentence case"`
	Value string `json:"value" jsonschema:"the number as it should read, such as 1,284 or 12.9K or 98%"`
	Note  string `json:"note,omitempty" jsonschema:"one short line under the number, such as a comparison"`
}

// chartSpec is what show_chart takes and what the view draws from.
type chartSpec struct {
	Kind   string        `json:"kind" jsonschema:"bar, line or stat"`
	Title  string        `json:"title" jsonschema:"what the chart shows, at most 120 characters"`
	Source string        `json:"source,omitempty" jsonschema:"where the data came from, shown under the chart"`
	XLabel string        `json:"x_label,omitempty" jsonschema:"the horizontal axis title"`
	YLabel string        `json:"y_label,omitempty" jsonschema:"the vertical axis title"`
	Unit   string        `json:"unit,omitempty" jsonschema:"what a value counts, appended to each value, such as logins or %"`
	Series []chartSeries `json:"series,omitempty" jsonschema:"1 to 4 series for bar and line, 200 points each and 800 in all"`
	Stats  []chartStat   `json:"stats,omitempty" jsonschema:"1 to 6 headline numbers for stat"`
}

// cleanChartText drops control characters and trims, so a label is one plain line.
func cleanChartText(text string, most int, what string) (string, error) {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text))
	if utf8.RuneCountInString(text) > most {
		return "", withExit(exitUsage, fmt.Errorf("%s is over %d characters", what, most))
	}
	return text, nil
}

// validate checks the spec against its caps and cleans its text in place.
func (c *chartSpec) validate() error {
	fields := []struct {
		text *string
		most int
		what string
		need bool
	}{
		{&c.Title, maxChartTitle, "title", true}, {&c.Source, maxChartSource, "source", false},
		{&c.XLabel, maxChartLabel, "x_label", false}, {&c.YLabel, maxChartLabel, "y_label", false},
		{&c.Unit, maxChartLabel, "unit", false},
	}
	for _, field := range fields {
		cleaned, err := cleanChartText(*field.text, field.most, field.what)
		if err != nil {
			return err
		}
		if field.need && cleaned == "" {
			return withExit(exitUsage, fmt.Errorf("%s is needed", field.what))
		}
		*field.text = cleaned
	}
	switch c.Kind {
	case "stat":
		if len(c.Series) > 0 {
			return withExit(exitUsage, errors.New("a stat takes stats and no series"))
		}
		if len(c.Stats) == 0 || len(c.Stats) > maxChartStats {
			return withExit(exitUsage, fmt.Errorf("a stat takes 1 to %d stats", maxChartStats))
		}
		for i := range c.Stats {
			stat := &c.Stats[i]
			var err error
			if stat.Label, err = cleanChartText(stat.Label, maxChartName, "a stat label"); err != nil {
				return err
			}
			if stat.Value, err = cleanChartText(stat.Value, maxChartValue, "a stat value"); err != nil {
				return err
			}
			if stat.Note, err = cleanChartText(stat.Note, maxChartStatNote, "a stat note"); err != nil {
				return err
			}
			if stat.Label == "" || stat.Value == "" {
				return withExit(exitUsage, fmt.Errorf("stat %d needs a label and a value", i+1))
			}
		}
	case "bar", "line":
		if len(c.Stats) > 0 {
			return withExit(exitUsage, fmt.Errorf("a %s takes series and no stats", c.Kind))
		}
		return c.validateSeries()
	default:
		return withExit(exitUsage, fmt.Errorf("kind is bar, line or stat, not %q", c.Kind))
	}
	return nil
}

func (c *chartSpec) validateSeries() error {
	if len(c.Series) == 0 || len(c.Series) > maxChartSeries {
		return withExit(exitUsage, fmt.Errorf("a %s takes 1 to %d series", c.Kind, maxChartSeries))
	}
	total := 0
	for si := range c.Series {
		series := &c.Series[si]
		var err error
		if series.Name, err = cleanChartText(series.Name, maxChartName, "a series name"); err != nil {
			return err
		}
		if series.Name == "" {
			return withExit(exitUsage, fmt.Errorf("series %d needs a name", si+1))
		}
		if len(series.Points) == 0 || len(series.Points) > maxChartPoints {
			return withExit(exitUsage, fmt.Errorf("series %q takes 1 to %d points", series.Name, maxChartPoints))
		}
		total += len(series.Points)
		seen := map[string]bool{}
		for pi := range series.Points {
			point := &series.Points[pi]
			if point.X, err = cleanChartText(point.X, maxChartLabel, "a point's x"); err != nil {
				return err
			}
			if point.X == "" {
				return withExit(exitUsage, fmt.Errorf("series %q point %d needs an x", series.Name, pi+1))
			}
			if math.IsNaN(point.Y) || math.IsInf(point.Y, 0) {
				return withExit(exitUsage, fmt.Errorf("series %q point %d is not a finite number", series.Name, pi+1))
			}
			if seen[point.X] {
				return withExit(exitUsage, fmt.Errorf("series %q has x %q twice", series.Name, point.X))
			}
			seen[point.X] = true
		}
	}
	if total > maxChartTotal {
		return withExit(exitUsage, fmt.Errorf("a chart takes %d points in all, not %d", maxChartTotal, total))
	}
	return nil
}

// chartNumber is a value as a person reads it, with no trailing zeros.
func chartNumber(value float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", value), "0"), ".")
}

// text is the chart as plain words: the fallback for a client that cannot draw it, and
// what the seat reads back. Short and whole, so a few-line step still says it.
func (c *chartSpec) text() string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s (%s)", c.Title, c.Kind)
	if c.Source != "" {
		fmt.Fprintf(&out, ". Source: %s", c.Source)
	}
	out.WriteString("\n")
	if c.Kind == "stat" {
		for _, stat := range c.Stats {
			fmt.Fprintf(&out, "%s: %s", stat.Label, stat.Value)
			if stat.Note != "" {
				fmt.Fprintf(&out, " (%s)", stat.Note)
			}
			out.WriteString("\n")
		}
		return strings.TrimRight(out.String(), "\n")
	}
	var labels []string
	for _, series := range c.Series {
		for _, point := range series.Points {
			if !slices.Contains(labels, point.X) {
				labels = append(labels, point.X)
			}
		}
	}
	head := []string{c.XLabel}
	for _, series := range c.Series {
		head = append(head, series.Name)
	}
	out.WriteString(strings.Join(head, " | ") + "\n")
	for _, label := range labels {
		row := []string{label}
		for _, series := range c.Series {
			cell := ""
			for _, point := range series.Points {
				if point.X == label {
					cell = chartNumber(point.Y)
					if c.Unit != "" {
						cell += " " + c.Unit
					}
				}
			}
			row = append(row, cell)
		}
		out.WriteString(strings.Join(row, " | ") + "\n")
	}
	return strings.TrimRight(out.String(), "\n")
}

// chartView is the view frame, paired with the step `mcp__treehouse__show_chart`.
func chartView(input json.RawMessage) viewFrame {
	return viewFrame{Server: chartServer, Tool: chartTool, ResourceURI: chartResourceURI, HTML: chartHTML, ToolInput: input}
}

// showChart is judged by the seat's token like media_show. The daemon makes the view
// itself, so no MCP Apps gateway is needed and the view takes no call.
func (d *daemon) showChart(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil || s.kind == kindTerminal {
		return withExit(exitUsage, errors.New("show_chart speaks for a session treehouse launched, and this token names no live one"))
	}
	if message.Chart == nil {
		return withExit(exitUsage, errors.New("chart_show carries a chart"))
	}
	spec := *message.Chart
	if err := spec.validate(); err != nil {
		return err
	}
	if !s.allowShow(time.Now()) {
		return withReason(reasonTooMany, fmt.Errorf("%s showed more than %d things in a minute", s.name, maxShowsPerWindow))
	}
	input, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	text := spec.text()
	result, err := json.Marshal(map[string]any{
		"content":           []map[string]string{{"type": "text", "text": text}},
		"structuredContent": spec,
	})
	if err != nil {
		return err
	}
	live := d.addViewFor(s.name, nil, chartView(input))
	d.updateView(live, result)
	// Kind and size only. A title can say what a seat is working on.
	d.logf("%s showed a %s chart of %d bytes", s.name, spec.Kind, len(input))
	return cl.c.write(frame{Type: "chart_shown", ID: message.ID, Session: s.name, ViewID: live.frame.ID, Text: text})
}

// chartRequest is the one path the MCP tool takes: the spec to the daemon as the seat the
// token names.
func chartRequest(spec chartSpec) (frame, error) {
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if token == "" {
		return frame{}, withExit(exitUsage, fmt.Errorf("show_chart speaks for a session treehouse launched, and %s is not set here", sessionTokenEnv))
	}
	c, err := dialDaemon(false)
	if err != nil {
		return frame{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, chartFeature) {
		return frame{}, errors.New("the running treehouse daemon predates show_chart. It restarts on the upgraded binary after five idle minutes")
	}
	reply, err := c.request(frame{Type: "chart_show", Token: token, Chart: &spec})
	if err != nil {
		if reply.Code != 0 {
			return frame{}, withExit(reply.Code, withReason(reply.Reason, err))
		}
		return frame{}, withReason(reply.Reason, err)
	}
	return reply, nil
}
