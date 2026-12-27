package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The daemon's half of the broker's seat and transcript resources (COI-5894): it answers
// read_transcript and tells the broker what moved, never what was said.

const (
	remoteResourcesFeature = "mcp-resources"
	// mcpEventFeature in the broker's ready means it reads treehouse.reg.mcp-event.v1.
	mcpEventFeature = "mcp-event"
	mcpEventType    = "treehouse.reg.mcp-event.v1"
	// transcriptBudget caps the entries of one answer, under the broker's 4000-byte text.
	transcriptBudget = 3400
	transcriptLimit  = 200
	entryTextMax     = 1200
)

// mcpWatchEvery is how often the watcher looks for a change, a variable for a test.
var mcpWatchEvery = 2 * time.Second

type mcpSeatInfo struct {
	Name    string `json:"name"`
	Role    string `json:"role,omitempty"`
	Harness string `json:"harness,omitempty"`
}

type mcpSeatsEvent struct {
	Type  string        `json:"type"`
	Kind  string        `json:"kind"`
	Seats []mcpSeatInfo `json:"seats"`
}

type mcpChangeEvent struct {
	Type string `json:"type"`
	Kind string `json:"kind"`
	Seat string `json:"seat"`
}

type transcriptEntry struct {
	Role string `json:"role"`
	Text string `json:"text"`
	At   string `json:"at,omitempty"`
	Cut  bool   `json:"cut,omitempty"`
}

type transcriptPage struct {
	Offset  int               `json:"offset"`
	Next    int               `json:"next"`
	End     bool              `json:"end"`
	Entries []transcriptEntry `json:"entries"`
}

var errNoTranscriptServed = errors.New("keeps no transcript Treehouse serves")

// readTranscript answers one relayed read_transcript: the seat's entries from offset, as
// many as fit one answer. The path of a refusal stays in the log, never in the answer.
func (r *remoteMCP) readTranscript(name string, offset, limit int) (bool, string) {
	entry, err := findRecorded(readLedger(r.d.ledgerDir), name)
	if err != nil {
		return false, name + " has no record Treehouse can read a transcript from."
	}
	if entry.Seat != "claude" {
		return false, fmt.Sprintf("%s runs %s, which %v yet.", name, cmp.Or(entry.Seat, "no harness"), errNoTranscriptServed)
	}
	path, err := transcriptPath(entry)
	if err != nil {
		r.d.logf("remote MCP transcript for %s: %v", name, err)
		return false, name + " has no transcript to read yet."
	}
	file, err := os.Open(path)
	if err != nil {
		r.d.logf("remote MCP transcript for %s: %v", name, err)
		return false, name + " has no transcript to read yet."
	}
	defer file.Close()
	turns, err := transcriptTurns(file)
	if err != nil {
		r.d.logf("remote MCP transcript for %s: %v", name, err)
		return false, name + "'s transcript could not be read."
	}
	raw, _ := json.Marshal(pageOf(turns, offset, limit))
	return true, string(raw)
}

