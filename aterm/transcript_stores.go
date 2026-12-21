package main

import (
	"fmt"
	"time"
)

// transcriptStore names the untransformed store a seat's harness wrote, for a scanner.
// A sqlite store is the whole database, and Session is the seat's own session in it.
type transcriptStore struct {
	Name    string     `json:"name"`
	Role    string     `json:"role,omitempty"`
	Seat    string     `json:"seat"`
	Cwd     string     `json:"cwd,omitempty"`
	Started time.Time  `json:"started"`
	Ended   *time.Time `json:"ended,omitempty"`
	Kind    string     `json:"kind,omitempty"`
	Path    string     `json:"path,omitempty"`
	Session string     `json:"session,omitempty"`
	// Reason says why no store was named, in the words the transcript read refuses with.
	Reason string `json:"reason,omitempty"`
	Error  string `json:"error,omitempty"`
}

const (
	storeKindFile   = "jsonl"
	storeKindSQLite = "sqlite"
)

// transcriptStoreOf finds one seat's store the way its transcript read does, so the two
// never disagree about which session is the seat's.
func transcriptStoreOf(entry ledgerEntry, all []ledgerEntry) (transcriptStore, error) {
	store := transcriptStore{Name: entry.Name, Role: entry.Role, Seat: entry.Seat, Cwd: entry.Cwd, Started: entry.Started, Ended: entry.Ended}
	var err error
	switch entry.Seat {
	case "claude":
		store.Kind = storeKindFile
		store.Path, err = transcriptPath(entry)
	case "codex":
		store.Kind = storeKindFile
		store.Path, err = codexRollout(entry, all)
	case "opencode":
		store.Kind, store.Path = storeKindSQLite, opencodeDB(entry)
		store.Session, err = opencodeSession(store.Path, entry, all)
	case "goose":
		store.Kind, store.Path = storeKindSQLite, gooseDB(entry)
		store.Session, err = gooseSession(store.Path, entry, all)
	default:
		err = withExit(exitUsage, fmt.Errorf("%s runs %q, which keeps no transcript treehouse reads: %w", entry.Name, entry.Seat, errUnsupportedHarness))
	}
	if err != nil {
		store.Kind, store.Path, store.Session = "", "", ""
		err = transcriptRefusal(err)
		store.Reason, store.Error = reasonFor(err), err.Error()
		return store, err
	}
	return store, nil
}

// transcriptStores names the store of every recorded seat, a refusal beside the seat it
// came from rather than a failure of the list.
func transcriptStores(recorded []ledgerEntry) []transcriptStore {
	stores := make([]transcriptStore, 0, len(recorded))
	for _, entry := range recorded {
		store, _ := transcriptStoreOf(entry, recorded)
		stores = append(stores, store)
	}
	return stores
}
