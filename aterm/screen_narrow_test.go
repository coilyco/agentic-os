package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

// q-preview-narrow.txt is Claude 2.1.332's question with previews at 50x44 (COI-4046).
// tmux drew the same rows, so the emulator must match them, however the writes split.
func TestNarrowPreviewReplaysRowForRow(t *testing.T) {
	raw, err := os.ReadFile("testdata/claude-screens/q-preview-narrow.txt")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	var stream bytes.Buffer
	for i, row := range rows {
		fmt.Fprintf(&stream, "\x1b[%d;1H%s", i+1, row)
	}
	for _, size := range []int{stream.Len(), 1, 3, 7, 64} {
		s := newScreen(50, 44)
		for from := 0; from < stream.Len(); from += size {
			s.write(stream.Bytes()[from:min(from+size, stream.Len())])
		}
		got := s.text()
		for i, row := range rows {
			if strings.TrimRight(got[i], " ") != row {
				t.Fatalf("written %d bytes at a time, row %d is %q, want %q", size, i, got[i], row)
			}
		}
	}
}
