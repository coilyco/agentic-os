package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// An idle seat is sampled five times a second for as long as it lives, so this is
// the cost every seat pays while doing nothing (COI-5888).
func BenchmarkSampleStateIdleSeat(b *testing.B) {
	scr := screenOf(40, 120, strings.ReplaceAll(readRecorded(b, "idle-ready.txt"), "\n", "\r\n"))
	long := time.Now().Add(-time.Hour)
	s := &ptySession{name: "idle", seat: "claude", scr: scr, started: long, lastOutput: long, promptSeen: long}
	s.pasteSeen, s.paste = true, true
	b.ReportAllocs()
	for b.Loop() {
		s.sampleState(time.Now())
	}
}

func readRecorded(tb testing.TB, name string) string {
	tb.Helper()
	raw, err := os.ReadFile(filepath.Join(claudeScreens, name))
	if err != nil {
		tb.Fatal(err)
	}
	return string(raw)
}
