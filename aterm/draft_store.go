package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// The drafts stashed out of seats' boxes, kept until a person restores or discards
// them (COI-5489). See .agents/skills/tooling-aterm-client/references/draft-stash.md.
const (
	draftsFile   = "drafts.json"
	draftsFormat = "aterm.drafts.v1"
	// maxStashedDrafts bounds the set as notes are bounded, the oldest going first.
	maxStashedDrafts = 64
)

// stashedDraft is one draft as the store and the operator's client hold it. It holds
// the person's words, so it never leaves the host and no seat is answered with it.
type stashedDraft struct {
	ID       string `json:"id"`
	Session  string `json:"session"`
	Role     string `json:"role"`
	Identity string `json:"identity"`
	Seat     string `json:"seat"`
	Host     string `json:"host"`
	// Started is the session's own start, since a name is reused, and Ref its hash.
	Started   time.Time `json:"started"`
	Ref       string    `json:"ref"`
	TypedAt   time.Time `json:"typed_at"`
	StashedAt time.Time `json:"stashed_at"`
	// By is the seat that stashed it, "auto", or "operator".
	By   string `json:"by"`
	Text string `json:"text"`
	// Typed is every character the daemon saw typed, kept when it is not what Text says.
	Typed string `json:"typed,omitempty"`
	// Seen is set once the person put the line about an automatic stash away.
	Seen bool `json:"seen,omitempty"`
}

type draftsDocument struct {
	Format string         `json:"format"`
	Drafts []stashedDraft `json:"drafts"`
}

// draftStore holds the stash, oldest first, and the file it persists in. An empty
// path keeps it in memory.
type draftStore struct {
	mu     sync.Mutex
	path   string
	drafts []stashedDraft
}

func (s *draftStore) load(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.path, s.drafts = path, nil
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var document draftsDocument
	if err := json.Unmarshal(raw, &document); err != nil || document.Format != draftsFormat {
		// Writing over a file this cannot read would delete what it holds.
		s.path = ""
		kept := path + ".unread"
		if renamed := os.Rename(path, kept); renamed == nil {
			s.path = path
		}
		return fmt.Errorf("%s is not an %s record, so it was kept as %s", path, draftsFormat, kept)
	}
	s.drafts = document.Drafts
	return nil
}

// replace writes next, then holds it, so a failed write changes nothing. Caller holds mu.
func (s *draftStore) replace(next []stashedDraft) error {
	if s.path != "" {
		encoded, err := json.Marshal(draftsDocument{Format: draftsFormat, Drafts: next})
		if err == nil {
			err = os.MkdirAll(filepath.Dir(s.path), 0o700)
		}
		if err == nil {
			err = writeFileAtomic(s.path, encoded, 0o600)
		}
		if err != nil {
			return fmt.Errorf("could not keep the stashed drafts: %w", err)
		}
	}
	s.drafts = next
	return nil
}

func (s *draftStore) add(draft stashedDraft) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := append(slices.Clone(s.drafts), draft)
	if over := len(next) - maxStashedDrafts; over > 0 {
		next = next[over:]
	}
	return s.replace(next)
}

func (s *draftStore) get(id string) (stashedDraft, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, each := range s.drafts {
		if each.ID == id {
			return each, true
		}
	}
	return stashedDraft{}, false
}

func (s *draftStore) remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.replace(slices.DeleteFunc(slices.Clone(s.drafts), func(d stashedDraft) bool { return d.ID == id }))
}

func (s *draftStore) markSeen(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := slices.Clone(s.drafts)
	for index := range next {
		if next[index].ID == id {
			next[index].Seen = true
		}
	}
	return s.replace(next)
}

// newestFirst is the order a client draws them in.
func (s *draftStore) newestFirst() []stashedDraft {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.drafts)
	slices.Reverse(out)
	if out == nil {
		out = []stashedDraft{}
	}
	return out
}
