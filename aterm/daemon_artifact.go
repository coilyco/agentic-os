package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// artifactsFeature is how a client knows the daemon sends `artifact` frames on the
// views channel. See the tooling-aterm-client skill, references/artifacts.md.
const artifactsFeature = "artifacts"

// artifactFocusFeature says artifact_focus is answered and artifact_add takes focus.
const artifactFocusFeature = "artifact-focus"

const (
	reasonBadPath        = "bad_path"
	reasonNotText        = "not_text"
	reasonArtifactOwned  = "artifact_owned"
	reasonNoArtifact     = "no_artifact"
	maxArtifactBytes     = maxViewBytes
	maxArtifactsPerSeat  = 16
	maxStandingArtifacts = 16
	// maxEndedPages bounds the non-standing hosted pages kept after their seats ended.
	maxEndedPages    = 32
	maxArtifactTitle = 200
)

// artifactURL is the one address shape accepted, with the id captured.
var artifactURL = regexp.MustCompile(`^https://claude\.ai/artifact/([A-Za-z0-9_-]{1,64})$`)

// artifactView is what a client draws. The id is the artifact's own, from its URL.
type artifactView struct {
	ID string `json:"id"`
	// Origin is treehouse for a page this daemon hosts, with no URL, or claude.ai.
	Origin    string `json:"origin,omitempty"`
	URL       string `json:"url,omitempty"`
	Title     string `json:"title"`
	Waiting   bool   `json:"waiting"`
	Standing  bool   `json:"standing"`
	HTML      string `json:"html"`
	SeatEnded bool   `json:"seat_ended,omitempty"`
	StoreRev  int64  `json:"store_rev,omitempty"`
	// UpdatedAt is when the page was added or last replaced, EndedAt when its seat ended.
	UpdatedAt string `json:"updated_at,omitempty"`
	EndedAt   string `json:"ended_at,omitempty"`
}

// artifactEntry is a view plus who posted it. Owner and Started name one seat
// instance, since a pool name recurs.
type artifactEntry struct {
	artifactView
	Owner   string    `json:"owner"`
	Started time.Time `json:"started"`
	// Role is who first hosted the page. A replacement keeps it, so taking a page
	// over never widens who reads its answers. See the page-store reference.
	Role string `json:"role,omitempty"`
	// Questions is how many a page_ask page holds, 0 for any other page. It lets a person's
	// submit clear the page's waiting mark, which is the only thing the daemon reads of it.
	Questions int `json:"questions,omitempty"`
	// Typed is a typed page's kind and spec, which store writes are checked against.
	Typed *typedPage `json:"typed,omitempty"`
}

// pageStamp writes a page time as clients read it.
func pageStamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// artifactID reads the id out of an address, or takes the argument as an id.
func artifactID(ref string) string {
	if match := artifactURL.FindStringSubmatch(ref); match != nil {
		return match[1]
	}
	return ref
}

func (e *artifactEntry) ownedBy(s *ptySession) bool {
	return e.Owner == s.name && e.Started.Equal(s.started)
}

// hosted says this daemon keeps the page and its answer store.
func (e *artifactEntry) hosted() bool { return e.Origin == originTreehouse }

// outlivesSeat says the entry stays when the seat that posted it ends.
func (e *artifactEntry) outlivesSeat() bool { return e.Standing || e.hosted() }

// managedBy says whether seat s may change the entry: its owner, or any seat once
// the owner of a page that outlives it has ended. Reading answers is narrower.
func (e *artifactEntry) managedBy(s *ptySession) bool {
	return e.ownedBy(s) || (e.SeatEnded && e.outlivesSeat())
}

// answersReadableBy is who reads a hosted page's store: the role that first hosted
// it, and the director. A page of no known role is the director's alone.
func (e *artifactEntry) answersReadableBy(role string) bool {
	return role == directorRole || (e.Role != "" && role == e.Role)
}

// artifactRoots are where a seat may register a source file from. claude-<uid> is
// shared by every claude seat of this user, as one seat's scratchpad is not nameable.
func (s *ptySession) artifactRoots() []string {
	roots := slices.Clone(s.fileRoots)
	roots = append(roots, s.cwd, filepath.Join("/tmp", "claude-"+strconv.Itoa(os.Getuid())))
	if s.d != nil {
		roots = append(roots, s.d.shadowRoots(s)...)
	}
	var resolved []string
	for _, root := range roots {
		// A root of / would admit every file, so a seat started there gets none from it.
		if real, err := filepath.EvalSymlinks(root); root != "" && err == nil && real != string(filepath.Separator) {
			resolved = append(resolved, real)
		}
	}
	return resolved
}

