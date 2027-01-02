package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/coilyco/agentic-os/aos-cli/mcpscope"
)

// widgetsFeature is how a client knows the daemon holds seat widgets (COI-4938). See
// references/widgets.md in tooling-aterm-client.
const (
	widgetsFeature = "widgets"
	widgetsFile    = "widgets.json"
	widgetsFormat  = "aterm.widgets.v1"
	widgetsMax     = 16
	widgetTick     = 30 * time.Second

	reasonWidgetOwned   = "widget_owned"
	reasonUnknownWidget = "unknown_widget"
	reasonWidgetsFull   = "widgets_full"
	reasonWidgetRefused = "widget_refused"
)

// widgetRecord is one kept widget. Role and Harness are those of the seat that last
// saved it, which is the scope every MCP refresh is held to.
type widgetRecord struct {
	ID         string          `json:"id"`
	Definition json.RawMessage `json:"definition"`
	Data       json.RawMessage `json:"data,omitempty"`
	DataAt     string          `json:"data_at,omitempty"`
	TriedAt    string          `json:"tried_at,omitempty"`
	FailedAt   string          `json:"failed_at,omitempty"`
	Error      string          `json:"error,omitempty"`
	Session    string          `json:"session"`
	Started    time.Time       `json:"started"`
	Role       string          `json:"role,omitempty"`
	Harness    string          `json:"harness,omitempty"`
	// Builtin marks a widget the daemon writes itself, which no seat may change.
	Builtin bool `json:"builtin,omitempty"`

	spec widgetSpec
	// revision changes on each save, so a read begun before one is dropped.
	revision int
	reading  bool
}

// widgetView is one widget as the `widgets` frame and `widget list` carry it.
type widgetView struct {
	ID         string          `json:"id"`
	Definition json.RawMessage `json:"definition"`
	Data       json.RawMessage `json:"data,omitempty"`
	DataAt     string          `json:"data_at,omitempty"`
	FailedAt   string          `json:"failed_at"`
	Error      string          `json:"error"`
	Session    string          `json:"session"`
	SeatEnded  bool            `json:"seat_ended"`
	// Host names the peer whose widget this is, empty for this host's own.
	Host string `json:"host,omitempty"`
	// Builtin is a widget its host writes, so it has no seat to end.
	Builtin bool `json:"builtin,omitempty"`
}

type widgetsRecordFile struct {
	Format  string          `json:"format"`
	Widgets []*widgetRecord `json:"widgets"`
}

// widgetStore holds the widgets and the file they persist in. An empty path keeps them
// in memory. push orders what subscribers hear.
type widgetStore struct {
	mu   sync.Mutex
	push sync.Mutex
	path string
	list []*widgetRecord
	kick chan struct{}
	// web fetches url sources, nil when the host turned them off.
	web *previewer
	// inventory is the mcporter.json that mcp sources read, empty when off.
	inventory string
}

func (w *widgetStore) load(path string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.path, w.list = path, nil
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var file widgetsRecordFile
	if err := json.Unmarshal(raw, &file); err != nil || file.Format != widgetsFormat {
		return fmt.Errorf("%s is not an %s record", path, widgetsFormat)
	}
	for _, each := range file.Widgets {
		definition, spec, err := parseWidgetDefinition(each.Definition)
		if err != nil || each.ID == "" || len(w.list) == widgetsMax {
			continue
		}
		each.Definition, each.spec = definition, spec
		w.list = append(w.list, each)
	}
	return nil
}

// keep writes the list whole. w.mu is held.
func (w *widgetStore) keep() error {
	if w.path == "" {
		return nil
	}
	encoded, err := json.Marshal(widgetsRecordFile{Format: widgetsFormat, Widgets: w.list})
	if err == nil {
		err = os.MkdirAll(filepath.Dir(w.path), 0o700)
	}
	if err == nil {
		err = writeFileAtomic(w.path, encoded, 0o600)
	}
	if err != nil {
		return fmt.Errorf("could not keep the widgets: %w", err)
	}
	return nil
}

// find is the widget of that id. w.mu is held.
func (w *widgetStore) find(id string) int {
	return slices.IndexFunc(w.list, func(each *widgetRecord) bool { return each.ID == id })
}

// scheduled says whether any widget waits on the daemon to read it, which holds an
// idle daemon up.
func (w *widgetStore) scheduled() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.ContainsFunc(w.list, func(each *widgetRecord) bool { return each.Builtin || each.spec.Source.Kind != widgetSourcePush })
}

func (w *widgetStore) wake() {
	select {
	case w.kick <- struct{}{}:
	default:
	}
}

// widgetOwnerLive says whether the seat that last wrote a widget still runs.
func (d *daemon) widgetOwnerLive(record *widgetRecord) bool {
	d.mu.Lock()
	live := d.sessions[record.Session]
	d.mu.Unlock()
	return live != nil && live.started.Equal(record.Started)
}

