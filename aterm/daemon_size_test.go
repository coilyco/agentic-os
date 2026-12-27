package main

import (
	"net"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestChooseSizeIsTheLargestBoxHeldToTheSmallestRawClient(t *testing.T) {
	a, b, c := &conn{}, &conn{}, &conn{}
	for name, test := range map[string]struct {
		reported   map[*conn]clientSize
		rows, cols int
		ok         bool
	}{
		"nobody":                   {nil, 0, 0, false},
		"one phone alone":          {map[*conn]clientSize{a: {20, 40, true}}, 20, 40, true},
		"phone beside a desktop":   {map[*conn]clientSize{a: {20, 40, true}, b: {50, 200, true}}, 50, 200, true},
		"widest and tallest apart": {map[*conn]clientSize{a: {60, 80, true}, b: {30, 200, true}}, 60, 200, true},
		"a raw window caps":        {map[*conn]clientSize{a: {50, 200, true}, b: {40, 100, false}}, 40, 100, true},
		"a raw window larger":      {map[*conn]clientSize{a: {20, 40, true}, b: {40, 100, false}}, 40, 100, true},
		"two raw windows":          {map[*conn]clientSize{a: {40, 100, false}, b: {50, 80, false}, c: {60, 300, true}}, 40, 80, true},
	} {
		rows, cols, ok := chooseSize(test.reported)
		if rows != test.rows || cols != test.cols || ok != test.ok {
			t.Fatalf("%s: got %dx%d ok=%v, want %dx%d ok=%v", name, rows, cols, ok, test.rows, test.cols, test.ok)
		}
	}
}

// frameSink collects what arrives at the far end of a pipe.
type frameSink struct {
	mu     sync.Mutex
	frames []frame
}

func pipeConn(t *testing.T) (*conn, *frameSink) {
	t.Helper()
	near, far := net.Pipe()
	t.Cleanup(func() { _ = near.Close(); _ = far.Close() })
	sink := &frameSink{}
	go func() {
		peer := newConn(far)
		for {
			message, err := peer.read()
			if err != nil {
				return
			}
			sink.mu.Lock()
			sink.frames = append(sink.frames, message)
			sink.mu.Unlock()
		}
	}()
	return newConn(near), sink
}

// last waits for the newest frame of a type to have this size.
func (f *frameSink) wait(t *testing.T, typ string, rows, cols int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		for i := len(f.frames) - 1; i >= 0; i-- {
			if f.frames[i].Type == typ {
				got := f.frames[i]
				f.mu.Unlock()
				if got.Rows == rows && got.Cols == cols {
					return
				}
				goto retry
			}
		}
		f.mu.Unlock()
	retry:
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("no %s frame of %dx%d, saw %+v", typ, rows, cols, f.frames)
}

func (f *frameSink) count(typ string) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, message := range f.frames {
		if message.Type == typ {
			n++
		}
	}
	return n
}

func sizedSession(t *testing.T) (*ptySession, *frameSink) {
	t.Helper()
	holder, holderSink := pipeConn(t)
	s := &ptySession{
		d: newDaemon(func(string, ...any) {}), name: "claude-a", holder: holder, clients: map[*conn]bool{},
		done: make(chan struct{}), forgotten: make(chan struct{}),
	}
	return s, holderSink
}

func TestAPhoneAttachingNeverShrinksADesktopAndLeavingRestoresTheSmaller(t *testing.T) {
	s, holder := sizedSession(t)
	desktop, desktopSink := pipeConn(t)
	phone, phoneSink := pipeConn(t)
	yes := true

	s.attach(desktop, false, 0)
	s.report(desktop, 50, 200, &yes)
	holder.wait(t, "resize", 50, 200)
	desktopSink.wait(t, "size", 50, 200)

	s.attach(phone, false, 0)
	s.report(phone, 20, 40, &yes)
	if frame, ok := s.sizeFrame(); !ok || frame.Rows != 50 || frame.Cols != 200 {
		t.Fatalf("a phone attaching changed the size to %+v", frame)
	}
	s.report(phone, 22, 42, nil)
	if holder.count("resize") != 1 {
		t.Fatalf("a phone's reports resized the PTY %d times, want once", holder.count("resize"))
	}

	// The desktop leaves, so the survivor is told the smaller size.
	s.detach(desktop)
	holder.wait(t, "resize", 22, 42)
	phoneSink.wait(t, "size", 22, 42)

	// A desktop arriving later grows it and the phone leaves it alone.
	s.attach(desktop, false, 0)
	s.report(desktop, 50, 200, &yes)
	holder.wait(t, "resize", 50, 200)
	phoneSink.wait(t, "size", 50, 200)
}

