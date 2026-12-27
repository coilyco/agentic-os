package main

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// pageStoreFeature is in welcome only on a durable daemon, which hosts pages with an
// answer store. See the tooling-aterm-client skill, references/page-store.md.
const pageStoreFeature = "page-store"

const (
	originTreehouse = "treehouse"
	originClaude    = "claude.ai"

	reasonNotDurable    = "not_durable"
	reasonLocked        = "locked"
	reasonBadKey        = "bad_key"
	reasonStoreFull     = "store_full"
	reasonStoreConflict = "store_conflict"
	reasonRateLimited   = "rate_limited"

	byPerson = "person"
	bySeat   = "seat"

	maxStoreKeys       = 256
	maxStoreValue      = 64 << 10
	maxStoreBytes      = 1 << 20
	maxStoreTombstones = 256
	maxStoreWrites     = 10
	// maxArtifactFrame leaves room under maxFrame for the frame around the view.
	maxArtifactFrame = maxFrame - 64<<10
)

// answerNoticeDelay groups a person's writes to one page into one inbox notice.
var answerNoticeDelay = 5 * time.Second

var (
	storeKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	hostedPageID    = regexp.MustCompile(`^pg_[a-z2-7]{20}$`)
	pageIDEncoding  = base32.StdEncoding.WithPadding(base32.NoPadding)
)

// storeEntry is one key, contract treehouse.frame.page-store.v1. A null value is a
// deletion, kept as a tombstone so a since_rev read can report it.
type storeEntry struct {
	Key       string          `json:"key"`
	Value     json.RawMessage `json:"value"`
	Rev       int64           `json:"rev"`
	UpdatedAt time.Time       `json:"updated_at"`
	By        string          `json:"by"`
}

func (e storeEntry) deleted() bool { return isJSONNull(e.Value) }

// pageStore is one page's answers. Floor is the newest tombstone rev dropped, below
// which a since_rev read can no longer be a delta.
type pageStore struct {
	Rev     int64                 `json:"rev"`
	Floor   int64                 `json:"floor"`
	Entries map[string]storeEntry `json:"entries"`
	writes  []time.Time
	notice  *answerNotice
	decided *answerNotice
}

type answerNotice struct {
	keys  map[string]bool
	timer *time.Timer
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}

func mintPageID() string {
	var b [13]byte
	_, _ = rand.Read(b[:])
	return "pg_" + strings.ToLower(pageIDEncoding.EncodeToString(b[:]))[:20]
}

func (d *daemon) storeFile(id string) string {
	return filepath.Join(d.artifactDir, "stores", id+".json")
}

// requireDurable is the host-kind gate on hosting and stores (COI-3767).
func (d *daemon) requireDurable() error {
	if d.hostKind() != hostDurable {
		return withReason(reasonNotDurable, fmt.Errorf("this host is %s, and only a durable host keeps pages with an answer store. "+
			"publish_page sends a page to the shared pages host instead", d.hostKind()))
	}
	return nil
}

// checkArtifactSize refuses a view whose frame would pass the broker's 4 MiB read.
func checkArtifactSize(view *artifactView) error {
	encoded, err := encodeJSON(frame{Type: "artifact", Artifact: view})
	if err != nil {
		return err
	}
	if len(encoded) > maxArtifactFrame {
		return withReason(reasonTooLarge, fmt.Errorf("the page encodes to %d bytes, over the %d a frame carries", len(encoded), maxArtifactFrame))
	}
	return nil
}

// pageHost hosts a page on this daemon with an answer store, minting its id, or
// replaces one in place by id and keeps its store.
func (d *daemon) pageHost(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, errors.New("treehouse page speaks for a session treehouse launched, and this token names no live one"))
	}
	if err := d.requireDurable(); err != nil {
		return err
	}
	if err := checkArtifactTitle(message.Title); err != nil {
		return err
	}
	source, err := hostedSource(s, message)
	if err != nil {
		return err
	}
	return d.hostSource(cl, s, message, source, pageForm{})
}

