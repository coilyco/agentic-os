package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTranscriptStoreNamesAClaudeFileAndARefusalBesideItsSeat(t *testing.T) {
	home := t.TempDir()
	const conversation = "0f1e2d3c-4b5a-6978-8a9b-0c1d2e3f4a5b"
	dir := filepath.Join(home, ".claude", "projects", "-work-demo")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, conversation+".jsonl")
	if err := os.WriteFile(want, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	claude := ledgerEntry{Name: "eng-platform-a-1", Role: "eng-platform", Seat: "claude", Cwd: "/work/demo", Home: home, Conversation: conversation, Started: time.Now()}
	other := ledgerEntry{Name: "eng-platform-b-2", Seat: "vim", Started: time.Now()}
	stores := transcriptStores([]ledgerEntry{claude, other})
	if len(stores) != 2 {
		t.Fatalf("one store per recorded seat, got %d", len(stores))
	}
	if stores[0].Kind != storeKindFile || stores[0].Path != want || stores[0].Reason != "" || stores[0].Cwd != "/work/demo" {
		t.Fatalf("a claude seat should name its jsonl, got %+v", stores[0])
	}
	if stores[1].Path != "" || stores[1].Reason != reasonUnsupportedSeat {
		t.Fatalf("a seat with no transcript should carry %q and no path, got %+v", reasonUnsupportedSeat, stores[1])
	}
}

func TestTranscriptStoreNamesTheGooseSessionTheReadUses(t *testing.T) {
	entry, _ := gooseFixtureDB(t)
	store, err := transcriptStoreOf(entry, nil)
	if err != nil {
		t.Fatal(err)
	}
	if store.Kind != storeKindSQLite || store.Session != "20260101_1" || store.Path != gooseDB(entry) {
		t.Fatalf("a goose seat should name its sessions.db and session, got %+v", store)
	}
}