// envDirs are the values of the named variables in a launch environment, when set.
func envDirs(environ []string, names ...string) []string {
	var dirs []string
	for _, entry := range environ {
		key, value, _ := strings.Cut(entry, "=")
		if slices.Contains(names, key) && value != "" {
			dirs = append(dirs, value)
		}
	}
	return dirs
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// readArtifactSource reads path only if it resolves, symlinks followed, to a regular
// file under one of the seat's roots, within the size cap, and valid text.
func readArtifactSource(s *ptySession, path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", withReason(reasonBadPath, errors.New("the source path must be absolute"))
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || !slices.ContainsFunc(s.artifactRoots(), func(root string) bool { return within(root, real) }) {
		return "", withReason(reasonBadPath, errors.New("the source must be a file under this seat's working directory or scratchpad"))
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		return "", withReason(reasonBadPath, errors.New("the source is not a regular file"))
	}
	if info.Size() > maxArtifactBytes {
		return "", withReason(reasonTooLarge, fmt.Errorf("the source is over %d bytes", maxArtifactBytes))
	}
	file, err := os.Open(real)
	if err != nil {
		return "", withReason(reasonBadPath, errors.New("the source cannot be read"))
	}
	defer file.Close()
	// One byte past the cap, so a file that grew after the stat is still refused.
	data, err := io.ReadAll(io.LimitReader(file, maxArtifactBytes+1))
	if err != nil {
		return "", withReason(reasonBadPath, errors.New("the source cannot be read"))
	}
	if len(data) > maxArtifactBytes {
		return "", withReason(reasonTooLarge, fmt.Errorf("the source is over %d bytes", maxArtifactBytes))
	}
	if !utf8.Valid(data) {
		return "", withReason(reasonNotText, errors.New("the source is not UTF-8 text"))
	}
	return string(data), nil
}

func checkArtifactTitle(title string) error {
	if strings.TrimSpace(title) == "" || len(title) > maxArtifactTitle || strings.ContainsFunc(title, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return withExit(exitUsage, fmt.Errorf("a title is 1 to %d bytes with no control characters", maxArtifactTitle))
	}
	return nil
}

// artifactAdd registers or replaces a seat's artifact and pushes it to the views channel.
func (d *daemon) artifactAdd(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, errors.New("treehouse artifact speaks for a session treehouse launched, and this token names no live one"))
	}
	match := artifactURL.FindStringSubmatch(message.URL)
	if match == nil {
		return withReason(reasonBadURL, errors.New("an artifact address is exactly https://claude.ai/artifact/<id>"))
	}
	if err := checkArtifactTitle(message.Title); err != nil {
		return err
	}
	source, err := readArtifactSource(s, message.Path)
	if err != nil {
		return err
	}
	entry := &artifactEntry{
		artifactView: artifactView{ID: match[1], Origin: originClaude, URL: message.URL, Title: message.Title, Standing: message.Standing, HTML: source, UpdatedAt: pageStamp(time.Now())},
		Owner:        s.name, Started: s.started,
	}
	if message.Waiting != nil {
		entry.Waiting = *message.Waiting
	}
	if err := checkArtifactSize(&entry.artifactView); err != nil {
		return err
	}
	if message.Focus && !s.allowShow(time.Now()) {
		return withReason(reasonTooMany, fmt.Errorf("%s focused or showed more than %d items in a minute", s.name, maxShowsPerWindow))
	}
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	earlier := d.apps.artifacts[entry.ID]
	if earlier != nil && !earlier.managedBy(s) {
		return withReason(reasonArtifactOwned, errors.New("another live seat posted this artifact"))
	}
	given, err := d.artifactRoomLocked(entry, s)
	if err != nil {
		return err
	}
	displaced := d.displaceLocked(entry, given)
	if d.apps.artifacts == nil {
		d.apps.artifacts = map[string]*artifactEntry{}
	}
	d.apps.artifacts[entry.ID] = entry
	d.persistArtifact(entry)
	d.apps.emit(frame{Type: "artifact", Session: entry.Owner, Artifact: &entry.artifactView})
	if message.Focus {
		d.apps.emit(frame{Type: "artifact_focus", Session: entry.Owner, ArtifactID: entry.ID})
	}
	d.logf("%s posted an artifact, shown to %d clients", s.name, len(d.apps.watchers))
	if entry.Waiting && (earlier == nil || !earlier.Waiting) {
		d.restoreDismissed(entry.ID)
		d.notifyArtifactWaiting(s, entry.Title)
	}
	return cl.c.write(frame{Type: "artifact_added", ID: message.ID, Session: s.name, ArtifactID: entry.ID, Delivered: len(d.apps.watchers), Text: displaced})
}