// hostedSource is a page_host's page: the html it carries, or the file it names.
func hostedSource(s *ptySession, message frame) (string, error) {
	switch {
	case (message.HTML == "") == (message.Path == ""):
		return "", withExit(exitUsage, errors.New("give source or html, one of the two"))
	case len(message.HTML) > maxArtifactBytes:
		return "", withReason(reasonTooLarge, fmt.Errorf("the html is over %d bytes", maxArtifactBytes))
	case message.HTML != "":
		return message.HTML, nil
	}
	return readArtifactSource(s, message.Path)
}

// pageAsk hosts a question page: the daemon renders the form itself, so the seat's
// strings are the only thing of its own on the page (COI-5275).
func (d *daemon) pageAsk(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, errors.New("treehouse page speaks for a session treehouse launched, and this token names no live one"))
	}
	if err := d.requireDurable(); err != nil {
		return err
	}
	if err := checkArtifactTitle(message.Title); err != nil {
		return err
	}
	form, err := questionFormFrom(message.Form)
	if err != nil {
		return withExit(exitUsage, err)
	}
	return d.hostSource(cl, s, message, form.render(message.Title), pageForm{questions: len(form.Questions)})
}

// pageForm is what the daemon keeps of a page it rendered, zero for a seat's own.
type pageForm struct {
	questions int
	typed     *typedPage
}

// hostSource keeps one page's source, new or replacing, and tells the clients. A
// page_host carries or names it, and page_ask and page_typed render it.
func (d *daemon) hostSource(cl *client, s *ptySession, message frame, source string, form pageForm) error {
	if d.leaksToken([]pageFile{{data: []byte(source)}}) {
		return withReason(reasonSecretInPage, errors.New("the page holds a session token, so it is not hosted"))
	}
	id := message.PageID
	if id != "" && !hostedPageID.MatchString(id) {
		return withReason(reasonNoArtifact, fmt.Errorf("%q is not a hosted page id", id))
	}
	entry := &artifactEntry{
		artifactView: artifactView{Origin: originTreehouse, Title: message.Title, Standing: message.Standing, HTML: source, UpdatedAt: pageStamp(time.Now())},
		Owner:        s.name, Started: s.started, Role: s.role, Questions: form.questions, Typed: form.typed,
	}
	if message.Waiting != nil {
		entry.Waiting = *message.Waiting
	}
	if err := checkArtifactSize(&entry.artifactView); err != nil {
		return err
	}
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	var earlier *artifactEntry
	if id != "" {
		earlier = d.apps.artifacts[id]
		if earlier == nil || earlier.Origin != originTreehouse {
			return withReason(reasonNoArtifact, fmt.Errorf("no hosted page %q", id))
		}
		if !earlier.managedBy(s) {
			return withReason(reasonArtifactOwned, errors.New("another live seat hosts this page"))
		}
		entry.Role = earlier.Role
	} else {
		id = mintPageID()
	}
	entry.ID = id
	if store := d.storeLocked(id); store != nil {
		if (form.questions > 0 || form.typed != nil) && earlier != nil {
			store.stopWindow()
			d.clearAnswersLocked(id, store)
		}
		entry.StoreRev = store.Rev
	}
	given, err := d.artifactRoomLocked(entry, s)
	if err != nil {
		return err
	}
	displaced := d.displaceLocked(entry, given)
	if d.apps.artifacts == nil {
		d.apps.artifacts = map[string]*artifactEntry{}
	}
	d.apps.artifacts[id] = entry
	d.persistArtifact(entry)
	d.apps.emit(frame{Type: "artifact", Session: entry.Owner, Artifact: &entry.artifactView})
	d.logf("%s hosted page %s, shown to %d clients", s.name, id, len(d.apps.watchers))
	if entry.Waiting && (earlier == nil || !earlier.Waiting) {
		d.restoreDismissed(entry.ID)
		d.notifyArtifactWaiting(s, entry.Title)
	}
	return cl.c.write(frame{Type: "page_hosted", ID: message.ID, Session: s.name, PageID: id, Delivered: len(d.apps.watchers), URL: d.hostedAddress(id), Text: displaced})
}