// widgetViews is the list as a reader gets it, with the peers' widgets a client also
// sees. reads says whether the reader may see one MCP widget's data, nil for a client.
func (d *daemon) widgetViews(reads func(*widgetRecord) bool) []widgetView {
	views := d.ownWidgetViews(reads)
	if reads == nil {
		views = append(views, d.mirroredWidgets()...)
	}
	return views
}

// ownWidgetViews is this host's widgets alone.
func (d *daemon) ownWidgetViews(reads func(*widgetRecord) bool) []widgetView {
	d.widgets.mu.Lock()
	defer d.widgets.mu.Unlock()
	views := []widgetView{}
	for _, each := range d.widgets.list {
		view := widgetView{
			ID: each.ID, Definition: each.Definition, Data: each.Data, DataAt: each.DataAt,
			FailedAt: each.FailedAt, Error: each.Error, Session: each.Session, SeatEnded: !each.Builtin && !d.widgetOwnerLive(each),
			Builtin: each.Builtin,
		}
		if reads != nil && each.spec.Source.Kind == widgetSourceMCP && !reads(each) {
			view.Data = nil
		}
		views = append(views, view)
	}
	return views
}

// pushWidgets tells every subscriber the whole list.
func (d *daemon) pushWidgets() {
	d.widgets.push.Lock()
	defer d.widgets.push.Unlock()
	d.mirrorWidgets(d.ownWidgetViews(nil))
	views := d.widgetViews(nil)
	d.broadcast(frame{Type: "widgets", Widgets: &views})
}

// replayWidgets answers a subscribe, empty list included, so a client that was away
// drops what was removed.
func (d *daemon) replayWidgets(c *conn) error {
	d.widgets.push.Lock()
	defer d.widgets.push.Unlock()
	views := d.widgetViews(nil)
	return c.write(frame{Type: "widgets", Widgets: &views})
}

const widgetsPath = "/widgets"

// serveWidgets is the `widgets` frame for a device with no session socket, such as a
// phone's background refresh. No CORS header, so no other site's page reads it.
func (d *daemon) serveWidgets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	views := d.widgetViews(nil)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(frame{Type: "widgets", Widgets: &views})
}

// endWidgets tells clients that an ending seat's widgets have no owner now.
func (d *daemon) endWidgets(s *ptySession) {
	d.widgets.mu.Lock()
	owned := slices.ContainsFunc(d.widgets.list, func(each *widgetRecord) bool {
		return each.Session == s.name && each.Started.Equal(s.started)
	})
	d.widgets.mu.Unlock()
	if owned {
		d.pushWidgets()
	}
}

// scopeMay is the widget rule on who reaches a server: its x-aos, as aos reads it.
func scopeMay(role, harness string) func(mcporterServer) bool {
	return func(server mcporterServer) bool {
		return mcpscope.ForSeatProfile(server.AOS.SeatProfile, role) && mcpscope.ForHarness(server.AOS.Harnesses, harness)
	}
}

// widgetFrame is widget_save, widget_data, widget_list and widget_remove from a seat,
// which its token names, and widget_remove from a person's client, which has none.
func (d *daemon) widgetFrame(cl *client, message frame) error {
	if message.Type == "widget_remove" && message.Token == "" {
		if err := d.typingRefusal(cl, "a process inside a treehouse session removes a widget with its own token"); err != nil {
			return err
		}
		if err := d.removeWidget(message.WidgetID, nil); err != nil {
			return err
		}
		views := d.widgetViews(nil)
		return cl.c.write(frame{Type: "widgets", ID: message.ID, Widgets: &views})
	}
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, errors.New("treectl widget speaks for a session treehouse launched, and this token names no live one"))
	}
	switch message.Type {
	case "widget_save":
		id, err := d.saveWidget(s, message.WidgetID, message.Definition)
		if err != nil {
			return err
		}
		return cl.c.write(frame{Type: "widget_saved", ID: message.ID, WidgetID: id})
	case "widget_data":
		if err := d.setWidgetData(s, message.WidgetID, message.WidgetData); err != nil {
			return err
		}
		return cl.c.write(frame{Type: "widget_data_set", ID: message.ID, WidgetID: message.WidgetID})
	case "widget_remove":
		if err := d.removeWidget(message.WidgetID, s); err != nil {
			return err
		}
		return cl.c.write(frame{Type: "widget_removed", ID: message.ID, WidgetID: message.WidgetID})
	}
	may := scopeMay(s.role, s.seat)
	views := d.widgetViews(func(record *widgetRecord) bool {
		server, word := loadMCPServer(d.widgets.inventory, record.spec.Source.Server)
		return word == "" && may(server)
	})
	return cl.c.write(frame{Type: "widget_listed", ID: message.ID, Widgets: &views})
}