func TestARawWindowCapsTheSizeAndAClientThatNeverReportedConstrainsNothing(t *testing.T) {
	s, holder := sizedSession(t)
	kitty, _ := pipeConn(t)
	web, _ := pipeConn(t)
	watcher, _ := pipeConn(t)
	yes := true

	s.attach(kitty, false, 0)
	s.report(kitty, 40, 100, nil)
	s.attach(web, false, 0)
	s.report(web, 50, 200, &yes)
	holder.wait(t, "resize", 40, 100)
	if frame, _ := s.sizeFrame(); frame.Rows != 40 || frame.Cols != 100 {
		t.Fatalf("a raw window beside a larger web client left the size at %+v", frame)
	}

	// A watcher sends no box, so it neither caps nor grows anything.
	s.attach(watcher, false, 0)
	s.report(watcher, 0, 0, nil)
	if frame, _ := s.sizeFrame(); frame.Rows != 40 || frame.Cols != 100 {
		t.Fatalf("a watcher moved the size to %+v", frame)
	}

	// With the raw window gone the web client gets its own size.
	s.detach(kitty)
	holder.wait(t, "resize", 50, 200)
}

func TestTheSoleClientIsToldTheSizeAndNobodyLeftKeepsIt(t *testing.T) {
	s, _ := sizedSession(t)
	only, _ := pipeConn(t)
	if _, ok := s.sizeFrame(); ok {
		t.Fatal("a session nobody sized reported a size")
	}
	s.attach(only, false, 0)
	s.report(only, 30, 90, nil)
	if frame, ok := s.sizeFrame(); !ok || frame.Rows != 30 || frame.Cols != 90 {
		t.Fatalf("the sole client's size read as %+v ok=%v", frame, ok)
	}
	s.detach(only)
	if frame, ok := s.sizeFrame(); !ok || frame.Rows != 30 || frame.Cols != 90 {
		t.Fatalf("a session with nobody attached lost its size: %+v ok=%v", frame, ok)
	}
}

// nextSize reads frames until the daemon pushes a size, or fails.
func (tc *testClient) nextSize() frame {
	tc.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		_ = tc.c.raw.SetReadDeadline(deadline)
		message, err := tc.c.read()
		if err != nil {
			tc.t.Fatalf("no size frame: %v", err)
		}
		if message.Type == "size" {
			return message
		}
	}
}

func TestAttachSizesTheRealPTYToTheLargestClient(t *testing.T) {
	testDaemon(t)
	name := "eng-platform-beetle-ox"
	dialTest(t).spawn(name, "eng-platform", "Beetle-Ox", `while :; do stty size; sleep 0.1; done`)

	desktop := dialTest(t)
	if !slices.Contains(desktop.c.features, ptySizeFeature) {
		t.Fatalf("welcome lacks %s, so a client keeps fitting and sending", ptySizeFeature)
	}
	if _, err := desktop.c.request(frame{Type: "attach", Session: name, Rows: 50, Cols: 200, Scales: true}); err != nil {
		t.Fatal(err)
	}
	if size := desktop.nextSize(); size.Session != name || size.Rows != 50 || size.Cols != 200 {
		t.Fatalf("the desktop was told %+v", size)
	}

	phone := dialTest(t)
	if _, err := phone.c.request(frame{Type: "attach", Session: name, Rows: 20, Cols: 40, Scales: true}); err != nil {
		t.Fatal(err)
	}
	if size := phone.nextSize(); size.Rows != 50 || size.Cols != 200 {
		t.Fatalf("a phone beside a desktop was told %+v, want the desktop's size", size)
	}
	phone.until("50 200")
	if strings.Contains(phone.output.String(), "20 40") {
		t.Fatalf("the PTY took the phone's size:\n%q", phone.output.String())
	}
}

