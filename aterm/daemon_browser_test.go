package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var fakeJPEG = []byte{0xff, 0xd8, 0xff, 0xe0, 'f', 'a', 'k', 'e'}

// fakeBrowser answers the CDP commands a page session needs and records what
// reached it, so the daemon's frames are judged without a real Chromium.
type fakeBrowser struct {
	t         *testing.T
	out       io.Writer
	outMu     sync.Mutex
	mu        sync.Mutex
	calls     []cdpMessage
	exited    chan struct{}
	once      sync.Once
	queue     chan []byte
	pageTitle string // what Target.getTargetInfo reports, guarded by mu
	// silent leaves a started screencast without frames, as a page that never repaints does.
	silent bool
	// hung leaves Runtime.evaluate unanswered, as a frozen renderer does.
	hung atomic.Bool
}

func newFakeBrowser(t *testing.T) (*browserLink, *fakeBrowser) {
	t.Helper()
	toBrowserR, toBrowserW := io.Pipe()
	fromBrowserR, fromBrowserW := io.Pipe()
	fake := &fakeBrowser{t: t, out: fromBrowserW, exited: make(chan struct{}), queue: make(chan []byte, 4096)}
	// An OS pipe buffers, and an io.Pipe does not, so replies queue here or the fake
	// and the daemon's read loop can each wait on the other's write.
	go func() {
		for {
			select {
			case message := <-fake.queue:
				if _, err := fromBrowserW.Write(message); err != nil {
					return
				}
			case <-fake.exited:
				return
			}
		}
	}()
	go func() {
		reader := bufio.NewReader(toBrowserR)
		for {
			line, err := reader.ReadBytes(0)
			if err != nil {
				return
			}
			var request cdpMessage
			if json.Unmarshal(line[:len(line)-1], &request) != nil {
				continue
			}
			fake.mu.Lock()
			fake.calls = append(fake.calls, request)
			fake.mu.Unlock()
			fake.answer(request)
		}
	}()
	link := &browserLink{r: fromBrowserR, w: toBrowserW, exited: fake.exited, stop: fake.exit}
	t.Cleanup(fake.exit)
	return link, fake
}

func (f *fakeBrowser) exit() {
	f.once.Do(func() { close(f.exited) })
}

func (f *fakeBrowser) send(message any) {
	encoded, _ := json.Marshal(message)
	f.outMu.Lock()
	defer f.outMu.Unlock()
	select {
	case f.queue <- append(encoded, 0):
	case <-f.exited:
	}
}

func (f *fakeBrowser) event(sessionID, method string, params any) {
	f.send(map[string]any{"method": method, "params": params, "sessionId": sessionID})
}

func (f *fakeBrowser) answer(request cdpMessage) {
	if request.Method == "Runtime.evaluate" && f.hung.Load() {
		return
	}
	result := map[string]any{}
	switch request.Method {
	case "Target.getTargets":
		result = map[string]any{"targetInfos": []targetInfo{{TargetID: "T1", Type: "page", URL: "about:blank", Title: "blank"}}}
	case "Target.attachToTarget":
		var params struct{ TargetID string }
		_ = json.Unmarshal(request.Params, &params)
		result = map[string]any{"sessionId": "PAGE"}
		if params.TargetID != "T1" {
			result = map[string]any{"sessionId": "PAGE-" + params.TargetID}
		}
	case "Target.getTargetInfo":
		f.mu.Lock()
		title := f.pageTitle
		f.mu.Unlock()
		if title != "" {
			result = map[string]any{"targetInfo": targetInfo{TargetID: "T1", Type: "page", URL: "about:blank", Title: title}}
		}
	case "Target.closeTarget":
		var params struct{ TargetID string }
		_ = json.Unmarshal(request.Params, &params)
		// Chromium reports the page gone before it answers, the order that races closePage.
		f.closePage(params.TargetID)
		result = map[string]any{"success": true}
	case "Page.captureScreenshot":
		result = map[string]any{"data": fakeJPEG}
	case "Page.getLayoutMetrics":
		result = map[string]any{"cssLayoutViewport": map[string]any{"clientWidth": 1280, "clientHeight": 800}}
	case "Page.navigate":
		var params struct{ URL string }
		_ = json.Unmarshal(request.Params, &params)
		defer f.event("", "Target.targetInfoChanged", map[string]any{"targetInfo": targetInfo{TargetID: "T1", Type: "page", URL: params.URL, Title: "Loaded"}})
	}
	f.send(map[string]any{"id": request.ID, "result": result})
	if request.Method == "Page.startScreencast" && !f.silent {
		f.frame(1)
	}
}

func (f *fakeBrowser) frame(ack int64) { f.frameOn("PAGE", ack) }