func (d *daemon) holdsToken(data []byte) bool { return d.leaksToken([]pageFile{{data: data}}) }

func errWidgetToken() error {
	return withReason(reasonWidgetRefused, errors.New("it holds a live session token, which a widget never carries"))
}

// claim is the widget at id when seat s may write it. d.widgets.mu is held.
func (d *daemon) claim(id string, s *ptySession) (*widgetRecord, error) {
	at := d.widgets.find(id)
	if at < 0 {
		return nil, withReason(reasonUnknownWidget, fmt.Errorf("no widget %q", id))
	}
	record := d.widgets.list[at]
	if record.Builtin {
		return nil, withReason(reasonWidgetOwned, errors.New("the daemon keeps this widget"))
	}
	mine := record.Session == s.name && record.Started.Equal(s.started)
	if !mine && d.widgetOwnerLive(record) {
		return nil, withReason(reasonWidgetOwned, fmt.Errorf("%s owns this widget and is live", record.Session))
	}
	return record, nil
}

// saveWidget creates a widget, or replaces one by id. The saver becomes its owner and
// its scope, so no seat points an ended seat's widget at a server it was never given.
func (d *daemon) saveWidget(s *ptySession, id string, raw []byte) (string, error) {
	definition, spec, err := parseWidgetDefinition(raw)
	if err != nil {
		return "", withExit(exitUsage, err)
	}
	if d.holdsToken(definition) {
		return "", errWidgetToken()
	}
	if err := d.widgetSourceGate(spec.Source, s); err != nil {
		return "", err
	}
	d.widgets.mu.Lock()
	var record *widgetRecord
	if id != "" {
		if record, err = d.claim(id, s); err != nil {
			d.widgets.mu.Unlock()
			return "", err
		}
	} else {
		if len(d.widgets.list) >= widgetsMax {
			d.widgets.mu.Unlock()
			return "", withReason(reasonWidgetsFull, fmt.Errorf("this host keeps at most %d widgets, remove one first", widgetsMax))
		}
		record = &widgetRecord{ID: "wg_" + randomID(8)}
		d.widgets.list = append(d.widgets.list, record)
	}
	// Data read from another source says nothing about this one.
	before, _ := json.Marshal(record.spec.Source)
	after, _ := json.Marshal(spec.Source)
	if !bytes.Equal(before, after) {
		record.Data, record.DataAt, record.FailedAt, record.Error = nil, "", "", ""
	}
	record.Definition, record.spec, record.TriedAt = definition, spec, ""
	record.Session, record.Started, record.Role, record.Harness = s.name, s.started, s.role, s.seat
	record.revision++
	id, err = record.ID, d.widgets.keep()
	d.widgets.mu.Unlock()
	if err != nil {
		return "", err
	}
	if spec.Source.Kind == widgetSourceMCP {
		d.logf("widget %s saved by %s reads %s/%s", id, s.name, spec.Source.Server, spec.Source.Tool)
	}
	d.pushWidgets()
	d.widgets.wake()
	return id, nil
}

// widgetSourceGate refuses at save what every refresh would refuse.
func (d *daemon) widgetSourceGate(source widgetSource, s *ptySession) error {
	switch source.Kind {
	case widgetSourceURL:
		if d.widgets.web == nil {
			return withReason(reasonWidgetRefused, errors.New("this host has url widgets turned off"))
		}
		if _, word := checkWidgetURL(d.widgets.web, source.URL); word != "" {
			return withReason(reasonWidgetRefused, errors.New("a widget url is https on port 443, with no name or password"))
		}
	case widgetSourceMCP:
		read := mcpRead{Server: source.Server, Tool: source.Tool}
		_, word := runMCPRead(context.Background(), d.widgets.inventory, read, scopeMay(s.role, s.seat), false)
		switch word {
		case "":
		case widgetErrorOff:
			return withReason(reasonWidgetRefused, errors.New("this host has mcp widgets turned off"))
		case widgetErrorNotAllowed:
			return withReason(widgetErrorNotAllowed, fmt.Errorf("%s/%s must be a read-only tool on an mcp-beaver HTTP server your role has", source.Server, source.Tool))
		default:
			return withReason(reasonWidgetRefused, fmt.Errorf("could not check %s/%s: the server did not answer, or needs a header from the environment", source.Server, source.Tool))
		}
	}
	return nil
}