// artifactRoomLocked refuses a page past the per-seat or standing limit, or returns the
// standing page that gives way for it (COI-4141). Replacing the same id adds none.
func (d *daemon) artifactRoomLocked(entry *artifactEntry, s *ptySession) (*artifactEntry, error) {
	mine := 0
	var standing []*artifactEntry
	for id, other := range d.apps.artifacts {
		if id == entry.ID {
			continue
		}
		if other.ownedBy(s) {
			mine++
		}
		if other.Standing {
			standing = append(standing, other)
		}
	}
	if mine >= maxArtifactsPerSeat {
		return nil, withReason(reasonTooMany, fmt.Errorf("%s already holds %d artifacts", s.name, maxArtifactsPerSeat))
	}
	if !entry.Standing || len(standing) < maxStandingArtifacts {
		return nil, nil
	}
	if given := d.givesWay(standing, entry.Waiting); given != nil {
		return given, nil
	}
	if entry.Waiting {
		return nil, withReason(reasonTooMany, fmt.Errorf("the daemon holds %d standing artifacts and every one waits on Kai. "+
			"`treehouse artifact remove <id>` closes one, or Kai dismisses one in the client", maxStandingArtifacts))
	}
	return nil, withReason(reasonTooMany, fmt.Errorf("the daemon already holds %d standing artifacts. "+
		"Mark the page waiting to take a slot from the oldest page that is not, or `treehouse artifact remove <id>` closes one", maxStandingArtifacts))
}

// givesWay picks a dismissed page, then for a waiting page the oldest not waiting.
// Caller holds apps.mu.
func (d *daemon) givesWay(standing []*artifactEntry, waiting bool) *artifactEntry {
	dismissed := map[string]bool{}
	for _, each := range d.dismissals.snapshot() {
		dismissed[each.PageID] = each.Dismissed
	}
	var best *artifactEntry
	rank := func(e *artifactEntry) int {
		switch {
		case dismissed[e.ID]:
			return 0
		case waiting && !e.Waiting && e.SeatEnded:
			return 1
		case waiting && !e.Waiting:
			return 2
		}
		return -1
	}
	for _, each := range standing {
		switch r := rank(each); {
		case r < 0:
		case best == nil || r < rank(best) || (r == rank(best) && updatedTime(each).Before(updatedTime(best))):
			best = each
		}
	}
	return best
}

// updatedTime parses UpdatedAt, since RFC3339Nano strings do not sort by time.
func updatedTime(e *artifactEntry) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, e.UpdatedAt)
	return t
}

// displaceLocked closes the page that made room and says so in words the seat reads.
func (d *daemon) displaceLocked(by *artifactEntry, given *artifactEntry) string {
	if given == nil {
		return ""
	}
	d.logf("standing page %s %q gave way to %s", given.ID, given.Title, by.ID)
	d.dropArtifactLocked(given)
	return fmt.Sprintf("displaced standing page %s %q to make room", given.ID, given.Title)
}

// notifyArtifactWaiting rides the ask path, since the broker's kind enum is closed.
// The caller holds apps.mu, which NotifyAsk never takes. references/web-push.md
func (d *daemon) notifyArtifactWaiting(s *ptySession, title string) {
	d.users.NotifyAsk(choiceAsk{Session: s.name, From: s.role + " " + s.identity, Question: title})
}