func TestALockedRemoteDeviceNeverChangesASeatsSize(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	holderConn, holder := pipeConn(t)
	s := &ptySession{d: d, name: "claude-a", holder: holderConn, clients: map[*conn]bool{}, done: make(chan struct{}), forgotten: make(chan struct{})}
	d.mu.Lock()
	d.sessions["claude-a"] = s
	d.mu.Unlock()
	desktop, _ := pipeConn(t)
	yes := true
	s.attach(desktop, false, 0)
	s.report(desktop, 50, 200, &yes)
	holder.wait(t, "resize", 50, 200)

	deviceConn, deviceSink := pipeConn(t)
	device := &client{c: deviceConn, peerStanding: peerStanding{web: true, remote: true}, owned: map[string]bool{}, attached: map[string]*ptySession{}}
	// Raw and small, so it would cap the PTY to 40 columns if it counted.
	for _, f := range []frame{{Type: "attach", Session: "claude-a", Rows: 10, Cols: 40}, {Type: "resize", Session: "claude-a", Rows: 5, Cols: 20}} {
		if err := d.handle(device, f); reasonFor(err) != reasonPasskeyRequired {
			t.Fatalf("a locked device is refused %s: %v", f.Type, err)
		}
	}
	if holder.count("resize") != 1 {
		t.Fatalf("a locked device resized the PTY %d times, want only the desktop's", holder.count("resize"))
	}
	if frame, ok := s.sizeFrame(); !ok || frame.Rows != 50 || frame.Cols != 200 {
		t.Fatalf("size = %+v", frame)
	}

	// The seat keeps its size when the only client that set it leaves, and the device
	// never did.
	s.detach(desktop)
	if frame, _ := s.sizeFrame(); frame.Rows != 50 || frame.Cols != 200 {
		t.Fatalf("size after the desktop left = %+v", frame)
	}

	// Once it unlocks, its box counts like any client's.
	device.asserted = true
	if err := d.handle(device, frame{Type: "attach", Session: "claude-a", Rows: 50, Cols: 200}); err != nil {
		t.Fatal(err)
	}
	deviceSink.wait(t, "size", 50, 200)
	if err := d.handle(device, frame{Type: "resize", Session: "claude-a", Rows: 30, Cols: 100}); err != nil {
		t.Fatal(err)
	}
	holder.wait(t, "resize", 30, 100)

	// A local client is never held back.
	if !d.mayResize(&client{}) {
		t.Fatal("a local client's size counts")
	}
}

// A resize fans out while clients come and go, and the daemon died on the map
// read with no lock (COI-3796 follow-up).
func TestRefitWhileClientsAttachAndDetach(t *testing.T) {
	s, _ := sizedSession(t)
	sizer, _ := pipeConn(t)
	s.attach(sizer, false, 0)
	stop := make(chan struct{})
	var churn sync.WaitGroup
	churn.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			c, _ := pipeConn(t)
			s.attach(c, false, 0)
			s.detach(c)
		}
	})
	// detach's delete alone, since the rest of detach waits its turn behind a refit.
	ghost, _ := pipeConn(t)
	churn.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			s.mu.Lock()
			delete(s.clients, ghost)
			s.mu.Unlock()
		}
	})
	for i := range 2000 {
		s.report(sizer, 30+i%2, 100, nil)
	}
	close(stop)
	churn.Wait()
}

func TestParseSizePolicy(t *testing.T) {
	for word, want := range map[string]sizePolicy{"": sizeLatest, " Latest ": sizeLatest, "largest": sizeLargest, "SMALLEST": sizeSmallest} {
		if got, err := parseSizePolicy(word); err != nil || got != want {
			t.Fatalf("%q read as %q, %v, want %q", word, got, err, want)
		}
	}
	if _, err := parseSizePolicy("per_client"); err == nil {
		t.Fatal("a policy the daemon does not have was accepted")
	}
}

