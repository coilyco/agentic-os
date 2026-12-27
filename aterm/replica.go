package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A replica set is keyed state a daemon and its mesh peers each hold (COI-5810). The
// larger stamp wins a key, a removal is a tombstone. See references/replica.md.
const (
	replicaFormat = "aterm.replica.v1"
	// maxReplicaValue is the most one entry's value holds, in encoded JSON bytes. It sits
	// well under maxFrame so an entry and its envelope fit one mesh frame.
	maxReplicaValue = 2 << 20
	// replicaClockSkew bounds how far a peer's stamp may pull this clock ahead, so one
	// host with a clock set to next year cannot make every later write here lose to it.
	replicaClockSkew = time.Hour
)

// replicaKeyShape is what a set's keys are made of. A key may become a path under a
// state directory (feedback), so it starts with a letter or digit and holds no "..".
var replicaKeyShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_./:@-]{0,159}$`)

type replicaKeyCheck struct{}

func (replicaKeyCheck) MatchString(key string) bool {
	return replicaKeyShape.MatchString(key) && !strings.Contains(key, "..") && !strings.Contains(key, "//")
}

var replicaKey replicaKeyCheck

// replicaClock issues stamps that order after every stamp it has seen. A stamp is
// "<unix ms>.<counter>.<replica>", zero-padded so strings compare as the stamps do.
type replicaClock struct {
	mu    sync.Mutex
	wall  int64
	count uint32
}

var defaultReplicaClock = &replicaClock{}

func replicaStamp(wall int64, count uint32, by string) string {
	return fmt.Sprintf("%013d.%06d.%s", wall, count, by)
}

// parseReplicaStamp reads a stamp, refusing one a peer made up.
func parseReplicaStamp(stamp string) (wall int64, count uint32, ok bool) {
	parts := strings.SplitN(stamp, ".", 3)
	if len(parts) != 3 || len(parts[0]) != 13 || len(parts[1]) != 6 || parts[2] == "" || len(stamp) > 96 {
		return 0, 0, false
	}
	w, err := strconv.ParseInt(parts[0], 10, 64)
	c, err2 := strconv.ParseUint(parts[1], 10, 32)
	return w, uint32(c), err == nil && err2 == nil && w >= 0
}

func (c *replicaClock) next(now time.Time, by string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ms := now.UnixMilli(); ms > c.wall {
		c.wall, c.count = ms, 0
	} else {
		c.count++
	}
	return replicaStamp(c.wall, c.count, by)
}

// observe moves the clock past a stamp taken from a peer.
func (c *replicaClock) observe(stamp string, now time.Time) {
	wall, count, ok := parseReplicaStamp(stamp)
	if !ok {
		return
	}
	if limit := now.Add(replicaClockSkew).UnixMilli(); wall > limit {
		wall, count = limit, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case wall > c.wall:
		c.wall, c.count = wall, count
	case wall == c.wall && count > c.count:
		c.count = count
	}
}

// replicaEntry is one key's newest word: a value, or its removal.
type replicaEntry struct {
	Key     string          `json:"key"`
	At      string          `json:"at"`
	Deleted bool            `json:"deleted,omitempty"`
	Value   json.RawMessage `json:"value,omitempty"`
}

type replicaFile struct {
	Format  string         `json:"format"`
	Set     string         `json:"set"`
	Entries []replicaEntry `json:"entries"`
}

// replicaSet is one named set and the file it persists in. The zero value keeps entries
// in memory under a process-wide clock, which is what a store tested alone gets.
type replicaSet struct {
	name  string
	clock *replicaClock
	// by names this replica in the stamps it writes. Empty reads as "local".
	by func() string
	// tombstones is how many removals the set keeps, the oldest dropped first. Zero keeps
	// them all, which a key that is never reused needs (a hosted page's id).
	tombstones int

	// local runs after this daemon changes the set, and remote after a peer's entries
	// changed it, each outside the lock. Either may be nil.
	local, remote func([]replicaEntry)

	mu      sync.Mutex
	path    string
	entries map[string]replicaEntry
}

func (s *replicaSet) stamp(now time.Time) string {
	clock, by := s.clock, "local"
	if clock == nil {
		clock = defaultReplicaClock
	}
	if s.by != nil && s.by() != "" {
		by = s.by()
	}
	return clock.next(now, by)
}

// load reads the set's file. A missing one is an empty set, and one of another format is
// an error that leaves the set empty.
func (s *replicaSet) load(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.path, s.entries = path, map[string]replicaEntry{}
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var file replicaFile
	if err := json.Unmarshal(raw, &file); err != nil || file.Format != replicaFormat {
		return fmt.Errorf("%s is not an %s record", path, replicaFormat)
	}
	clock := s.clock
	if clock == nil {
		clock = defaultReplicaClock
	}
	for _, each := range file.Entries {
		if _, ok := s.acceptable(each); ok {
			s.entries[each.Key] = each
			clock.observe(each.At, time.Now())
		}
	}
	return nil
}

// acceptable is whether an entry from disk or a peer may be held: a clean key, a stamp
// that parses, a value in bounds, and no value on a removal.
func (s *replicaSet) acceptable(each replicaEntry) (replicaEntry, bool) {
	if !replicaKey.MatchString(each.Key) {
		return each, false
	}
	if _, _, ok := parseReplicaStamp(each.At); !ok {
		return each, false
	}
	if each.Deleted {
		each.Value = nil
		return each, true
	}
	return each, len(each.Value) > 0 && len(each.Value) <= maxReplicaValue && json.Valid(each.Value)
}

// kept writes the set and installs it. A write that fails leaves the set as it was, so
// a change the caller was told failed is not shown either. Caller holds mu.
func (s *replicaSet) kept(next map[string]replicaEntry) error {
	if s.path != "" {
		encoded, err := json.Marshal(replicaFile{Format: replicaFormat, Set: s.name, Entries: sortedEntries(next)})
		if err == nil {
			err = os.MkdirAll(filepath.Dir(s.path), 0o700)
		}
		if err == nil {
			err = writeFileAtomic(s.path, encoded, 0o600)
		}
		if err != nil {
			return fmt.Errorf("could not keep the %s set: %w", s.name, err)
		}
	}
	s.entries = next
	return nil
}

func sortedEntries(set map[string]replicaEntry) []replicaEntry {
	out := make([]replicaEntry, 0, len(set))
	for _, each := range set {
		out = append(out, each)
	}
	slices.SortFunc(out, func(a, b replicaEntry) int { return strings.Compare(a.At, b.At) })
	return out
}

func (s *replicaSet) copyLocked() map[string]replicaEntry {
	next := make(map[string]replicaEntry, len(s.entries)+1)
	for key, each := range s.entries {
		next[key] = each
	}
	return next
}

// trimLocked drops the oldest removals past the set's limit.
func (s *replicaSet) trimLocked(set map[string]replicaEntry) {
	if s.tombstones <= 0 {
		return
	}
	var gone []replicaEntry
	for _, each := range set {
		if each.Deleted {
			gone = append(gone, each)
		}
	}
	if over := len(gone) - s.tombstones; over > 0 {
		slices.SortFunc(gone, func(a, b replicaEntry) int { return strings.Compare(a.At, b.At) })
		for _, each := range gone[:over] {
			delete(set, each.Key)
		}
	}
}

// put sets one key and tells the peers. The stamp is made here, after anything a peer
// told this clock, so it wins over every entry this replica has seen.
func (s *replicaSet) put(key string, value json.RawMessage) (replicaEntry, error) {
	if !replicaKey.MatchString(key) || len(value) == 0 || len(value) > maxReplicaValue || !json.Valid(value) {
		return replicaEntry{}, fmt.Errorf("the %s set takes a key of letters, digits and _./:@- and a JSON value of at most %d bytes", s.name, maxReplicaValue)
	}
	return s.write(replicaEntry{Key: key, Value: value})
}

// remove tombstones one key, and reports false for one this set holds no live entry for.
func (s *replicaSet) remove(key string) (replicaEntry, bool, error) {
	s.mu.Lock()
	held, ok := s.entries[key]
	s.mu.Unlock()
	if !ok || held.Deleted {
		return replicaEntry{}, false, nil
	}
	entry, err := s.write(replicaEntry{Key: key, Deleted: true})
	return entry, err == nil, err
}

func (s *replicaSet) write(entry replicaEntry) (replicaEntry, error) {
	s.mu.Lock()
	if s.entries == nil {
		s.entries = map[string]replicaEntry{}
	}
	entry.At = s.stamp(time.Now())
	next := s.copyLocked()
	next[entry.Key] = entry
	s.trimLocked(next)
	err := s.kept(next)
	s.mu.Unlock()
	if err != nil {
		return replicaEntry{}, err
	}
	if s.local != nil {
		s.local([]replicaEntry{entry})
	}
	return entry, nil
}

// get is the live value of a key.
func (s *replicaSet) get(key string) (json.RawMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, ok := s.entries[key]
	return held.Value, ok && !held.Deleted
}

// live is every entry that holds a value, oldest stamp first.
func (s *replicaSet) live() []replicaEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []replicaEntry
	for _, each := range sortedEntries(s.entries) {
		if !each.Deleted {
			out = append(out, each)
		}
	}
	return out
}

// have is each key's stamp, which is what a peer needs to say what this set lacks.
func (s *replicaSet) have() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]string, len(s.entries))
	for key, each := range s.entries {
		out[key] = each.At
	}
	return out
}

// diff splits against a peer's stamps: what it lacks or holds older, and the keys it
// holds newer. Entries come oldest first, so a batch cut short still moves the set on.
func (s *replicaSet) diff(theirs map[string]string) (give []replicaEntry, want []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, each := range sortedEntries(s.entries) {
		if at, ok := theirs[each.Key]; !ok || at < each.At {
			give = append(give, each)
		}
	}
	for key, at := range theirs {
		if held, ok := s.entries[key]; !ok || held.At < at {
			want = append(want, key)
		}
	}
	slices.Sort(want)
	return give, want
}

// entries returns the named keys' entries, for answering a want.
func (s *replicaSet) entriesFor(keys []string) []replicaEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []replicaEntry
	for _, key := range keys {
		if held, ok := s.entries[key]; ok {
			out = append(out, held)
		}
	}
	return out
}

// merge takes a peer's entries, the larger stamp winning each key, and returns what
// changed. An entry that fails acceptable is skipped, so it holds back none of the rest.
func (s *replicaSet) merge(incoming []replicaEntry) ([]replicaEntry, error) {
	now := time.Now()
	clock := s.clock
	if clock == nil {
		clock = defaultReplicaClock
	}
	s.mu.Lock()
	if s.entries == nil {
		s.entries = map[string]replicaEntry{}
	}
	next := s.copyLocked()
	var changed []replicaEntry
	for _, each := range incoming {
		each, ok := s.acceptable(each)
		if !ok {
			continue
		}
		clock.observe(each.At, now)
		if held, present := next[each.Key]; !present || held.At < each.At {
			next[each.Key] = each
			changed = append(changed, each)
		}
	}
	if len(changed) == 0 {
		s.mu.Unlock()
		return nil, nil
	}
	s.trimLocked(next)
	err := s.kept(next)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if s.remote != nil {
		s.remote(changed)
	}
	return changed, nil
}