// artifactChange is `artifact_waiting` and `artifact_remove`.
func (d *daemon) artifactChange(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, errors.New("treehouse artifact speaks for a session treehouse launched, and this token names no live one"))
	}
	id := artifactID(message.ArtifactID)
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	entry := d.apps.artifacts[id]
	if entry == nil {
		return withReason(reasonNoArtifact, fmt.Errorf("no artifact %q", id))
	}
	if !entry.managedBy(s) {
		return withReason(reasonArtifactOwned, errors.New("another live seat posted this artifact"))
	}
	if message.Type == "artifact_remove" {
		d.dropArtifactLocked(entry)
		return cl.c.write(frame{Type: "artifact_removed", ID: message.ID, ArtifactID: id})
	}
	if message.Waiting == nil {
		return withExit(exitUsage, errors.New("artifact_waiting needs waiting true or false"))
	}
	wasWaiting := entry.Waiting
	entry.Waiting = *message.Waiting
	d.persistArtifact(entry)
	d.apps.emit(frame{Type: "artifact_update", Session: entry.Owner, ArtifactID: id, Waiting: message.Waiting})
	if entry.Waiting && !wasWaiting {
		d.restoreDismissed(entry.ID)
		d.notifyArtifactWaiting(s, entry.Title)
	}
	return cl.c.write(frame{Type: "artifact_waiting", ID: message.ID, ArtifactID: id, Waiting: message.Waiting})
}

// artifactFocus brings forward a page the seat may manage. The push is live only, and
// spends the media show window so a seat cannot keep pulling the panel.
func (d *daemon) artifactFocus(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, errors.New("treehouse artifact speaks for a session treehouse launched, and this token names no live one"))
	}
	if !s.allowShow(time.Now()) {
		return withReason(reasonTooMany, fmt.Errorf("%s focused or showed more than %d items in a minute", s.name, maxShowsPerWindow))
	}
	id := artifactID(message.ArtifactID)
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	entry := d.apps.artifacts[id]
	if entry == nil {
		return withReason(reasonNoArtifact, fmt.Errorf("no artifact %q", id))
	}
	if !entry.managedBy(s) {
		return withReason(reasonArtifactOwned, errors.New("another live seat posted this artifact"))
	}
	d.apps.emit(frame{Type: "artifact_focus", Session: entry.Owner, ArtifactID: id})
	return cl.c.write(frame{Type: "artifact_focused", ID: message.ID, Session: entry.Owner, ArtifactID: id, Delivered: len(d.apps.watchers)})
}

func (d *daemon) dropArtifactLocked(entry *artifactEntry) {
	delete(d.apps.artifacts, entry.ID)
	d.forgetArtifact(entry.ID)
	d.dropStoreLocked(entry.ID)
	if entry.hosted() {
		d.forgetViews(entry.ID)
		d.noteRemoved(entry.ID)
	}
	d.apps.emit(frame{Type: "artifact_closed", Session: entry.Owner, ArtifactID: entry.ID})
}

// endArtifacts runs when a seat ends. A standing or hosted page stays and says its
// seat is gone, so its answers stay readable, and any other page closes with it.
func (d *daemon) endArtifacts(s *ptySession) {
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	ended := true
	for _, entry := range slices.Collect(mapValues(d.apps.artifacts)) {
		if !entry.ownedBy(s) {
			continue
		}
		if !entry.outlivesSeat() {
			d.dropArtifactLocked(entry)
			continue
		}
		entry.SeatEnded, entry.EndedAt = true, pageStamp(time.Now())
		d.persistArtifact(entry)
		d.apps.emit(frame{Type: "artifact_update", Session: entry.Owner, ArtifactID: entry.ID, SeatEnded: &ended, EndedAt: entry.EndedAt})
	}
	d.trimEndedPagesLocked()
}

// trimEndedPagesLocked drops kept non-standing pages past maxEndedPages, those with
// no answers first, then the longest ended. Caller holds apps.mu.
func (d *daemon) trimEndedPagesLocked() {
	var kept []*artifactEntry
	for _, entry := range d.apps.artifacts {
		if entry.hosted() && entry.SeatEnded && !entry.Standing {
			kept = append(kept, entry)
		}
	}
	if len(kept) <= maxEndedPages {
		return
	}
	slices.SortFunc(kept, func(a, b *artifactEntry) int {
		if answered := a.StoreRev > 0; answered != (b.StoreRev > 0) {
			if answered {
				return 1
			}
			return -1
		}
		return endedTime(a).Compare(endedTime(b))
	})
	for _, entry := range kept[:len(kept)-maxEndedPages] {
		d.logf("dropped page %s of %s and its store, past %d ended pages", entry.ID, entry.Owner, maxEndedPages)
		d.dropArtifactLocked(entry)
	}
}