func TestChooseLatestIsTheLastActiveBoxHeldToTheSmallestRawClient(t *testing.T) {
	a, b, c := &conn{}, &conn{}, &conn{}
	desktop, phone, kitty := clientSize{50, 200, true}, clientSize{20, 40, true}, clientSize{40, 100, false}
	for name, test := range map[string]struct {
		reported   map[*conn]clientSize
		active     map[*conn]uint64
		rows, cols int
	}{
		"nobody active is the largest":       {map[*conn]clientSize{a: phone, b: desktop}, nil, 50, 200},
		"the desktop was last active":        {map[*conn]clientSize{a: phone, b: desktop}, map[*conn]uint64{a: 1, b: 2}, 50, 200},
		"the phone was last active":          {map[*conn]clientSize{a: phone, b: desktop}, map[*conn]uint64{a: 2, b: 1}, 20, 40},
		"only the phone was ever active":     {map[*conn]clientSize{a: phone, b: desktop}, map[*conn]uint64{a: 1}, 20, 40},
		"a raw window caps the active box":   {map[*conn]clientSize{a: desktop, c: kitty}, map[*conn]uint64{a: 3}, 40, 100},
		"a smaller active box beats the raw": {map[*conn]clientSize{a: phone, c: kitty}, map[*conn]uint64{a: 3}, 20, 40},
	} {
		rows, cols, ok := chooseLatest(test.reported, test.active)
		if !ok || rows != test.rows || cols != test.cols {
			t.Fatalf("%s: got %dx%d ok=%v, want %dx%d", name, rows, cols, ok, test.rows, test.cols)
		}
	}
	if _, _, ok := chooseLatest(nil, nil); ok {
		t.Fatal("nobody attached still chose a size")
	}
	if rows, cols, _ := chooseSmallest(map[*conn]clientSize{a: {60, 80, true}, b: {30, 200, true}}); rows != 30 || cols != 80 {
		t.Fatalf("smallest chose %dx%d, want 30x80", rows, cols)
	}
}

func TestLatestKeepsTheLargerClientWhenASmallerOneAttachesAndIdles(t *testing.T) {
	s, holder := sizedSession(t)
	desktop, desktopSink := pipeConn(t)
	phone, phoneSink := pipeConn(t)
	yes := true

	s.attach(desktop, false, 0)
	s.report(desktop, 50, 200, &yes)
	holder.wait(t, "resize", 50, 200)
	s.touch(desktop)

	// The phone attaches, resizes with its keyboard and address bar, and never types.
	s.attach(phone, false, 0)
	s.report(phone, 20, 40, &yes)
	s.report(phone, 14, 40, nil)
	s.report(phone, 20, 40, nil)
	if frame, _ := s.sizeFrame(); frame.Rows != 50 || frame.Cols != 200 || holder.count("resize") != 1 {
		t.Fatalf("an idle phone changed the size to %+v after %d resizes", frame, holder.count("resize"))
	}

	// Typing on the phone moves the PTY to it, and the desktop is told.
	s.touch(phone)
	holder.wait(t, "resize", 20, 40)
	desktopSink.wait(t, "size", 20, 40)

	// A keystroke in the client already active costs no resize.
	before := holder.count("resize")
	s.touch(phone)
	if holder.count("resize") != before {
		t.Fatal("a repeat keystroke resized the PTY again")
	}

	// Back at the desktop it takes the size again, and the phone is told.
	s.touch(desktop)
	holder.wait(t, "resize", 50, 200)
	phoneSink.wait(t, "size", 50, 200)

	// The active client leaving hands the size to the one active before it.
	s.touch(phone)
	holder.wait(t, "resize", 20, 40)
	s.detach(phone)
	holder.wait(t, "resize", 50, 200)

	// A client that never attached with a box cannot take the size by being active.
	stranger, _ := pipeConn(t)
	s.touch(stranger)
	if frame, _ := s.sizeFrame(); frame.Rows != 50 || frame.Cols != 200 {
		t.Fatalf("a client with no box moved the size to %+v", frame)
	}
}

