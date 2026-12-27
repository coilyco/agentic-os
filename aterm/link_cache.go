package main

// What the link resolver keeps between calls, so a transcript left on screen does not
// spend the connector's request budget (COI-4871). references/link-resolve.md.

import (
	"container/list"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	linkCacheMax    = 1000
	linkStoreFile   = "links-cache.json"
	linkStoreFormat = "aterm.links.v1"
)

// Variables so a test need not wait them out.
var (
	linkFresh      = 10 * time.Minute // an answer older than this is asked for again, behind the reply
	linkKeep       = 24 * time.Hour   // and past this one is not shown at all
	linkBackoff    = 30 * time.Second // the wait after a failure, doubling with each more
	linkBackoffMax = 15 * time.Minute
	// Not the whole Retry-After: Linear says an hour while its budget refills all along.
	linkPauseMax  = 5 * time.Minute
	linkSaveAfter = 5 * time.Second
	linkReport    = 10 * time.Minute
	linkNow       = time.Now
)

func backoff(failures int) time.Duration {
	wait := linkBackoff
	for i := 1; i < failures && wait < linkBackoffMax; i++ {
		wait *= 2
	}
	return min(wait, linkBackoffMax)
}

// linkEntry is one issue's last answer, and the call for it when one is out.
type linkEntry struct {
	at       string     // the source and the key
	result   linkResult // State is empty until the connector answers
	answered time.Time
	next     time.Time // not asked for again before this
	failures int
	flight   chan struct{}
}

func (e *linkEntry) answer(now time.Time) (linkResult, bool) {
	return e.result, e.result.State != "" && now.Sub(e.answered) < linkKeep
}

// linkCache holds the most recently asked entries. Its owner's lock guards it.
type linkCache struct {
	order *list.List
	held  map[string]*list.Element
}

func newLinkCache() *linkCache {
	return &linkCache{order: list.New(), held: map[string]*list.Element{}}
}

// entry finds or makes one, dropping the least recently asked past linkCacheMax.
func (c *linkCache) entry(at string) *linkEntry {
	if found := c.held[at]; found != nil {
		c.order.MoveToFront(found)
		return found.Value.(*linkEntry)
	}
	entry := &linkEntry{at: at}
	c.held[at] = c.order.PushFront(entry)
	for old := c.order.Back(); old != nil && c.order.Len() > linkCacheMax; {
		newer := old.Prev()
		if dropped := old.Value.(*linkEntry); dropped.flight == nil {
			c.order.Remove(old)
			delete(c.held, dropped.at)
		}
		old = newer
	}
	return entry
}

var retryAfterSaid = regexp.MustCompile(`"retryafter"\s*:\s*([0-9]+)`)

// rateLimit reports a connector turning a call away for its volume, and how long it
// asked to be left alone, zero when it did not say.
func rateLimit(said string) (time.Duration, bool) {
	lower := strings.ToLower(said)
	limited := false
	for _, words := range []string{"rate limit", "rate_limit", "ratelimited", "too many requests"} {
		limited = limited || strings.Contains(lower, words)
	}
	if !limited {
		return 0, false
	}
	var seconds int
	if found := retryAfterSaid.FindStringSubmatch(lower); found != nil {
		seconds, _ = strconv.Atoi(found[1])
	}
	return time.Duration(seconds) * time.Second, true
}

// throttleTransport notes a 429's Retry-After, which the MCP client's error drops. It
// holds the seconds plus one, so zero still means none was seen.
type throttleTransport struct {
	next http.RoundTripper
	seen *atomic.Int64
}

func (t throttleTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	reply, err := t.next.RoundTrip(req)
	if err == nil && reply.StatusCode == http.StatusTooManyRequests {
		seconds, _ := strconv.Atoi(reply.Header.Get("Retry-After"))
		t.seen.Store(int64(max(seconds, 0)) + 1)
	}
	return reply, err
}

// pause stops every call to a source. A rate limit and a dead connector are the
// source's own trouble, so asking for another issue would fare no better. mu is held.
func (r *linkResolver) pause(source *linkSource, asked time.Duration, says string) {
	now := linkNow()
	asked = min(asked, linkPauseMax)
	if now.Before(source.pausedUntil) {
		// Calls that were out together count as one strike.
		if until := now.Add(asked); until.After(source.pausedUntil) {
			source.pausedUntil = until
		}
		return
	}
	source.strikes++
	// Refused again, a source waits twice as long, up to linkBackoffMax.
	for i := 1; i < source.strikes && asked > 0 && asked < linkBackoffMax; i++ {
		asked *= 2
	}
	wait := min(max(backoff(source.strikes), asked), linkBackoffMax)
	source.pausedUntil, source.pausedSays = now.Add(wait), says
	r.logf("links: %s is %s, no calls for %s", source.config.Source, says, wait)
	r.dirty()
}

