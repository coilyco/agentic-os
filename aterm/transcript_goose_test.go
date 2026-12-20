package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// goose.sql is a goose 1.63.0 session with every id, path and model replaced, plus rows
// added by hand for a compaction, an extension call and a tool still running.
func gooseFixtureDB(t *testing.T) (ledgerEntry, func(string)) {
	t.Helper()
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 is not on PATH, so the real-database test cannot run")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".local", "share", "goose", "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	run := func(statements string) {
		command := exec.Command("sqlite3", filepath.Join(dir, "sessions.db"))
		command.Stdin = strings.NewReader(statements)
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("sqlite3: %v\n%s", err, out)
		}
	}
	run(`CREATE TABLE sessions (id TEXT PRIMARY KEY, working_dir TEXT, session_type TEXT, created_at TIMESTAMP,
  updated_at TIMESTAMP, total_tokens INTEGER, model_config_json TEXT, archived_at TIMESTAMP, parent_session_id TEXT);
CREATE TABLE messages (id INTEGER PRIMARY KEY, message_id TEXT, session_id TEXT, role TEXT, content_json TEXT,
  created_timestamp INTEGER, metadata_json TEXT);
` + transcriptFixture(t, "goose.sql"))
	return ledgerEntry{Name: "eng-platform-a-1111", Seat: "goose", Cwd: "/work/demo", Home: home, Started: time.Unix(1794000000-1, 0)}, run
}

func TestGooseTranscriptReadsTheSessionThePhoneShows(t *testing.T) {
	entry, _ := gooseFixtureDB(t)
	reply, err := transcriptOf(entry, nil, transcriptRequest{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	transcriptGolden(t, "goose.golden.json", reply)
}

func TestGooseTranscriptPagesAndHoldsTheCursorBeforeARunningTool(t *testing.T) {
	entry, run := gooseFixtureDB(t)
	full, err := gooseTranscript(entry, nil, transcriptRequest{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	again, err := gooseTranscript(entry, nil, transcriptRequest{Since: full.Cursor})
	if err != nil || len(again.Items) != 3 || again.Items[2].Tool.OK != nil {
		t.Fatalf("since the held cursor: %v %+v", err, again.Items)
	}
	run(`INSERT INTO messages VALUES (22, 'msg_22', '20260101_1', 'user', '[{"type":"toolResponse","id":"call_6",
"toolResult":{"status":"success","value":{"content":[{"type":"text","text":"ok"}],"structuredContent":{"exit_code":0},"isError":false}}}]',
1794000040, '{}');`)
	done, err := gooseTranscript(entry, nil, transcriptRequest{Since: full.Cursor})
	if err != nil || len(done.Items) != 3 || done.Items[2].Tool.OK == nil || !*done.Items[2].Tool.OK || done.Cursor == full.Cursor {
		t.Fatalf("the finished tool: %v %+v", err, done)
	}
	page, err := gooseTranscript(entry, nil, transcriptRequest{Limit: 4})
	if err != nil || !page.More || len(page.Items) == 0 {
		t.Fatalf("a short page: %v %+v", err, page)
	}
	older, err := gooseTranscript(entry, nil, transcriptRequest{Limit: 200, Before: page.Older})
	if err != nil || len(older.Items)+len(page.Items) != len(full.Items) {
		t.Fatalf("%d older and %d newer of %d: %v", len(older.Items), len(page.Items), len(full.Items), err)
	}
	// An older page's answers sit in messages after its last one.
	for _, item := range older.Items {
		if item.Tool != nil && item.Tool.OK == nil {
			t.Fatalf("an older page lost the answer to %s", item.ID)
		}
	}
	searched, err := allTranscriptItems(entry, nil)
	if err != nil || len(searched.items) != len(full.Items) {
		t.Fatalf("search reads %d of %d: %v", len(searched.items), len(full.Items), err)
	}
	if _, err := gooseTranscript(entry, nil, transcriptRequest{Since: "t:1:2); DROP TABLE messages; --"}); reasonFor(err) != reasonBadCursor {
		t.Fatalf("a made-up cursor: %v", err)
	}
}

func TestGooseSeatReportsItsContextTokens(t *testing.T) {
	entry, _ := gooseFixtureDB(t)
	s := &ptySession{seat: "goose"}
	view, _, err := s.readContext(entry, nil)
	if err != nil || view == nil || view.Tokens != 7712 || view.Window != 0 || view.Source != "goose" || view.Model != "model-test" {
		t.Fatalf("context: %v %+v", err, view)
	}
	if again, _, err := s.readContext(entry, nil); err != nil || again != nil {
		t.Fatalf("an unchanged database is not read again: %v %+v", err, again)
	}
}