// endedTime parses EndedAt, since RFC3339Nano strings do not sort by time.
func endedTime(e *artifactEntry) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, e.EndedAt)
	return t
}

// ledgerRoles is each recorded seat name's role. A name is built from its role, so
// any record of the name says the same.
func (d *daemon) ledgerRoles() map[string]string {
	roles := map[string]string{}
	if d.ledgerDir == "" {
		return roles
	}
	for _, record := range readLedger(d.ledgerDir) {
		roles[record.Name] = record.Role
	}
	return roles
}

func mapValues[K comparable, V any](m map[K]V) func(func(V) bool) {
	return func(yield func(V) bool) {
		for _, v := range m {
			if !yield(v) {
				return
			}
		}
	}
}

// replayArtifacts sends a new views watcher every page, with the apps lock held.
func (d *daemon) replayArtifacts(c *conn) error {
	for _, entry := range d.apps.artifacts {
		if err := c.write(frame{Type: "artifact", Session: entry.Owner, Artifact: &entry.artifactView}); err != nil {
			return err
		}
	}
	return nil
}

func (d *daemon) artifactFile(id string) string {
	return filepath.Join(d.artifactDir, id+".json")
}

// persistArtifact keeps a page across a daemon restart. A failure is logged, and
// the page still shows until the daemon stops.
func (d *daemon) persistArtifact(entry *artifactEntry) {
	if d.artifactDir == "" {
		return
	}
	encoded, err := json.Marshal(entry)
	if err == nil {
		err = os.MkdirAll(d.artifactDir, 0o700)
	}
	if err == nil {
		temporary := d.artifactFile(entry.ID) + ".tmp"
		if err = os.WriteFile(temporary, encoded, 0o600); err == nil {
			err = os.Rename(temporary, d.artifactFile(entry.ID))
		}
	}
	if err != nil {
		d.logf("could not keep artifact %s across a restart: %v", entry.ID, err)
	}
}

func (d *daemon) forgetArtifact(id string) {
	if d.artifactDir != "" {
		_ = os.Remove(d.artifactFile(id))
	}
}

// restoreArtifacts loads what an earlier daemon kept: adopted seats' pages as posted,
// standing and hosted pages of gone seats as ended, and any other page dropped.
func (d *daemon) restoreArtifacts() {
	if d.artifactDir == "" {
		return
	}
	files, _ := filepath.Glob(filepath.Join(d.artifactDir, "*.json"))
	roles := d.ledgerRoles()
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	for _, file := range files {
		raw, err := os.ReadFile(file)
		var entry artifactEntry
		if err == nil {
			err = json.Unmarshal(raw, &entry)
		}
		hosted := entry.Origin == originTreehouse && hostedPageID.MatchString(entry.ID) && entry.URL == ""
		if err != nil || (!hosted && (!artifactURL.MatchString(entry.URL) || entry.ID != artifactID(entry.URL))) {
			d.logf("left %s alone, it is not an artifact this daemon wrote", filepath.Base(file))
			continue
		}
		d.mu.Lock()
		live := d.sessions[entry.Owner]
		d.mu.Unlock()
		owned := live != nil && live.started.Equal(entry.Started)
		// A page kept by an older daemon has no times, so its file's age stands in.
		stamped := false
		if info, err := os.Stat(file); err == nil && entry.UpdatedAt == "" {
			entry.UpdatedAt, stamped = pageStamp(info.ModTime()), true
		}
		switch {
		case owned:
			entry.SeatEnded, entry.EndedAt = false, ""
		case entry.outlivesSeat():
			entry.SeatEnded = true
			if entry.EndedAt == "" {
				entry.EndedAt, stamped = pageStamp(time.Now()), true
			}
		default:
			_ = os.Remove(file)
			continue
		}
		if hosted {
			entry.StoreRev = d.storeLocked(entry.ID).Rev
			// A page an older daemon kept names no role.
			if entry.Role == "" {
				if live != nil {
					entry.Role = live.role
				} else {
					entry.Role = roles[entry.Owner]
				}
				stamped = stamped || entry.Role != ""
			}
		}
		if d.apps.artifacts == nil {
			d.apps.artifacts = map[string]*artifactEntry{}
		}
		d.apps.artifacts[entry.ID] = &entry
		if stamped {
			d.persistArtifact(&entry)
		}
	}
	d.trimEndedPagesLocked()
}
