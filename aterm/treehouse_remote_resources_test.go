package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const resourceConversation = "5d0f1c2e-1111-4222-8333-944455556666"

func turn(role, text string) string {
	return fmt.Sprintf(`{"type":%q,"timestamp":"2026-12-27T10:00:00Z","message":{"content":[{"type":"text","text":%q}]}}`, role, text)
}

// resourceRig is a brokered daemon offering scratch-seat to remote calls, whose ledger
// says a claude seat with a transcript under home, and whose broker may read mcp-event.
func resourceRig(t *testing.T, brokerReadsEvents bool, lines ...string) (*brokeredRig, *websocket.Conn, string) {
	t.Helper()
	r := prepareBrokeredRig(t, time.Hour)
	home := t.TempDir()
	ledger := t.TempDir()
	if err := writeLedger(ledger, ledgerEntry{Name: "scratch-seat", Role: "scratch", Seat: "claude", Conversation: resourceConversation,
		Started: time.Now().UTC(), Dirs: map[string]string{"CLAUDE_CONFIG_DIR": filepath.Join(home, ".claude")}}); err != nil {
		t.Fatal(err)
	}
	seatTranscript(t, home, resourceConversation, lines...)
	r.d.ledgerDir = ledger
	if brokerReadsEvents {
		r.b.features = append(r.b.features, mcpEventFeature)
	}
	o := r.options()
	o.RemoteSeats = []string{"scratch-seat"}
	r.d.startTreehouse(r.ctx, o)
	var ws *websocket.Conn
	select {
	case ws = <-r.b.up:
	case <-time.After(10 * time.Second):
		t.Fatal("the daemon never registered with the broker")
	}
	r.b.up <- ws
	return r, ws, filepath.Join(home, ".claude", "projects", "-some-project", resourceConversation+".jsonl")
}

type transcriptAnswer struct {
	Offset  int `json:"offset"`
	Next    int `json:"next"`
	End     bool
	Entries []transcriptEntry `json:"entries"`
}

// Acceptance (COI-5894): a transcript is read from an offset, a page at a time, and a
// tool result or sub-agent line is not the seat's talk.
func TestAnOpenedSeatsTranscriptReadsFromAnOffset(t *testing.T) {
	tool := `{"type":"user","message":{"content":[{"type":"tool_result","content":"ls output"}]}}`
	side := `{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"a sub-agent"}]}}`
	r, ws, _ := resourceRig(t, true, turn("user", "start the walk test"), tool, side, turn("assistant", "started"), `{"type":"user","message":{"content":"plain string"}}`)
	scratchSeat(t, r.d)
	token := r.mcpToken(t, nil)
	read := func(offset, limit int) (mcpAnswer, transcriptAnswer) {
		call := brokerMsg{Type: "treehouse.reg.mcp-call.v1", Call: fmt.Sprintf("r%d", offset), Token: token, Tool: "read_transcript", To: "scratch-seat", Offset: offset, Limit: limit}
		if err := r.b.write(ws, call); err != nil {
			t.Fatal(err)
		}
		var got mcpAnswer
		select {
		case raw := <-r.b.mcpResults:
			_ = json.Unmarshal(raw, &got)
		case <-time.After(10 * time.Second):
			t.Fatalf("no answer:\n%s", r.logs.String())
		}
		var page transcriptAnswer
		_ = json.Unmarshal([]byte(got.Text), &page)
		return got, page
	}
	got, page := read(0, 2)
	if !got.OK || page.Next != 2 || page.End || len(page.Entries) != 2 || page.Entries[0].Text != "start the walk test" || page.Entries[1].Role != "assistant" {
		t.Fatalf("the first page: %+v %s", got, got.Text)
	}
	got, page = read(page.Next, 10)
	if !got.OK || page.Offset != 2 || page.Next != 3 || len(page.Entries) != 1 || page.Entries[0].Text != "plain string" || !strings.Contains(got.Text, `"end":true`) {
		t.Fatalf("the rest: %+v", got)
	}
	if got, page = read(99, 5); !got.OK || len(page.Entries) != 0 || page.Next != 3 {
		t.Fatalf("past the end reads nothing and stays at the end: %s", got.Text)
	}
	if strings.Contains(r.logs.String(), "start the walk test") || strings.Contains(r.logs.String(), token) {
		t.Fatalf("a transcript line or the token reached the log:\n%s", r.logs.String())
	}
}

// rewrite changes the seat's one ledger record in place, as a restart under the same name
// would not: a reused name keeps its first record, which the daemon reads everywhere.
func rewrite(t *testing.T, r *brokeredRig, edit func(*ledgerEntry)) {
	t.Helper()
	entries := readLedger(r.d.ledgerDir)
	if len(entries) != 1 {
		t.Fatalf("one record expected: %+v", entries)
	}
	edit(&entries[0])
	if err := writeLedger(r.d.ledgerDir, entries[0]); err != nil {
		t.Fatal(err)
	}
}

// A seat the ledger says is not claude has no transcript served, and the answer never
// carries a path of this machine.
func TestATranscriptReadRefusesAHarnessItCannotReadAndNamesNoPath(t *testing.T) {
	r, ws, path := resourceRig(t, true, turn("user", "x"))
	scratchSeat(t, r.d)
	rewrite(t, r, func(e *ledgerEntry) { e.Seat = "codex" })
	got := r.call(t, ws, "c1", r.mcpToken(t, nil), "read_transcript", "scratch-seat", "")
	if got.OK || !strings.Contains(got.Text, "codex") {
		t.Fatalf("a codex seat: %+v", got)
	}
	rewrite(t, r, func(e *ledgerEntry) { e.Seat = "claude" })
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	got = r.call(t, ws, "c2", r.mcpToken(t, nil), "read_transcript", "scratch-seat", "")
	if got.OK || strings.Contains(got.Text, "/") {
		t.Fatalf("a missing transcript must name no path: %+v", got)
	}
}