func (d *daemon) setWidgetData(s *ptySession, id string, raw []byte) error {
	_, data, err := canonicalObject(raw, widgetDataMax)
	if err != nil {
		return withExit(exitUsage, fmt.Errorf("widget data: %w", err))
	}
	if d.holdsToken(data) {
		return errWidgetToken()
	}
	d.widgets.mu.Lock()
	record, err := d.claim(id, s)
	if err == nil && record.spec.Source.Kind != widgetSourcePush {
		err = withReason(reasonWidgetRefused, errors.New("only a push widget takes data from a seat, the daemon reads this one"))
	}
	if err != nil {
		d.widgets.mu.Unlock()
		return err
	}
	record.Data, record.DataAt, record.FailedAt, record.Error = data, pageStamp(time.Now()), "", ""
	record.Session, record.Started, record.Role, record.Harness = s.name, s.started, s.role, s.seat
	err = d.widgets.keep()
	d.widgets.mu.Unlock()
	if err != nil {
		return err
	}
	d.pushWidgets()
	return nil
}

// removeWidget drops a widget, for seat s when it may, or for a person when s is nil.
func (d *daemon) removeWidget(id string, s *ptySession) error {
	d.widgets.mu.Lock()
	at := d.widgets.find(id)
	var err error
	switch {
	case at < 0 && s == nil && d.removeMirroredWidget(id):
		d.widgets.mu.Unlock()
		d.pushWidgets()
		return nil
	case at < 0:
		err = withReason(reasonUnknownWidget, fmt.Errorf("no widget %q", id))
	case d.widgets.list[at].Builtin:
		err = withReason(reasonWidgetOwned, errors.New("the daemon keeps this widget, and --claude-usage=false turns it off"))
	case s != nil:
		_, err = d.claim(id, s)
	}
	if err == nil {
		d.widgets.list = slices.Delete(d.widgets.list, at, at+1)
		err = d.widgets.keep()
	}
	d.widgets.mu.Unlock()
	if err != nil {
		return err
	}
	d.pushWidgets()
	return nil
}

// widgetJob is one read the daemon owes, copied out so no lock is held while it runs.
type widgetJob struct {
	id       string
	revision int
	source   widgetSource
	role     string
	harness  string
}

// dueWidgets marks and returns what needs a read at now.
func (d *daemon) dueWidgets(now time.Time) []widgetJob {
	d.widgets.mu.Lock()
	defer d.widgets.mu.Unlock()
	var jobs []widgetJob
	for _, each := range d.widgets.list {
		if each.spec.Source.Kind == widgetSourcePush || each.reading {
			continue
		}
		if tried, err := time.Parse(time.RFC3339Nano, each.TriedAt); err == nil && now.Sub(tried) < each.spec.Every {
			continue
		}
		each.reading = true
		jobs = append(jobs, widgetJob{id: each.ID, revision: each.revision, source: each.spec.Source, role: each.Role, harness: each.Harness})
	}
	return jobs
}

// readWidget runs one job and keeps what it read, or keeps the last good data and says
// when and why it could not.
func (d *daemon) readWidget(ctx context.Context, job widgetJob) {
	var data json.RawMessage
	var word string
	switch job.source.Kind {
	case widgetSourceURL:
		data, word = fetchWidgetURL(ctx, d.widgets.web, job.source.URL)
	case widgetSourceMCP:
		read := mcpRead{Server: job.source.Server, Tool: job.source.Tool, Arguments: job.source.Arguments}
		data, word = runMCPRead(ctx, d.widgets.inventory, read, scopeMay(job.role, job.harness), true)
		outcome := word
		if outcome == "" {
			outcome = "ok"
		}
		d.logf("widget %s read %s/%s: %s", job.id, job.source.Server, job.source.Tool, outcome)
	}
	if word == "" && d.holdsToken(data) {
		data, word = nil, widgetErrorRefused
	}
	d.widgets.mu.Lock()
	at := d.widgets.find(job.id)
	if at < 0 {
		d.widgets.mu.Unlock()
		return
	}
	record := d.widgets.list[at]
	record.reading = false
	if record.revision != job.revision {
		d.widgets.mu.Unlock()
		d.widgets.wake()
		return
	}
	now := pageStamp(time.Now())
	record.TriedAt, record.Error = now, word
	if word == "" {
		record.Data, record.DataAt, record.FailedAt = data, now, ""
	} else {
		record.FailedAt = now
	}
	err := d.widgets.keep()
	d.widgets.mu.Unlock()
	if err != nil {
		d.logf("%v", err)
	}
	d.pushWidgets()
}

// watchWidgets reads what is due, on a tick and on a save.
func (d *daemon) watchWidgets(done <-chan struct{}, every time.Duration) {
	defer d.guard("widgets")
	tick := time.NewTicker(every)
	defer tick.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for {
		for _, job := range d.dueWidgets(time.Now()) {
			go d.readWidget(ctx, job)
		}
		select {
		case <-done:
			return
		case <-tick.C:
		case <-d.widgets.kick:
		}
	}
}