// hostedAddress is the account route that renders a page and takes answers, empty without
// a client address or a Treehouse id. Docs: tooling-aterm-client references/page-open.md.
func (d *daemon) hostedAddress(page string) string {
	if d.daemonID() == "" {
		return ""
	}
	return pageAddress(d.pageLink, page)
}

// pageFind says whether this daemon keeps a hosted page (COI-5509), or removed it. A
// locked device may ask: the reply is two bits about an id the caller holds.
func (d *daemon) pageFind(cl *client, message frame) error {
	if !pageIDPattern.MatchString(message.PageID) {
		return withExit(exitUsage, errors.New("a page id is pg_ and 20 lowercase base32 characters"))
	}
	d.apps.mu.Lock()
	entry := d.apps.artifacts[message.PageID]
	held := entry != nil && entry.Origin == originTreehouse
	d.apps.mu.Unlock()
	return cl.c.write(frame{Type: "page_found", ID: message.ID, PageID: message.PageID, Held: held, Gone: !held && d.wasRemoved(message.PageID)})
}

// clearAnswersLocked tombstones every answer but the owner's replies, since a new form's
// question 1 is not the old one's. Caller holds apps.mu.
func (d *daemon) clearAnswersLocked(id string, store *pageStore) {
	var gone []storeEntry
	now := time.Now().UTC()
	for key, entry := range store.Entries {
		if entry.deleted() || strings.HasPrefix(key, replyKeyPrefix) {
			continue
		}
		store.Rev++
		entry = storeEntry{Key: key, Value: json.RawMessage("null"), Rev: store.Rev, UpdatedAt: now, By: bySeat}
		store.Entries[key] = entry
		gone = append(gone, entry)
	}
	if len(gone) == 0 {
		return
	}
	slices.SortFunc(gone, func(a, b storeEntry) int { return int(a.Rev - b.Rev) })
	store.pruneTombstones()
	d.persistStore(id, store)
	d.apps.emit(frame{Type: "page_store_changed", ArtifactID: id, Rev: store.Rev, Entries: gone})
}

// storeLocked loads a page's store from disk on first use. Caller holds apps.mu.
func (d *daemon) storeLocked(id string) *pageStore {
	if store := d.apps.stores[id]; store != nil {
		return store
	}
	store := &pageStore{Entries: map[string]storeEntry{}}
	if d.artifactDir != "" {
		if raw, err := os.ReadFile(d.storeFile(id)); err == nil {
			if err := json.Unmarshal(raw, store); err != nil || store.Entries == nil {
				d.logf("left the store of %s unread, it does not parse", id)
				store = &pageStore{Entries: map[string]storeEntry{}}
			}
		}
	}
	if d.apps.stores == nil {
		d.apps.stores = map[string]*pageStore{}
	}
	d.apps.stores[id] = store
	return store
}

func (d *daemon) persistStore(id string, store *pageStore) {
	if d.artifactDir == "" {
		return
	}
	encoded, err := json.Marshal(store)
	dir := filepath.Dir(d.storeFile(id))
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	if err == nil {
		temporary := d.storeFile(id) + ".tmp"
		if err = os.WriteFile(temporary, encoded, 0o600); err == nil {
			err = os.Rename(temporary, d.storeFile(id))
		}
	}
	if err != nil {
		d.logf("could not keep the store of %s: %v", id, err)
	}
}

// dropStoreLocked deletes a page's store with the page. Caller holds apps.mu.
func (d *daemon) dropStoreLocked(id string) {
	if store := d.apps.stores[id]; store != nil {
		if store.notice != nil {
			store.notice.timer.Stop()
		}
		store.stopWindow()
	}
	delete(d.apps.stores, id)
	if d.artifactDir != "" {
		_ = os.Remove(d.storeFile(id))
	}
}