// report logs what was asked against what went out, at most once each linkReport. mu
// is held.
func (r *linkResolver) report() {
	if linkNow().Sub(r.reported) < linkReport {
		return
	}
	r.logf("links: since %s, %d refs asked and %d calls to the connector, %d turned away for volume",
		r.reported.UTC().Format(time.RFC3339), r.asked, r.called, r.refused)
	r.reported, r.asked, r.called, r.refused = linkNow(), 0, 0, 0
}

type linkStored struct {
	At       string     `json:"at"`
	Answered time.Time  `json:"answered"`
	Result   linkResult `json:"result"`
}

// linkStore is the snapshot, so a restart does not ask for everything at once.
type linkStore struct {
	Format  string               `json:"format"`
	Sources map[string]string    `json:"sources"` // each one's config, hashed
	Paused  map[string]time.Time `json:"paused,omitempty"`
	Entries []linkStored         `json:"entries"`
}

// mark changes when a source's connector does, so one account's answers never show
// under another's sign-in.
func (s *linkSource) mark() string {
	encoded, _ := json.Marshal(s.config)
	return fmt.Sprintf("%x", sha256.Sum256(encoded))[:16]
}

// keep loads the snapshot at path and writes later answers back to it.
func (r *linkResolver) keep(path string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.path = path
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var stored linkStore
	if err == nil {
		err = json.Unmarshal(raw, &stored)
	}
	if err != nil || stored.Format != linkStoreFormat {
		r.logf("links: %s is not read, so every ref is asked for again: %v", path, err)
		return
	}
	same := map[string]bool{}
	for _, source := range r.sources {
		name := source.config.Source
		if stored.Sources[name] == source.mark() {
			same[name], source.pausedSays = true, linkUnavailable
			// An older build could leave a pause far longer than any set here.
			if until := stored.Paused[name]; linkNow().Before(until) {
				if longest := linkNow().Add(linkBackoffMax); until.After(longest) {
					until = longest
				}
				source.pausedUntil, source.strikes = until, 1
			}
		}
	}
	// Oldest first in, so the most recently asked ends at the front.
	for i := len(stored.Entries) - 1; i >= 0; i-- {
		each := stored.Entries[i]
		name, _, _ := strings.Cut(each.At, " ")
		if same[name] && linkNow().Sub(each.Answered) < linkKeep {
			entry := r.cache.entry(each.At)
			entry.result, entry.answered, entry.next = each.Result, each.Answered, each.Answered.Add(linkFresh)
		}
	}
}

// dirty schedules one write for every change until it runs. mu is held.
func (r *linkResolver) dirty() {
	if r.path != "" && r.saving == nil {
		r.saving = time.AfterFunc(linkSaveAfter, r.save)
	}
}

// save writes the answers that are still true after a restart. A refusal is not one.
func (r *linkResolver) save() {
	r.saveMu.Lock()
	defer r.saveMu.Unlock()
	r.mu.Lock()
	path := r.path
	stored := linkStore{Format: linkStoreFormat, Sources: map[string]string{}, Paused: map[string]time.Time{}}
	for _, source := range r.sources {
		stored.Sources[source.config.Source] = source.mark()
		if linkNow().Before(source.pausedUntil) {
			stored.Paused[source.config.Source] = source.pausedUntil
		}
	}
	for element := r.cache.order.Front(); element != nil; element = element.Next() {
		entry := element.Value.(*linkEntry)
		if entry.result.State == linkOK || entry.result.State == linkNotFound {
			stored.Entries = append(stored.Entries, linkStored{At: entry.at, Answered: entry.answered, Result: entry.result})
		}
	}
	r.saving = nil
	r.mu.Unlock()
	if path == "" {
		return
	}
	encoded, err := json.Marshal(stored)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), 0o700)
	}
	if err == nil {
		err = writeFileAtomic(path, encoded, 0o600)
	}
	if err != nil {
		r.logf("links: the answers are not kept: %v", err)
	}
}
