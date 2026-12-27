package main

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// What an idle seat keeps between ticks must read the same as reading afresh (COI-5888).
func TestScreenReadingAnswersAsDetectScreenDoesOnEveryRecordedScreen(t *testing.T) {
	for _, seat := range []string{"claude", "codex", "opencode", "goose"} {
		var memo screenReading
		for name, text := range recordedScreens(t) {
			lines := strings.Split(text, "\n")
			for _, quiet := range []time.Duration{0, time.Minute} {
				for _, ready := range []bool{false, true} {
					for range 2 {
						got := memo.detect(seat, strings.Join(lines, "\n"), ready, quiet)
						if want := detectScreen(seat, lines, ready, quiet); got != want {
							t.Fatalf("%s on %s (ready %v, quiet %s): kept reading %q, fresh reading %q", seat, name, ready, quiet, got, want)
						}
					}
				}
			}
		}
	}
}

func TestClaudeInputKeptPerChangeMatchesAFreshRead(t *testing.T) {
	for name, text := range recordedScreens(t) {
		s := screenOf(40, 120, strings.ReplaceAll(text, "\n", "\r\n"))
		check := func(when string) {
			t.Helper()
			for _, keys := range []bool{false, true, false} {
				gotText, gotShell, gotOK := s.claudeInput(keys)
				wantText, wantShell, wantOK := s.readClaudeInput(keys)
				if gotText != wantText || gotShell != wantShell || gotOK != wantOK {
					t.Fatalf("%s %s keys %v: kept (%q, %v, %v), fresh (%q, %v, %v)", name, when, keys, gotText, gotShell, gotOK, wantText, wantShell, wantOK)
				}
			}
		}
		check("as drawn")
		s.write([]byte("\x1b[H\x1b[2Jhello"))
		check("after a redraw")
		s.resize(30, 60)
		check("after a resize")
	}
}

func TestObserveScreenKeepsItsAnswerWhileTheTextHoldsAndFollowsTheTextWhenItMoves(t *testing.T) {
	s := &ptySession{seat: "claude"}
	now := time.Now()
	for name, text := range recordedScreens(t) {
		lines := strings.Split(text, "\n")
		for range 3 {
			s.observeScreen(lines, now)
		}
		found, whole := harnessNotices("claude", lines)
		if !reflect.DeepEqual(s.observed.found, found) || s.observed.whole != whole || s.observed.view != screenSettings("claude", lines) {
			t.Fatalf("%s: kept observation differs from a fresh one", name)
		}
	}
}

func BenchmarkAutoStashIdleSeat(b *testing.B) {
	scr := screenOf(40, 120, strings.ReplaceAll(readRecorded(b, "idle-ready.txt"), "\n", "\r\n"))
	long := time.Now().Add(-time.Hour)
	d := newDaemon(func(string, ...any) {})
	d.draftAfter = time.Minute
	s := &ptySession{d: d, name: "idle", seat: "claude", scr: scr, started: long, lastOutput: long, promptSeen: long}
	s.pasteSeen, s.paste = true, true
	s.life.since, s.life.touched = long, long
	b.ReportAllocs()
	for b.Loop() {
		s.autoStash(time.Now())
	}
}
