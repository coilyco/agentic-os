package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// drawnClient is a client that draws what it is sent, in the order it arrives: a
// `size` resizes its screen and `output` is written at that size.
type drawnClient struct {
	*testClient
	screen *screen
}

func newDrawnClient(t *testing.T, rows, cols int) *drawnClient {
	t.Helper()
	return &drawnClient{testClient: dialTest(t), screen: newScreen(rows, cols)}
}

func (d *drawnClient) drawUntil(want string) {
	d.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(d.output.String(), want) {
		_ = d.c.raw.SetReadDeadline(deadline)
		message, err := d.c.read()
		if err != nil {
			d.t.Fatalf("read: %v (output so far %q)", err, d.output.String())
		}
		switch message.Type {
		case "size":
			d.screen.resize(message.Rows, message.Cols)
		case "output":
			d.screen.write(message.Data)
			d.output.Write(message.Data)
		}
	}
}

func (d *drawnClient) send(message frame) {
	d.t.Helper()
	if err := d.c.write(message); err != nil {
		d.t.Fatalf("write %s: %v", message.Type, err)
	}
}

// redrawScript draws a block the way an ink-style harness does, then on a line of
// input moves back up over its own rows and draws the block again, narrower.
const redrawScript = `stty -echo
printf 'header that stays above the block\r\n'
printf 'wide one ...................................................... end\r\n'
printf 'wide two ...................................................... end\r\n'
printf 'wide three .................................................... end\r\n'
printf '\r\033[3A\033[J'
printf 'wide one ...................................................... end\r\n'
printf 'wide two ...................................................... end\r\n'
printf 'wide three .................................................... end\r\n'
printf 'READY'
read line
printf '\r\033[3A\033[J'
printf 'narrow one ........ end\r\n'
printf 'narrow two ........ end\r\n'
printf 'DONE\r\n'
sleep 60`

// COI-3246: a replay draws each chunk at the width the harness drew it for, so it
// ends on the screen a client that watched it live is showing.
func TestReplayedScreenEqualsTheLiveOneAcrossAResize(t *testing.T) {
	testDaemon(t)
	const session = "eng-platform-beetle-ox-ab84"
	live := newDrawnClient(t, 24, 80)
	if _, err := live.c.request(frame{
		Type: "spawn", Session: session, Role: "eng-platform", Identity: "Beetle-Ox", Seat: "unlisted",
		Argv: []string{"/bin/sh", "-c", redrawScript}, Env: os.Environ(), Cwd: "/", Rows: 24, Cols: 80,
	}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	live.send(frame{Type: "resize", Session: session, Rows: 24, Cols: 80})
	live.drawUntil("READY")
	live.send(frame{Type: "resize", Session: session, Rows: 24, Cols: 40})
	live.send(frame{Type: "input", Session: session, Data: []byte("\n")})
	live.drawUntil("DONE")

	late := newDrawnClient(t, 24, 40)
	if _, err := late.c.request(frame{Type: "attach", Session: session, Replay: true, Rows: 24, Cols: 40}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	late.drawUntil("DONE")

	if got, want := late.screen.text(), live.screen.text(); !slices.Equal(got, want) {
		t.Fatalf("replayed screen:\n%s\nlive screen:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A daemon that restarts adopts the holder, which kept the sizes itself.
func TestAHolderHandsItsSizesToTheNextDaemon(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	first := newDaemon(func(string, ...any) {})
	first.holdDir = testHoldDir(t)
	s, err := first.spawnTerminal(frame{Type: "spawn", Kind: kindTerminal, Rows: 24, Cols: 80})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	endOnCleanup(t, s)
	s.report(&conn{}, 24, 40, nil)
	first.letGoAll()

	second := newDaemon(func(string, ...any) {})
	second.holdDir = first.holdDir
	second.adoptHolders()
	adopted := second.terminals[s.name]
	if adopted == nil {
		t.Fatalf("the shell was not adopted: %+v", second.terminalViews())
	}
	endOnCleanup(t, adopted)
	adopted.mu.Lock()
	defer adopted.mu.Unlock()
	if len(adopted.sizes) == 0 || adopted.sizes[len(adopted.sizes)-1].Cols != 40 {
		t.Fatalf("the next daemon holds %+v, want the last one 40 columns", adopted.sizes)
	}
}

func TestSizeMarksKeepOneSizePerStretchOfOutput(t *testing.T) {
	var marks sizeMarks
	marks = marks.add(0, 24, 80)
	marks = marks.add(10, 24, 40)
	marks = marks.add(10, 24, 60) // nothing was drawn at 40
	marks = marks.add(20, 24, 60) // no change
	marks = marks.add(30, 24, 50)
	marks = marks.add(30, 24, 60) // back before anything was drawn at 50
	want := sizeMarks{{0, 24, 80}, {10, 24, 60}}
	if !slices.Equal(marks, want) {
		t.Fatalf("marks = %+v, want %+v", marks, want)
	}
	if got := marks.trim(15); !slices.Equal(got, sizeMarks{{10, 24, 60}}) {
		t.Fatalf("trimmed past the first = %+v", got)
	}
	var runs []string
	for _, run := range marks.split([]byte("abcdefghij"), 5) {
		runs = append(runs, fmt.Sprintf("%dx%d@%d:%s", run.rows, run.cols, run.offset, run.data))
	}
	if got, want := strings.Join(runs, " "), "24x80@5:abcde 24x60@10:fghij"; got != want {
		t.Fatalf("split = %q, want %q", got, want)
	}
}

// A ring over its limit starts neither inside an escape sequence nor inside a character.
func TestAFullRingIsCutWhereItCanStart(t *testing.T) {
	for name, test := range map[string]struct {
		ring string
		over int
		want string
	}{
		"inside a sequence":  {"ab\x1b[38;5;12mred\x1b[0m", 5, "\x1b[0m"},
		"inside a character": {"ab✳cd", 3, "cd"},
		"plain lines":        {"one\ntwo\nthree\n", 5, "three\n"},
		"nothing to go by":   {"abcdef", 2, "cdef"},
	} {
		if got := test.ring[cutPoint([]byte(test.ring), test.over):]; got != test.want {
			t.Fatalf("%s: kept %q, want %q", name, got, test.want)
		}
	}
}

// A client resumes where its own bytes end, so a query taken out of what it missed
// must not move the offsets, or it clears the screen it held.
func TestAResumedReplayStartsWhereTheClientStopped(t *testing.T) {
	s := &ptySession{clients: map[*conn]bool{}, scrollback: []byte("held\x1b[6nmissed"), outputOffset: 14}
	history, offset := replayFrom(s, 4)
	if offset != 4 || offset+int64(len(history)) != s.outputOffset {
		t.Fatalf("resumed at %d for %d bytes, want 4 and an end of %d", offset, len(history), s.outputOffset)
	}
}

// A client that stopped reading is dropped by the resize that finds out, which once
// locked the size twice and never returned.
func TestAResizeDropsAGoneClientAndReturns(t *testing.T) {
	s, _ := sizedSession(t)
	gone, _ := pipeConn(t)
	s.attach(gone, false, 0)
	_ = gone.Close()
	done := make(chan struct{})
	go func() {
		s.report(gone, 30, 90, nil)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("report never returned")
	}
}