// hostedLocked is a hosted page by id, or the refusal a store frame gets.
func (d *daemon) hostedLocked(id string) (*artifactEntry, error) {
	entry := d.apps.artifacts[id]
	if entry == nil || entry.Origin != originTreehouse {
		return nil, withReason(reasonNoArtifact, fmt.Errorf("no hosted page %q", id))
	}
	return entry, nil
}

// read is the entries after since, or all live ones. full says the set is complete.
func (p *pageStore) read(since *int64) ([]storeEntry, bool) {
	full := since == nil || *since < p.Floor
	entries := []storeEntry{}
	for _, entry := range p.Entries {
		if full && entry.deleted() {
			continue
		}
		if !full && entry.Rev <= *since {
			continue
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Rev < entries[j].Rev })
	return entries, full
}

// put applies one write, or says why not. A null value deletes the key. ifRev is
// the key's own rev the writer last saw, 0 for a key that must not exist yet.
func (p *pageStore) put(key string, value json.RawMessage, ifRev *int64, by string, now time.Time) (storeEntry, error) {
	if !storeKeyPattern.MatchString(key) {
		return storeEntry{}, withReason(reasonBadKey, fmt.Errorf("a key matches %s", storeKeyPattern))
	}
	if value == nil {
		return storeEntry{}, withExit(exitUsage, errors.New("a write needs a value, and null deletes the key"))
	}
	if len(value) > maxStoreValue {
		return storeEntry{}, withReason(reasonTooLarge, fmt.Errorf("a value is at most %d bytes", maxStoreValue))
	}
	earlier, had := p.Entries[key]
	if ifRev != nil {
		current := int64(0)
		if had && !earlier.deleted() {
			current = earlier.Rev
		}
		if current != *ifRev {
			return storeEntry{}, withReason(reasonStoreConflict, fmt.Errorf("%s is at rev %d, not %d", key, current, *ifRev))
		}
	}
	cutoff := now.Add(-time.Second)
	p.writes = slices.DeleteFunc(p.writes, func(t time.Time) bool { return t.Before(cutoff) })
	if len(p.writes) >= maxStoreWrites {
		return storeEntry{}, withReason(reasonRateLimited, rateLimited{wait: p.writes[0].Add(time.Second).Sub(now)})
	}
	deleting := isJSONNull(value)
	if !deleting {
		keys, size := 0, 0
		for k, e := range p.Entries {
			if k == key || e.deleted() {
				continue
			}
			keys++
			size += len(k) + len(e.Value)
		}
		if keys+1 > maxStoreKeys || size+len(key)+len(value) > maxStoreBytes {
			return storeEntry{}, withReason(reasonStoreFull, fmt.Errorf("a page holds at most %d keys and %d bytes", maxStoreKeys, maxStoreBytes))
		}
	}
	p.writes = append(p.writes, now)
	p.Rev++
	entry := storeEntry{Key: key, Value: value, Rev: p.Rev, UpdatedAt: now.UTC(), By: by}
	if deleting {
		entry.Value = json.RawMessage("null")
	}
	p.Entries[key] = entry
	p.pruneTombstones()
	return entry, nil
}

func (p *pageStore) pruneTombstones() {
	var dead []storeEntry
	for _, e := range p.Entries {
		if e.deleted() {
			dead = append(dead, e)
		}
	}
	if len(dead) <= maxStoreTombstones {
		return
	}
	sort.Slice(dead, func(i, j int) bool { return dead[i].Rev < dead[j].Rev })
	for _, e := range dead[:len(dead)-maxStoreTombstones] {
		delete(p.Entries, e.Key)
		p.Floor = max(p.Floor, e.Rev)
	}
}

// rateLimited carries how long to wait, sent as retry_after.
type rateLimited struct{ wait time.Duration }

func (r rateLimited) Error() string {
	return fmt.Sprintf("a page takes at most %d writes a second", maxStoreWrites)
}

func retryAfterFor(err error) int {
	var limited rateLimited
	if errors.As(err, &limited) {
		return max(1, int((limited.wait+time.Second-1)/time.Second))
	}
	return 0
}