func TestLargestAndSmallestIgnoreWhoIsActive(t *testing.T) {
	for policy, want := range map[sizePolicy][2]int{sizeLargest: {50, 200}, sizeSmallest: {20, 40}} {
		s, _ := sizedSession(t)
		s.d.sizePolicy = policy
		desktop, _ := pipeConn(t)
		phone, _ := pipeConn(t)
		yes := true
		s.attach(desktop, false, 0)
		s.report(desktop, 50, 200, &yes)
		s.attach(phone, false, 0)
		s.report(phone, 20, 40, &yes)
		s.touch(phone)
		s.touch(desktop)
		if frame, _ := s.sizeFrame(); frame.Rows != want[0] || frame.Cols != want[1] {
			t.Fatalf("%s chose %+v, want %v", policy, frame, want)
		}
	}
}

var sttyLine = regexp.MustCompile(`(?m)^(\d+ \d+)\r?$`)

// untilStty reads until the newest `stty size` line the seat printed is want.
func (tc *testClient) untilStty(want string) {
	tc.t.Helper()
	tc.untilMatch("stty size "+want, func(output string) bool {
		lines := sttyLine.FindAllStringSubmatch(output, -1)
		return len(lines) > 0 && lines[len(lines)-1][1] == want
	})
}

// A desktop and a phone attach to a real seat that prints `stty size`, so each client
// reads what the kernel holds, not what the daemon believes.
func TestLatestKeepsTheDesktopsColumnsWhileAPhoneAttachesAndIdlesOnARealPTY(t *testing.T) {
	testDaemon(t)
	name := "eng-platform-beetle-ox"
	dialTest(t).spawn(name, "eng-platform", "Beetle-Ox", `while :; do stty size; sleep 0.1; done`)

	desktop := dialTest(t)
	if _, err := desktop.c.request(frame{Type: "attach", Session: name, Rows: 50, Cols: 200, Scales: true, Replay: true}); err != nil {
		t.Fatal(err)
	}
	if err := desktop.c.write(frame{Type: "input", Session: name, Data: []byte(" ")}); err != nil {
		t.Fatal(err)
	}
	desktop.untilStty("50 200")

	phone := dialTest(t)
	if _, err := phone.c.request(frame{Type: "attach", Session: name, Rows: 20, Cols: 40, Scales: true, Replay: true}); err != nil {
		t.Fatal(err)
	}
	for _, rows := range []int{14, 20} {
		_ = phone.c.write(frame{Type: "resize", Session: name, Rows: rows, Cols: 40})
	}
	time.Sleep(500 * time.Millisecond)
	desktop.until("50 200")
	phone.untilStty("50 200")
	if strings.Contains(strings.ReplaceAll(phone.output.String(), "\r", ""), "\n20 40\n") {
		t.Fatalf("the PTY took the idle phone's size:\n%q", phone.output.String())
	}

	// The phone's person looks at it, so the PTY is theirs, and the desktop is told.
	if err := phone.c.write(frame{Type: "focus", Session: name}); err != nil {
		t.Fatal(err)
	}
	phone.untilStty("20 40")
	if size := desktop.nextSize(); size.Rows != 20 || size.Cols != 40 {
		t.Fatalf("the desktop was told %+v", size)
	}
	if err := desktop.c.write(frame{Type: "input", Session: name, Data: []byte(" ")}); err != nil {
		t.Fatal(err)
	}
	phone.untilStty("50 200")
}

func TestPtySizeSettingKeepsLargestOneSwitchAway(t *testing.T) {
	testDaemonWith(t, daemonOptions{PtySize: sizeLargest})
	name := "eng-platform-beetle-ox"
	dialTest(t).spawn(name, "eng-platform", "Beetle-Ox", `while :; do stty size; sleep 0.1; done`)
	desktop, phone := dialTest(t), dialTest(t)
	for client, box := range map[*testClient][2]int{desktop: {50, 200}, phone: {20, 40}} {
		if _, err := client.c.request(frame{Type: "attach", Session: name, Rows: box[0], Cols: box[1], Scales: true, Replay: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := phone.c.write(frame{Type: "focus", Session: name}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	phone.untilStty("50 200")
}
