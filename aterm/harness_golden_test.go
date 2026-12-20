package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

var updateHarnessGolden = flag.Bool("update-harness-golden", false, "rewrite testdata/harness-golden.txt")

// harnessGoldenDirs are screens read off live seats. Every harness reads each one, so
// a harness reading another's screen is held to what it read before.
var harnessGoldenDirs = []string{"claude-screens", "claude-footers", "claude-notices", "goose-screens"}

// harnessGoldenSeats are the harnesses whose readers the golden holds.
var harnessGoldenSeats = []string{"claude", "codex", "goose", "opencode"}

// harnessGoldenLine is every reader's answer for one seat over one screen, on one line.
func harnessGoldenLine(seat string, lines []string) string {
	text := strings.Join(lines, "\n")
	notices, whole := harnessNotices(seat, lines)
	count, known := backgroundCount(seat, lines)
	readable, holds := boxHolds(seat, lines, "a message")
	return fmt.Sprintf("detect=%s/%s/%s held=%q prompt=%d notices=%q/%t settings=%+v background=%d/%t box=%t/%t/%t",
		detectScreen(seat, lines, true, 10*time.Second), detectScreen(seat, lines, true, 0), detectScreen(seat, lines, false, 0),
		heldScreen(seat, text), len(promptLines(seat, lines)), notices, whole, screenSettings(seat, lines),
		count, known, readsBox(seat), readable, holds)
}

// harnessGoldenWords is each harness's typed words, which no screen shows.
func harnessGoldenWords() []string {
	var out []string
	for _, seat := range harnessGoldenSeats {
		exit, _ := exitCommandOf(seat)
		clear, _ := clearCommandOf(seat)
		out = append(out, fmt.Sprintf("words %s exit=%q clear=%q", seat, exit, clear))
	}
	return out
}

// TestHarnessReadersHoldTheirGolden proves the move behind one registry changed nothing
// a seat reads (COI-5602). The golden came from the readers before the move.
func TestHarnessReadersHoldTheirGolden(t *testing.T) {
	var got []string
	for _, dir := range harnessGoldenDirs {
		files, err := filepath.Glob(filepath.Join("testdata", dir, "*.txt"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no fixtures in %s: %v", dir, err)
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(raw), "\n")
			for _, seat := range harnessGoldenSeats {
				got = append(got, fmt.Sprintf("%s %s/%s %s", seat, dir, filepath.Base(file), harnessGoldenLine(seat, lines)))
			}
		}
	}
	sort.Strings(got)
	got = append(got, harnessGoldenWords()...)
	body := strings.Join(got, "\n") + "\n"
	path := filepath.Join("testdata", "harness-golden.txt")
	if *updateHarnessGolden {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden: %v", err)
	}
	if string(want) != body {
		wantLines, gotLines := strings.Split(string(want), "\n"), strings.Split(body, "\n")
		for index := 0; index < len(wantLines) && index < len(gotLines); index++ {
			if wantLines[index] != gotLines[index] {
				t.Fatalf("a reader changed (run with -update-harness-golden only for a deliberate change)\nwas: %s\nnow: %s", wantLines[index], gotLines[index])
			}
		}
		t.Fatalf("the golden has %d lines and the readers gave %d", len(wantLines), len(gotLines))
	}
}