// pageStoreGet answers a client's read. Like a terminal read, it needs no unlock, but
// a seat reads with read_page_store, which judges its role.
func (d *daemon) pageStoreGet(cl *client, message frame) error {
	if err := d.requireDurable(); err != nil {
		return err
	}
	if !cl.remote {
		if err := d.typingRefusal(cl, "a process inside a treehouse session reads a page store with read_page_store"); err != nil {
			return err
		}
	}
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	if _, err := d.hostedLocked(message.ArtifactID); err != nil {
		return err
	}
	store := d.storeLocked(message.ArtifactID)
	entries, full := store.read(message.SinceRev)
	return cl.c.write(frame{Type: "page_store", ID: message.ID, ArtifactID: message.ArtifactID, Rev: store.Rev, Entries: entries, Full: full})
}

// pageStorePut is a person's answer, behind the typing guard, as a seat reads it.
func (d *daemon) pageStorePut(cl *client, message frame) error {
	if err := d.requireDurable(); err != nil {
		return err
	}
	if err := d.typingRefusal(cl, "a process inside a treehouse session writes a page store with write_page_store, not as a person"); err != nil {
		if reasonFor(err) == reasonPasskeyRequired {
			return withReason(reasonLocked, errors.New("unlock this device before it answers a page"))
		}
		return err
	}
	if strings.HasPrefix(message.Key, replyKeyPrefix) {
		return withReason(reasonBadKey, fmt.Errorf("keys under %s are written by the reply box only", replyKeyPrefix))
	}
	rev, err := d.storeWrite(message.ArtifactID, message.Key, message.Value, message.IfRev, byPerson, nil)
	if err != nil {
		return err
	}
	if message.Key == questionSubmittedKey && !isJSONNull(message.Value) {
		d.deliverSubmit(message.ArtifactID)
	}
	return cl.c.write(frame{Type: "page_stored", ID: message.ID, ArtifactID: message.ArtifactID, Rev: rev})
}

// storeWrite applies a write, keeps it, and tells every watcher. A person's write
// also schedules the owning seat's notice. seat is the writer when it is one.
func (d *daemon) storeWrite(id, key string, value json.RawMessage, ifRev *int64, by string, seat *ptySession) (int64, error) {
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	entry, err := d.hostedLocked(id)
	if err != nil {
		return 0, err
	}
	if seat != nil && !entry.managedBy(seat) {
		return 0, withReason(reasonArtifactOwned, errors.New("another live seat hosts this page"))
	}
	store := d.storeLocked(id)
	if entry.Typed != nil && !strings.HasPrefix(key, replyKeyPrefix) {
		if err := entry.Typed.check(key, value, by, store.Entries); err != nil {
			return 0, err
		}
	}
	written, err := store.put(key, value, ifRev, by, time.Now())
	if err != nil {
		return 0, err
	}
	d.persistStore(id, store)
	entry.StoreRev = store.Rev
	d.apps.emit(frame{Type: "page_store_changed", ArtifactID: id, Rev: store.Rev, Entries: []storeEntry{written}})
	// A reply is typed into the seat itself, so it earns no second notice.
	if by == byPerson && !strings.HasPrefix(key, replyKeyPrefix) {
		switch {
		case entry.Typed != nil:
			d.typedAnswerLocked(entry, store, key, value)
		case entry.Questions > 0:
			d.questionSubmitLocked(entry, store, key)
		default:
			d.scheduleNoticeLocked(entry, store, key)
		}
	}
	return store.Rev, nil
}

// questionSubmitLocked counts only `submitted`, as answers come a key at a time.
// Caller holds apps.mu.
func (d *daemon) questionSubmitLocked(entry *artifactEntry, store *pageStore, key string) {
	if key != questionSubmittedKey {
		return
	}
	d.stopWaitingLocked(entry)
	keys := make([]string, 0, entry.Questions+1)
	for number := 1; number <= entry.Questions; number++ {
		keys = append(keys, questionKey(number))
	}
	d.scheduleNoticeLocked(entry, store, append(keys, questionSubmittedKey)...)
}