func TestAPageFitsOneAnswerAndCutsAnEntryTooLongForIt(t *testing.T) {
	long := strings.Repeat("é<", 2000)
	turns := []transcriptEntry{{Role: "user", Text: "short"}, {Role: "assistant", Text: long}, {Role: "user", Text: long}, {Role: "assistant", Text: "last"}}
	page := pageOf(turns, 0, 200)
	raw, _ := json.Marshal(page)
	if len(raw) > 3800 || page.Next < 1 || page.Next > len(turns) || page.End == (page.Next < len(turns)) {
		t.Fatalf("a page of %d bytes, next %d, end %v", len(raw), page.Next, page.End)
	}
	if !page.Entries[1].Cut || page.Entries[0].Cut {
		t.Fatalf("only the long entry is cut: %+v", page.Entries)
	}
	seen := page.Next
	for guard := 0; !page.End && guard < 10; guard++ {
		page = pageOf(turns, page.Next, 200)
		raw, _ = json.Marshal(page)
		if len(raw) > 3800 || page.Next <= seen {
			t.Fatalf("every page must fit and move on: %d bytes, next %d after %d", len(raw), page.Next, seen)
		}
		seen = page.Next
	}
	if seen != len(turns) {
		t.Fatalf("reading on reaches the end: %d of %d", seen, len(turns))
	}
}

// The watcher sends the seat list first, then one event for each seat whose transcript
// grew, and nothing for a seat it has only just met.
func TestTheSeatWatchSaysWhatMovedAndNothingElse(t *testing.T) {
	r, _, path := resourceRig(t, true, turn("user", "one"))
	scratchSeat(t, r.d)
	w := newSeatWatch(&remoteMCP{d: r.d, seats: []string{"scratch-seat"}})
	first := w.look()
	if len(first) != 1 {
		t.Fatalf("the first look sends the list and no change: %+v", first)
	}
	if seats, ok := first[0].(mcpSeatsEvent); !ok || seats.Kind != "seats" || len(seats.Seats) != 1 || seats.Seats[0].Name != "scratch-seat" || seats.Seats[0].Role != "scratch" {
		t.Fatalf("the seat list: %+v", first[0])
	}
	if again := w.look(); len(again) != 0 {
		t.Fatalf("nothing moved: %+v", again)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(f, turn("assistant", "two"))
	f.Close()
	moved := w.look()
	if len(moved) != 1 || moved[0] != (mcpChangeEvent{Type: mcpEventType, Kind: "transcript", Seat: "scratch-seat"}) {
		t.Fatalf("the transcript grew: %+v", moved)
	}
	r.d.mu.Lock()
	delete(r.d.sessions, "scratch-seat")
	r.d.mu.Unlock()
	left := w.look()
	if len(left) != 1 || len(left[0].(mcpSeatsEvent).Seats) != 0 {
		t.Fatalf("a seat that ended leaves the list: %+v", left)
	}
}

// A broker that lists mcp-event is sent the seat list and what moves, and one that does
// not is sent nothing it would close the link on.
func TestTheDaemonSendsSeatEventsOnlyToABrokerThatReadsThem(t *testing.T) {
	old := mcpWatchEvery
	mcpWatchEvery = 20 * time.Millisecond
	t.Cleanup(func() { mcpWatchEvery = old })
	r, _, path := resourceRig(t, true, turn("user", "one"))
	scratchSeat(t, r.d)
	var raw []byte
	for listed := false; !listed; {
		select {
		case raw = <-r.b.mcpEvents:
		case <-time.After(10 * time.Second):
			t.Fatalf("no seat list naming the seat reached the broker:\n%s", r.logs.String())
		}
		var seats struct {
			Type, Kind string
			Seats      []mcpSeatInfo
		}
		if err := json.Unmarshal(raw, &seats); err != nil || seats.Type != mcpEventType {
			t.Fatalf("an event: %s", raw)
		}
		listed = seats.Kind == "seats" && slices.ContainsFunc(seats.Seats, func(s mcpSeatInfo) bool { return s.Name == "scratch-seat" && s.Role == "scratch" })
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	fmt.Fprintln(f, turn("assistant", "two"))
	f.Close()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case raw = <-r.b.mcpEvents:
			if strings.Contains(string(raw), `"kind":"transcript"`) && strings.Contains(string(raw), `"seat":"scratch-seat"`) {
				return
			}
		case <-deadline:
			t.Fatal("the transcript event never reached the broker")
		}
	}
}

func TestADaemonNeverSendsEventsToABrokerThatDoesNotReadThem(t *testing.T) {
	old := mcpWatchEvery
	mcpWatchEvery = 20 * time.Millisecond
	t.Cleanup(func() { mcpWatchEvery = old })
	r, _, _ := resourceRig(t, false, turn("user", "one"))
	scratchSeat(t, r.d)
	select {
	case raw := <-r.b.mcpEvents:
		t.Fatalf("an older broker was sent an event: %s", raw)
	case <-time.After(500 * time.Millisecond):
	}
}