// transcriptTurns is what a claude transcript says, oldest first: each user or assistant
// line with text. Tool results and sub-agent lines are not the seat's talk.
func transcriptTurns(r io.Reader) ([]transcriptEntry, error) {
	reader := bufio.NewReaderSize(r, 1<<20)
	var out []transcriptEntry
	for {
		raw, err := reader.ReadBytes('\n')
		var line transcriptLine
		if len(bytes.TrimSpace(raw)) > 0 && json.Unmarshal(raw, &line) == nil && !line.IsSidechain && (line.Type == "user" || line.Type == "assistant") {
			if text := lineText(line.Message.Content); text != "" {
				out = append(out, transcriptEntry{Role: line.Type, Text: text, At: line.Timestamp})
			}
		}
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// lineText is a line's text: its content when that is a string, else its text blocks.
func lineText(content json.RawMessage) string {
	var plain string
	if json.Unmarshal(content, &plain) == nil {
		return strings.TrimSpace(plain)
	}
	var blocks []contentBlock
	if json.Unmarshal(content, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, block := range blocks {
		if text := strings.TrimSpace(block.Text); block.Type == "text" && text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// pageOf is the entries from offset that fit one answer, next being where to read on.
// An entry too long for the budget is cut and says so.
func pageOf(turns []transcriptEntry, offset, limit int) transcriptPage {
	offset = min(max(offset, 0), len(turns))
	limit = min(max(limit, 1), transcriptLimit)
	page := transcriptPage{Offset: offset, Entries: []transcriptEntry{}}
	size := 0
	for _, turn := range turns[offset:min(len(turns), offset+limit)] {
		turn = fitEntry(turn, transcriptBudget-size)
		enc, _ := json.Marshal(turn)
		if size+len(enc) > transcriptBudget && len(page.Entries) > 0 {
			break
		}
		page.Entries = append(page.Entries, turn)
		size += len(enc) + 1
	}
	page.Next = offset + len(page.Entries)
	page.End = page.Next >= len(turns)
	return page
}

// fitEntry cuts an entry's text until its encoding fits room, always keeping some of it.
func fitEntry(e transcriptEntry, room int) transcriptEntry {
	if utf8.RuneCountInString(e.Text) > entryTextMax {
		e.Text, e.Cut = firstChars(e.Text, entryTextMax), true
	}
	for {
		enc, _ := json.Marshal(e)
		if len(enc) <= room || utf8.RuneCountInString(e.Text) <= 40 {
			return e
		}
		e.Text, e.Cut = firstChars(e.Text, utf8.RuneCountInString(e.Text)*3/4), true
	}
}

// running is the opened seats that are up now, with the role and harness each runs.
func (r *remoteMCP) running() []mcpSeatInfo {
	var out []mcpSeatInfo
	for _, name := range r.seats {
		if s := r.d.session(name); s != nil {
			out = append(out, mcpSeatInfo{Name: s.name, Role: s.role, Harness: s.seat})
		}
	}
	slices.SortFunc(out, func(a, b mcpSeatInfo) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// seatWatch tells what moved since its last look. The first look of a seat sets its
// baseline and says nothing, so a reconnect does not replay every seat as changed.
type seatWatch struct {
	r     *remoteMCP
	sent  bool
	seats []mcpSeatInfo
	state map[string]string
	size  map[string]int64
}

func newSeatWatch(r *remoteMCP) *seatWatch {
	return &seatWatch{r: r, state: map[string]string{}, size: map[string]int64{}}
}

// look returns the seat list when it moved or was never sent, then a seat or transcript
// event for each seat whose state or transcript file moved.
func (w *seatWatch) look() []any {
	var out []any
	now := w.r.running()
	if !w.sent || !slices.Equal(now, w.seats) {
		w.sent, w.seats = true, now
		out = append(out, mcpSeatsEvent{Type: mcpEventType, Kind: "seats", Seats: append([]mcpSeatInfo{}, now...)})
	}
	live := map[string]bool{}
	for _, seat := range now {
		live[seat.Name] = true
		if s := w.r.d.session(seat.Name); s != nil {
			state := s.status(1).State
			if before, seen := w.state[seat.Name]; seen && before != state {
				out = append(out, mcpChangeEvent{Type: mcpEventType, Kind: "seat", Seat: seat.Name})
			}
			w.state[seat.Name] = state
		}
		size := w.r.transcriptSize(seat.Name)
		if before, seen := w.size[seat.Name]; seen && before != size {
			out = append(out, mcpChangeEvent{Type: mcpEventType, Kind: "transcript", Seat: seat.Name})
		}
		w.size[seat.Name] = size
	}
	for name := range w.state {
		if !live[name] {
			delete(w.state, name)
			delete(w.size, name)
		}
	}
	return out
}

// transcriptSize is the size of a claude seat's transcript, -1 when it has none to read.
func (r *remoteMCP) transcriptSize(name string) int64 {
	entry, err := findRecorded(readLedger(r.d.ledgerDir), name)
	if err != nil || entry.Seat != "claude" {
		return -1
	}
	path, err := transcriptPath(entry)
	if err != nil {
		return -1
	}
	info, err := os.Stat(path)
	if err != nil {
		return -1
	}
	return info.Size()
}

// watch sends each event look finds until the link ends.
func (r *remoteMCP) watch(ctx context.Context, send func(context.Context, any) error) {
	defer r.d.guard("remote MCP watch")
	w := newSeatWatch(r)
	ticker := time.NewTicker(mcpWatchEvery)
	defer ticker.Stop()
	for {
		for _, event := range w.look() {
			if err := send(ctx, event); err != nil {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