// typedAnswerLocked is a person's write to a typed page: a submit gets the key names
// notice, and a decision joins its window. Caller holds apps.mu.
func (d *daemon) typedAnswerLocked(entry *artifactEntry, store *pageStore, key string, value json.RawMessage) {
	switch {
	case isJSONNull(value):
	case key == questionSubmittedKey:
		store.stopWindow()
		d.stopWaitingLocked(entry)
		d.scheduleNoticeLocked(entry, store, append(entry.Typed.answeredKeys(store.Entries), key)...)
	case entry.Typed.Kind == pageKindDecisions && decisionOf(store.Entries[key]).decided():
		d.scheduleDecisionLocked(entry, store, key)
	}
}

// stopWaitingLocked clears a submitted page's waiting mark. Caller holds apps.mu.
func (d *daemon) stopWaitingLocked(entry *artifactEntry) {
	if !entry.Waiting {
		return
	}
	entry.Waiting = false
	d.persistArtifact(entry)
	off := false
	d.apps.emit(frame{Type: "artifact_update", Session: entry.Owner, ArtifactID: entry.ID, Waiting: &off})
}

// noticeSeat is who hears an answer: the hosting seat instance while it lives, else a
// live seat of the page's role, else the director. Nil leaves it in the store.
func (d *daemon) noticeSeat(owner string, started time.Time, role string) *ptySession {
	if seat := d.session(owner); seat != nil && seat.started.Equal(started) {
		return seat
	}
	for _, want := range []string{role, directorRole} {
		if want == "" {
			continue
		}
		if name := d.liveSeatOf(want, nil); name != "" {
			if seat := d.session(name); seat != nil {
				return seat
			}
		}
	}
	return nil
}

// scheduleNoticeLocked groups a person's writes to one page into one inbox line for
// its seat, keys only and never values. Caller holds apps.mu.
func (d *daemon) scheduleNoticeLocked(entry *artifactEntry, store *pageStore, keys ...string) {
	if store.notice != nil {
		for _, key := range keys {
			store.notice.keys[key] = true
		}
		return
	}
	notice := &answerNotice{keys: map[string]bool{}}
	for _, key := range keys {
		notice.keys[key] = true
	}
	store.notice = notice
	id := entry.ID
	notice.timer = time.AfterFunc(answerNoticeDelay, func() {
		defer d.guard("page notice")
		d.apps.mu.Lock()
		current := d.apps.artifacts[id]
		if store.notice == notice {
			store.notice = nil
		}
		if current == nil {
			d.apps.mu.Unlock()
			return
		}
		keys := slices.Sorted(maps.Keys(notice.keys))
		title, owner, started, role, rev := current.Title, current.Owner, current.Started, current.Role, store.Rev
		d.apps.mu.Unlock()
		seat := d.noticeSeat(owner, started, role)
		if seat == nil {
			return
		}
		text := fmt.Sprintf("page %s %q: %s changed, rev %d", id, title, strings.Join(keys, ", "), rev)
		seat.inbox.add(inboxMessage{ID: randomID(6), From: "aterm daemon", Received: time.Now().UTC(), Text: envelope("aterm", "daemon", text)})
	})
}

// pageStoreSeat is the seat side over the session token: page_store_write for the
// page's managing seat, and page_store_read (daemon_page_read.go).
func (d *daemon) pageStoreSeat(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, errors.New("treehouse page speaks for a session treehouse launched, and this token names no live one"))
	}
	if message.Type == "page_store_read" {
		return d.pageStoreRead(cl, s, message)
	}
	if err := d.requireDurable(); err != nil {
		return err
	}
	rev, err := d.storeWrite(message.PageID, message.Key, message.Value, message.IfRev, bySeat, s)
	if err != nil {
		return err
	}
	return cl.c.write(frame{Type: "page_stored", ID: message.ID, ArtifactID: message.PageID, Rev: rev})
}