func (f *fakeBrowser) frameOn(session string, ack int64) {
	f.event(session, "Page.screencastFrame", map[string]any{
		"data":      fakeJPEG,
		"metadata":  map[string]any{"offsetTop": 0, "pageScaleFactor": 1, "deviceWidth": 1280, "deviceHeight": 800, "scrollOffsetX": 0, "scrollOffsetY": 0, "timestamp": 1.5},
		"sessionId": ack,
	})
}

func (f *fakeBrowser) called(method string) []cdpMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	var matched []cdpMessage
	for _, call := range f.calls {
		if call.Method == method {
			matched = append(matched, call)
		}
	}
	return matched
}

func (f *fakeBrowser) waitFor(method string, count int) []cdpMessage {
	f.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if calls := f.called(method); len(calls) >= count {
			return calls
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatalf("the browser never received %d %s, got %d", count, method, len(f.called(method)))
	return nil
}

// untilFrame reads until a frame the test accepts, failing on any refusal.
func (c wsClient) untilFrame(label string, accept func(frame) bool) frame {
	c.t.Helper()
	for {
		message := c.nextAny()
		if accept(message) {
			return message
		}
		if message.Type == "error" {
			c.t.Fatalf("waiting for %s, got a refusal: %+v", label, message)
		}
	}
}

func (c wsClient) untilState(state string, accept func(frame) bool) frame {
	c.t.Helper()
	return c.untilFrame("browser_state "+state, func(m frame) bool {
		return m.Type == "browser_state" && m.State == state && (accept == nil || accept(m))
	})
}

func (c wsClient) refusal(id string) frame {
	c.t.Helper()
	for {
		message := c.nextAny()
		if message.Type == "error" && message.ID == id {
			return message
		}
	}
}

// browserDaemon is a websocket daemon with one session and a fake browser behind it.
func browserDaemon(t *testing.T) (*daemon, string, *fakeBrowser) {
	t.Helper()
	d, address := wsDaemon(t)
	wsSession(t, d, false)
	d.peerLookup = func(net.Addr, net.Addr) ([]int, error) { return []int{os.Getpid()}, nil }
	link, fake := newFakeBrowser(t)
	d.browserLaunch = func(string) (*browserLink, error) { return link, nil }
	return d, address, fake
}

func TestBrowserWatchStartsTheBrowserAndStreamsFrames(t *testing.T) {
	d, address, fake := browserDaemon(t)
	// Watchers keep only the newest state, so a quick launch can replace "none" unread.
	noneRead, launch := make(chan struct{}), d.browserLaunch
	d.browserLaunch = func(seat string) (*browserLink, error) { <-noneRead; return launch(seat) }
	client, welcome := dialLoopbackClient(t, address)
	if !slices.Contains(welcome.Features, browserFeature) {
		t.Fatalf("welcome should carry %s: %v", browserFeature, welcome.Features)
	}
	client.send(frame{Type: "browser_watch", ID: "w1", Session: "scientist-evie", Width: 390, Height: 600})
	first := client.untilState("none", nil)
	if first.ID != "w1" || first.Client == "" {
		t.Fatalf("the first state should answer the request and name the client: %+v", first)
	}
	close(noneRead)
	live := client.untilState("live", nil)
	if live.Driver != "agent" || live.URL != "about:blank" || live.Client != first.Client {
		t.Fatalf("a fresh browser is the agent's: %+v", live)
	}
	shot := client.untilFrame("browser_frame", func(m frame) bool { return m.Type == "browser_frame" })
	if !bytes.Equal(shot.Data, fakeJPEG) || shot.Seq != 1 || shot.Session != "scientist-evie" {
		t.Fatalf("frame = %+v", shot)
	}
	if !strings.Contains(string(shot.Metadata), `"device_width":1280`) || !strings.Contains(string(shot.Metadata), `"offset_top":0`) {
		t.Fatalf("metadata should be snake_case: %s", shot.Metadata)
	}
	fake.waitFor("Page.screencastFrameAck", 1)
	cast := fake.waitFor("Page.startScreencast", 1)[0]
	if !strings.Contains(string(cast.Params), `"maxWidth":390`) || !strings.Contains(string(cast.Params), `"maxHeight":600`) {
		t.Fatalf("the pane size should bound the screencast: %s", cast.Params)
	}
}

func TestBrowserStateCarriesTheProfileNoteOfTheLaunch(t *testing.T) {
	d, address, _ := browserDaemon(t)
	link, _ := newFakeBrowser(t)
	link.note = "The eng-platform role's Playwright profile, so its logins are here."
	d.browserLaunch = func(string) (*browserLink, error) { return link, nil }
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	if live := client.untilState("live", nil); live.Reason != link.note {
		t.Fatalf("reason = %q, want the launch's note", live.Reason)
	}
}

func TestBrowserTakeThenNavigateChangesThePageAndWatchersSeeIt(t *testing.T) {
	_, address, fake := browserDaemon(t)
	person, _ := dialLoopbackClient(t, address)
	watcher, _ := dialLoopbackClient(t, address)
	person.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	watcher.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	live := person.untilState("live", nil)
	watcher.untilState("live", nil)

	person.send(frame{Type: "browser_navigate", ID: "n0", Session: "scientist-evie", URL: "https://example.com/"})
	if refused := person.refusal("n0"); refused.Reason != reasonNotDriver {
		t.Fatalf("navigating before taking control must be refused as %s: %+v", reasonNotDriver, refused)
	}
	person.send(frame{Type: "browser_input", ID: "i0", Session: "scientist-evie", Kind: "key", Params: json.RawMessage(`{"type":"keyDown","key":"a"}`)})
	if refused := person.refusal("i0"); refused.Reason != reasonNotDriver {
		t.Fatalf("input before taking control must be refused: %+v", refused)
	}

	person.send(frame{Type: "browser_control", Session: "scientist-evie", Take: true})
	taken := watcher.untilState("live", func(m frame) bool { return m.Driver == "person" })
	if taken.Holder == "" || taken.Holder == taken.Client || taken.Holder != live.Client {
		t.Fatalf("the holder is the person's client, not the watcher's: %+v", taken)
	}
	person.send(frame{Type: "browser_navigate", Session: "scientist-evie", URL: "https://example.com/"})
	moved := watcher.untilState("live", func(m frame) bool { return m.URL == "https://example.com/" })
	if moved.Title != "Loaded" {
		t.Fatalf("the watcher should see the new page: %+v", moved)
	}
	if calls := fake.waitFor("Page.navigate", 1); !strings.Contains(string(calls[0].Params), "https://example.com/") || calls[0].SessionID != "PAGE" {
		t.Fatalf("navigate reached the page wrongly: %+v", calls[0])
	}

	person.send(frame{Type: "browser_input", Session: "scientist-evie", Kind: "mouse", Params: json.RawMessage(`{"type":"mousePressed","x":10,"y":20,"button":"left","clickCount":1}`)})
	person.send(frame{Type: "browser_input", Session: "scientist-evie", Kind: "text", Params: json.RawMessage(`{"text":"hello"}`)})
	if mouse := fake.waitFor("Input.dispatchMouseEvent", 1)[0]; !strings.Contains(string(mouse.Params), `"x":10`) {
		t.Fatalf("mouse params should pass through: %s", mouse.Params)
	}
	fake.waitFor("Input.insertText", 1)

	person.send(frame{Type: "browser_navigate", ID: "n1", Session: "scientist-evie", URL: "file:///etc/passwd"})
	if refused := person.refusal("n1"); !strings.Contains(refused.Error, "http or https") {
		t.Fatalf("a file: address must be refused: %+v", refused)
	}
	person.send(frame{Type: "browser_input", ID: "i1", Session: "scientist-evie", Kind: "keys", Params: json.RawMessage(`{}`)})
	if refused := person.refusal("i1"); !strings.Contains(refused.Error, "kind") {
		t.Fatalf("an unknown input kind must be refused: %+v", refused)
	}
}

func TestBrowserControlRefusesASecondScreenUnlessForced(t *testing.T) {
	_, address, _ := browserDaemon(t)
	first, _ := dialLoopbackClient(t, address)
	second, _ := dialLoopbackClient(t, address)
	first.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	second.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	first.untilState("live", nil)
	second.untilState("live", nil)
	first.send(frame{Type: "browser_control", Session: "scientist-evie", Take: true})
	second.untilState("live", func(m frame) bool { return m.Driver == "person" })

	second.send(frame{Type: "browser_control", ID: "c2", Session: "scientist-evie", Take: true})
	if refused := second.refusal("c2"); refused.Reason != reasonBrowserHeld {
		t.Fatalf("a take while another screen holds must be refused as %s: %+v", reasonBrowserHeld, refused)
	}
	second.send(frame{Type: "browser_control", Session: "scientist-evie", Take: true, Force: true})
	forced := second.untilState("live", func(m frame) bool { return m.Holder == m.Client })
	if forced.Driver != "person" {
		t.Fatalf("force should move control: %+v", forced)
	}
	first.send(frame{Type: "browser_input", ID: "i", Session: "scientist-evie", Kind: "text", Params: json.RawMessage(`{"text":"x"}`)})
	if refused := first.refusal("i"); refused.Reason != reasonNotDriver {
		t.Fatalf("the screen that lost control must not type: %+v", refused)
	}
	first.send(frame{Type: "browser_control", ID: "h", Session: "scientist-evie", Take: false})
	if refused := first.refusal("h"); refused.Reason != reasonBrowserHeld {
		t.Fatalf("only the holder hands control back: %+v", refused)
	}
}

func TestBrowserHoldingScreenLeavingHandsControlBack(t *testing.T) {
	_, address, _ := browserDaemon(t)
	leaver, _ := dialLoopbackClient(t, address)
	stayer, _ := dialLoopbackClient(t, address)
	leaver.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	stayer.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	leaver.untilState("live", nil)
	stayer.untilState("live", nil)
	leaver.send(frame{Type: "browser_control", Session: "scientist-evie", Take: true})
	stayer.untilState("live", func(m frame) bool { return m.Driver == "person" })
	_ = leaver.ws.CloseNow()
	back := stayer.untilState("live", func(m frame) bool { return m.Driver == "agent" })
	if back.Holder != "" {
		t.Fatalf("nobody holds a browser whose holder left: %+v", back)
	}
}

func TestBrowserControlIsRefusedToAProcessInsideASession(t *testing.T) {
	d, address, _ := browserDaemon(t)
	wsSession2 := d.session("scientist-evie")
	d.processes = func() ([]processEntry, error) {
		return []processEntry{{PID: wsSession2.pid, PPID: 1}, {PID: os.Getpid(), PPID: wsSession2.pid}}, nil
	}
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	client.untilState("live", nil)
	client.send(frame{Type: "browser_control", ID: "c", Session: "scientist-evie", Take: true})
	if refused := client.refusal("c"); refused.Reason != reasonSessionDescendant {
		t.Fatalf("an agent's browser may watch but not take: %+v", refused)
	}
}

func TestBrowserDrivingNeedsAWatchFirst(t *testing.T) {
	_, address, _ := browserDaemon(t)
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_control", ID: "c", Session: "scientist-evie", Take: true})
	if refused := client.refusal("c"); refused.Reason != reasonNotWatching {
		t.Fatalf("control without a watch must be refused: %+v", refused)
	}
	client.send(frame{Type: "browser_watch", ID: "w", Session: "no-such-session"})
	if refused := client.refusal("w"); !strings.Contains(refused.Error, "no live session") {
		t.Fatalf("watching a session that does not exist: %+v", refused)
	}
}

func TestBrowserStartFailureIsStateNoneWithAReason(t *testing.T) {
	d, address := wsDaemon(t)
	wsSession(t, d, false)
	d.browserLaunch = func(string) (*browserLink, error) { return nil, io.ErrClosedPipe }
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	failed := client.untilState("none", func(m frame) bool { return strings.Contains(m.Reason, "did not start") })
	if failed.URL != "" {
		t.Fatalf("no browser, no page: %+v", failed)
	}
}

func TestBrowserEndsWithItsSessionAndWithTheProcess(t *testing.T) {
	d, address, fake := browserDaemon(t)
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	client.untilState("live", nil)
	fake.exit()
	closed := client.untilState("closed", nil)
	if closed.Driver != "agent" || !strings.Contains(closed.Reason, "exited") {
		t.Fatalf("a dead process closes the browser: %+v", closed)
	}
	d.browsers.end("scientist-evie")
	if d.browsers.existing("scientist-evie") != nil {
		t.Fatal("an ended session keeps no browser")
	}
}

func TestWatcherKeepsOnlyTheNewestFrame(t *testing.T) {
	w := newWatcher(&conn{}, "screen")
	for seq := int64(1); seq <= 500; seq++ {
		w.post(nil, &frame{Type: "browser_frame", Seq: seq})
	}
	w.post(&frame{Type: "browser_state", State: "live"}, nil)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.shot.Seq != 500 || w.state.State != "live" {
		t.Fatalf("a slow client should miss frames, not queue them: shot %+v state %+v", w.shot, w.state)
	}
}

func TestCDPClientMatchesRepliesAndFailsPendingCallsWhenTheStreamEnds(t *testing.T) {
	toR, toW := io.Pipe()
	fromR, fromW := io.Pipe()
	events := make(chan string, 4)
	client := newCDPClient(fromR, toW, func(session, method string, _ json.RawMessage) { events <- session + ":" + method })
	go func() {
		reader := bufio.NewReader(toR)
		line, _ := reader.ReadBytes(0)
		var request cdpMessage
		_ = json.Unmarshal(line[:len(line)-1], &request)
		_, _ = fromW.Write(append([]byte(`{"method":"Page.loadEventFired","sessionId":"S"}`), 0))
		_, _ = fromW.Write(append([]byte(`{"id":`+string(rune('0'+request.ID))+`,"result":{"ok":true}}`), 0))
		// The browser reads on, so a later call's write returns and it waits for a reply.
		_, _ = io.Copy(io.Discard, toR)
	}()
	result, err := client.call(context.Background(), "S", "Page.enable", nil)
	if err != nil || !strings.Contains(string(result), "ok") {
		t.Fatalf("call = %s, %v", result, err)
	}
	if got := <-events; got != "S:Page.loadEventFired" {
		t.Fatalf("event = %q", got)
	}
	pending := make(chan error, 1)
	go func() {
		_, err := client.call(context.Background(), "", "Never.answered", nil)
		pending <- err
	}()
	time.Sleep(50 * time.Millisecond)
	_ = fromW.Close()
	select {
	case err := <-pending:
		if err == nil {
			t.Fatal("a call pending when the stream ends must fail")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a call pending when the stream ends never returned")
	}
}

// A real Chromium over the pipe, skipped where this host has none.
func TestRealChromiumStreamsAScreencastFrame(t *testing.T) {
	if chromiumPath() == "" {
		t.Skip("no Chromium or Chrome on this host")
	}
	dir := testHoldDir(t)
	link, err := launchChromium(dir, "probe", browserProfile{})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	t.Cleanup(link.stop)
	frames := make(chan []byte, 1)
	var page string
	var pageMu sync.Mutex
	var cdp *cdpClient
	cdp = newCDPClient(link.r, link.w, func(session, method string, params json.RawMessage) {
		if method != "Page.screencastFrame" {
			return
		}
		var shot struct {
			Data      []byte `json:"data"`
			SessionID int64  `json:"sessionId"`
		}
		_ = json.Unmarshal(params, &shot)
		pageMu.Lock()
		current := page
		pageMu.Unlock()
		cdp.notify(current, "Page.screencastFrameAck", map[string]any{"sessionId": shot.SessionID})
		select {
		case frames <- shot.Data:
		default:
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, attached, err := attachPage(ctx, cdp)
	if err != nil {
		t.Fatalf("attach: %v", err)
	}
	pageMu.Lock()
	page = attached
	pageMu.Unlock()
	if _, err := cdp.call(ctx, attached, "Page.startScreencast", map[string]any{"format": "jpeg", "quality": 60}); err != nil {
		t.Fatalf("screencast: %v", err)
	}
	// Navigating while casting swaps the renderer, which the stream has to survive.
	if _, err := cdp.call(ctx, attached, "Page.navigate", map[string]any{"url": "data:text/html,<h1>aterm</h1>"}); err != nil {
		t.Fatalf("navigate: %v", err)
	}
	select {
	case data := <-frames:
		if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
			t.Fatalf("not a JPEG: % x", data[:min(8, len(data))])
		}
	case <-ctx.Done():
		t.Fatal("no screencast frame from a real Chromium")
	}
}

func TestBrowserReplaysTheNewestFrameToAScreenThatStartsWatchingLate(t *testing.T) {
	_, address, _ := browserDaemon(t)
	early, _ := dialLoopbackClient(t, address)
	early.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	early.untilFrame("browser_frame", func(m frame) bool { return m.Type == "browser_frame" })
	late, _ := dialLoopbackClient(t, address)
	late.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	shot := late.untilFrame("replayed browser_frame", func(m frame) bool { return m.Type == "browser_frame" })
	if !bytes.Equal(shot.Data, fakeJPEG) || shot.Seq != 1 {
		t.Fatalf("a page that is not repainting still shows a late screen its last frame: %+v", shot)
	}
}

func TestBrowserSeedsOneScreenshotWhenTheScreencastStaysSilent(t *testing.T) {
	d, address, fake := browserDaemon(t)
	fake.silent = true
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	shot := client.untilFrame("seeded browser_frame", func(m frame) bool { return m.Type == "browser_frame" })
	if shot.Seq != 1 || !bytes.Equal(shot.Data, fakeJPEG) || !strings.Contains(string(shot.Metadata), `"device_width":1280`) {
		t.Fatalf("a silent cast should be seeded from a screenshot: %+v %s", shot, shot.Metadata)
	}
	if d.browsers.existing("scientist-evie").seq != 1 {
		t.Fatal("one seed, not a stream of them")
	}
}

func TestBrowserControlFromATailnetDeviceNeedsItsPasskey(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	c := &conn{}
	cl := &client{c: c, peerStanding: peerStanding{web: true, remote: true}}
	sb := d.browsers.sharedFor(d, "scientist-evie")
	sb.state = "live"
	sb.watchers[c] = newWatcher(c, d.browsers.clientName(c))
	err := d.browserControl(cl, frame{Type: "browser_control", Session: "scientist-evie", Take: true})
	if reasonFor(err) != reasonPasskeyRequired || sb.driver != "agent" {
		t.Fatalf("a device with no assertion must not take the browser: %v, driver %s", err, sb.driver)
	}
	cl.asserted = true
	if err := d.browserControl(cl, frame{Type: "browser_control", Session: "scientist-evie", Take: true}); err != nil || sb.driver != "person" {
		t.Fatalf("an asserted device may take it: %v, driver %s", err, sb.driver)
	}
}

func (f *fakeBrowser) openPage(id, address, title string) {
	f.event("", "Target.targetCreated", map[string]any{"targetInfo": targetInfo{TargetID: id, Type: "page", URL: address, Title: title}})
}

func (f *fakeBrowser) closePage(id string) {
	f.event("", "Target.targetDestroyed", map[string]any{"targetId": id})
}

func TestBrowserFollowsAPageOpenedInANewTabAndBackWhenItCloses(t *testing.T) {
	d, address, fake := browserDaemon(t)
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	first := client.untilState("live", nil)
	if first.Tab != 1 || first.Tabs != 1 {
		t.Fatalf("one page open is tab 1 of 1: %+v", first)
	}
	fake.waitFor("Page.startScreencast", 1)

	fake.openPage("T2", "https://popup.example/", "Popup")
	moved := client.untilState("live", func(m frame) bool { return m.Tab == 2 })
	if moved.Tabs != 2 || moved.URL != "https://popup.example/" || moved.Title != "Popup" {
		t.Fatalf("the pane should show the page window.open made: %+v", moved)
	}
	casts := fake.waitFor("Page.startScreencast", 2)
	if casts[1].SessionID != "PAGE-T2" {
		t.Fatalf("the screencast should move to the new page, got session %q", casts[1].SessionID)
	}
	// startScreencast stops before it starts, so the old page's second stop is the hand-off.
	stops := 0
	for _, call := range fake.waitFor("Page.stopScreencast", 3) {
		if call.SessionID == "PAGE" {
			stops++
		}
	}
	if stops != 2 {
		t.Fatalf("the old page's screencast should be stopped once more, got %d stops on it", stops)
	}
	sb := d.browsers.existing("scientist-evie")
	if !sb.daemonSession("PAGE") || !sb.daemonSession("PAGE-T2") || sb.daemonSession("agent-made") || sb.daemonSession("") {
		t.Fatal("every session the daemon attached to a page is the daemon's, and no other is")
	}
	fake.frameOn("PAGE", 7)
	fake.frameOn("PAGE-T2", 8)
	shot := client.untilFrame("a frame from the new page", func(m frame) bool { return m.Type == "browser_frame" })
	if shot.Seq == 0 {
		t.Fatalf("frame = %+v", shot)
	}

	fake.closePage("T2")
	back := client.untilState("live", func(m frame) bool { return m.Tab == 1 })
	if back.Tabs != 1 || back.URL != "about:blank" {
		t.Fatalf("closing the followed page should return to the one left, not close the browser: %+v", back)
	}
	fake.closePage("T1")
	closed := client.untilState("closed", nil)
	if !strings.Contains(closed.Reason, "page closed") {
		t.Fatalf("closing the last page closes the browser: %+v", closed)
	}
}

func TestBrowserCountsAPageClosedInTheBackground(t *testing.T) {
	_, address, fake := browserDaemon(t)
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	client.untilState("live", nil)
	fake.openPage("T2", "https://two.example/", "Two")
	client.untilState("live", func(m frame) bool { return m.Tab == 2 })
	fake.openPage("T3", "https://three.example/", "Three")
	client.untilState("live", func(m frame) bool { return m.Tab == 3 })
	fake.closePage("T2")
	left := client.untilState("live", func(m frame) bool { return m.Tabs == 2 })
	if left.Tab != 2 || left.URL != "https://three.example/" {
		t.Fatalf("a background page closing leaves the followed page and renumbers it: %+v", left)
	}
}

// A real Chromium: a page window.open makes is the one the pane shows.
func TestRealChromiumWindowOpenIsWhatThePaneShows(t *testing.T) {
	if chromiumPath() == "" {
		t.Skip("no Chromium or Chrome on this host")
	}
	d, address := wsDaemon(t)
	wsSession(t, d, false)
	hold := testHoldDir(t)
	d.browserLaunch = func(session string) (*browserLink, error) {
		return launchChromium(hold, session, browserProfile{})
	}
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	client.untilState("live", nil)
	sb := d.browsers.existing("scientist-evie")
	sb.mu.Lock()
	cdp, page := sb.cdp, sb.page
	sb.mu.Unlock()
	t.Cleanup(func() { d.browsers.end("scientist-evie") })

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	open := map[string]any{"expression": `window.open("about:blank#popup")`, "userGesture": true}
	if _, err := cdp.call(ctx, page, "Runtime.evaluate", open); err != nil {
		t.Fatalf("window.open: %v", err)
	}
	moved := client.untilState("live", func(m frame) bool { return m.Tab == 2 && strings.HasSuffix(m.URL, "#popup") })
	if moved.Tabs != 2 {
		t.Fatalf("two pages are open: %+v", moved)
	}
}

func TestBrowserTitleOnlyChangeReachesWatchersWithoutATargetInfoEvent(t *testing.T) {
	_, address, fake := browserDaemon(t)
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	client.untilState("live", func(m frame) bool { return m.Title == "blank" })
	fake.mu.Lock()
	fake.pageTitle = "clicked"
	fake.mu.Unlock()
	client.untilState("live", func(m frame) bool { return m.Title == "clicked" && m.URL == "about:blank" })
}

func TestBrowserCloseEndsTheFollowedPageThenTheBrowser(t *testing.T) {
	d, address, fake := browserDaemon(t)
	launches := 0
	launch := d.browserLaunch
	d.browserLaunch = func(session string) (*browserLink, error) {
		launches++
		return launch(session)
	}
	client, welcome := dialLoopbackClient(t, address)
	if !slices.Contains(welcome.Features, browserCloseFeature) {
		t.Fatalf("welcome should carry %s: %v", browserCloseFeature, welcome.Features)
	}
	client.send(frame{Type: "browser_close", ID: "x0", Session: "scientist-evie"})
	if refused := client.refusal("x0"); refused.Reason != reasonNoBrowser {
		t.Fatalf("a seat with no page has nothing to close: %+v", refused)
	}
	client.send(frame{Type: "browser_close", ID: "x1", Session: "no-such-session"})
	if refused := client.refusal("x1"); !strings.Contains(refused.Error, "no live session") {
		t.Fatalf("an unknown seat is refused: %+v", refused)
	}

	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	client.untilState("live", nil)
	fake.openPage("T2", "https://two.example/", "Two")
	client.untilState("live", func(m frame) bool { return m.Tab == 2 })

	// No control taken: any screen that may type may close the page.
	client.send(frame{Type: "browser_close", Session: "scientist-evie"})
	back := client.untilState("live", func(m frame) bool { return m.Tabs == 1 })
	if back.Tab != 1 || back.URL != "about:blank" {
		t.Fatalf("closing the followed page with another open follows that one: %+v", back)
	}
	if closes := fake.waitFor("Target.closeTarget", 1); !strings.Contains(string(closes[0].Params), `"targetId":"T2"`) || closes[0].SessionID != "" {
		t.Fatalf("the followed target should be closed at browser level: %+v", closes[0])
	}

	client.send(frame{Type: "browser_close", Session: "scientist-evie"})
	ended := client.untilState("none", nil)
	if ended.Reason != closedByPersonReason || ended.URL != "" {
		t.Fatalf("closing the last page ends the browser as none: %+v", ended)
	}
	if closes := fake.waitFor("Target.closeTarget", 2); !strings.Contains(string(closes[1].Params), `"targetId":"T1"`) {
		t.Fatalf("the last page should be closed: %+v", closes[1])
	}

	// A pane's resize re-watches, and must not reopen the page.
	client.send(frame{Type: "browser_watch", ID: "w2", Session: "scientist-evie", Width: 400, Height: 700})
	if again := client.untilFrame("repeat watch", func(m frame) bool { return m.Type == "browser_state" && m.ID == "w2" }); again.State != "none" {
		t.Fatalf("a repeat watch after a close keeps it closed: %+v", again)
	}
	client.send(frame{Type: "browser_close", ID: "x2", Session: "scientist-evie"})
	if refused := client.refusal("x2"); refused.Reason != reasonNoBrowser {
		t.Fatalf("a closed browser has no page to close: %+v", refused)
	}
	if launches != 1 {
		t.Fatalf("the browser started %d times, want once", launches)
	}
}

func TestBrowserCloseIsRefusedToAProcessInsideASession(t *testing.T) {
	d, address, fake := browserDaemon(t)
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	client.untilState("live", nil)
	seat := d.session("scientist-evie")
	d.processes = func() ([]processEntry, error) {
		return []processEntry{{PID: seat.pid, PPID: 1}, {PID: os.Getpid(), PPID: seat.pid}}, nil
	}
	client.send(frame{Type: "browser_close", ID: "x", Session: "scientist-evie"})
	if refused := client.refusal("x"); refused.Reason != reasonSessionDescendant {
		t.Fatalf("an agent's own browser may not close the page as the operator: %+v", refused)
	}
	if len(fake.called("Target.closeTarget")) != 0 {
		t.Fatal("a refused close reached the browser")
	}
}

// A real Chromium: closing the last page ends the browser as none, with no refusal.
func TestRealChromiumBrowserCloseEndsTheLastPage(t *testing.T) {
	if chromiumPath() == "" {
		t.Skip("no Chromium or Chrome on this host")
	}
	d, address := wsDaemon(t)
	wsSession(t, d, false)
	d.peerLookup = func(net.Addr, net.Addr) ([]int, error) { return []int{os.Getpid()}, nil }
	hold := testHoldDir(t)
	d.browserLaunch = func(session string) (*browserLink, error) {
		return launchChromium(hold, session, browserProfile{})
	}
	t.Cleanup(func() { d.browsers.end("scientist-evie") })
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	client.untilState("live", nil)
	client.send(frame{Type: "browser_close", ID: "x", Session: "scientist-evie"})
	if ended := client.untilState("none", nil); ended.Reason != closedByPersonReason {
		t.Fatalf("closing the only page ends the browser as none: %+v", ended)
	}
	client.send(frame{Type: "browser_close", ID: "again", Session: "scientist-evie"})
	for {
		message := client.nextAny()
		if message.Type == "error" && message.ID == "x" {
			t.Fatalf("a close that ended the page must not be refused: %+v", message)
		}
		if message.Type == "error" && message.ID == "again" {
			if message.Reason != reasonNoBrowser {
				t.Fatalf("a second close finds no page: %+v", message)
			}
			return
		}
	}
}

func TestBrowserReportsAHungPageAsStalledAndClearsItWhenItAnswers(t *testing.T) {
	d, address, fake := browserDaemon(t)
	d.browserProbe = browserProbePace{every: 40 * time.Millisecond, timeout: 120 * time.Millisecond}
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	client.untilState("live", nil)

	probes := fake.waitFor("Runtime.evaluate", 3)
	if probes[0].SessionID != "PAGE" || !strings.Contains(string(probes[0].Params), `"expression":"1"`) {
		t.Fatalf("the probe should round-trip the followed page: %+v", probes[0])
	}
	sb := d.browsers.existing("scientist-evie")
	sb.mu.Lock()
	healthy := !sb.stalled
	sb.mu.Unlock()
	if !healthy {
		t.Fatal("a page that answers is not stalled")
	}

	fake.hung.Store(true)
	client.untilState("live", func(m frame) bool { return m.Stalled })
	fake.hung.Store(false)
	cleared := client.untilState("live", func(m frame) bool { return !m.Stalled })
	if cleared.URL != "about:blank" {
		t.Fatalf("the cleared state is the same page: %+v", cleared)
	}
}

func TestBrowserProbesOnlyAWatchedPage(t *testing.T) {
	d, address, fake := browserDaemon(t)
	d.browserProbe = browserProbePace{every: 20 * time.Millisecond}
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	client.untilState("live", nil)
	fake.waitFor("Runtime.evaluate", 1)
	client.send(frame{Type: "browser_unwatch", Session: "scientist-evie"})
	time.Sleep(60 * time.Millisecond)
	before := len(fake.called("Runtime.evaluate"))
	time.Sleep(200 * time.Millisecond)
	if after := len(fake.called("Runtime.evaluate")); after != before {
		t.Fatalf("a page nobody watches is not probed: %d probes became %d", before, after)
	}
}

// A real Chromium: a renderer spinning in script reads as stalled, then clears.
func TestRealChromiumHungPageIsStalledUntilItAnswers(t *testing.T) {
	if chromiumPath() == "" {
		t.Skip("no Chromium or Chrome on this host")
	}
	d, address := wsDaemon(t)
	wsSession(t, d, false)
	d.browserProbe = browserProbePace{every: 100 * time.Millisecond, timeout: 400 * time.Millisecond}
	hold := testHoldDir(t)
	d.browserLaunch = func(session string) (*browserLink, error) {
		return launchChromium(hold, session, browserProfile{})
	}
	client, _ := dialLoopbackClient(t, address)
	client.send(frame{Type: "browser_watch", Session: "scientist-evie"})
	client.untilState("live", nil)
	sb := d.browsers.existing("scientist-evie")
	sb.mu.Lock()
	cdp, page := sb.cdp, sb.page
	sb.mu.Unlock()
	t.Cleanup(func() { d.browsers.end("scientist-evie") })

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	spin := map[string]any{"expression": `setTimeout(() => { const end = Date.now() + 2500; while (Date.now() < end) {} }, 0)`}
	if _, err := cdp.call(ctx, page, "Runtime.evaluate", spin); err != nil {
		t.Fatalf("spin: %v", err)
	}
	client.untilState("live", func(m frame) bool { return m.Stalled })
	client.untilState("live", func(m frame) bool { return !m.Stalled })
}
