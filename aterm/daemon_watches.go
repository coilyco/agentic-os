package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Seat watches the daemon holds (COI-5990). A watch names an event, the daemon polls
// it, and the seat gets one stamped message when it fires. Timers stay the fallback.

// watchesFeature is the daemon's `watch_add`, `watch_list` and `watch_cancel` frames.
const watchesFeature = "seat-watches"

const (
	watchesFile    = "watches.json"
	watchesFormat  = "aterm.watches.v1"
	watchIDPrefix  = "watch-"
	maxWatchNote   = 1 << 10
	maxSeatWatches = 20
	watchLife      = 7 * 24 * time.Hour
	kindPRMerged   = "pr-merged"
	kindRunsDone   = "runs-completed"
)

var (
	// watchEvery is how often watches are polled, which bounds how late a wake is.
	watchEvery = 20 * time.Second
	// watchErrorLog keeps a failing source from logging on every poll.
	watchErrorLog = 10 * time.Minute

	prRef  = regexp.MustCompile(`^[1-9][0-9]{0,8}$`)
	shaRef = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// eventWatch is one registered event. Its seat fields mean what a seatTimer's do.
type eventWatch struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	Repo         string    `json:"repo"`
	Ref          string    `json:"ref"`
	Note         string    `json:"note,omitempty"`
	Created      time.Time `json:"created"`
	Expires      time.Time `json:"expires"`
	Role         string    `json:"role"`
	Identity     string    `json:"identity"`
	Seat         string    `json:"seat"`
	Session      string    `json:"session"`
	Started      time.Time `json:"session_started"`
	Conversation string    `json:"conversation,omitempty"`
}

// owner is the seat this watch follows, in the shape a timer already matches on.
func (w eventWatch) owner() seatTimer {
	return seatTimer{Role: w.Role, Identity: w.Identity, Seat: w.Seat, Session: w.Session,
		Started: w.Started, Conversation: w.Conversation}
}

// subject is what the watch waits on, as a person writes it.
func (w eventWatch) subject() string {
	if w.Kind == kindPRMerged {
		return w.Repo + "#" + w.Ref
	}
	return w.Repo + "@" + w.Ref
}

type watchView struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Subject  string    `json:"subject"`
	Note     string    `json:"note,omitempty"`
	Expires  time.Time `json:"expires"`
	Identity string    `json:"identity,omitempty"`
	// Session is the live seat that will be woken, absent when none is right now.
	Session string `json:"session,omitempty"`
	// Error is the last reason the source could not be read.
	Error string `json:"error,omitempty"`
}

type watchesRecord struct {
	Format  string       `json:"format"`
	Watches []eventWatch `json:"watches"`
}

// watchStore holds the watches and their file. An empty path keeps them in memory.
type watchStore struct {
	mu      sync.Mutex
	path    string
	watches []eventWatch
	// seen is the last read failure per watch, and when it was logged.
	seen map[string]watchFailure
	// etags lets a poll that changed nothing cost no API quota.
	etags map[string]string
}

type watchFailure struct {
	text   string
	logged time.Time
}

func (ws *watchStore) load(path string) error {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	ws.path, ws.watches = path, nil
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		ws.path = ""
		return err
	}
	var record watchesRecord
	if err := json.Unmarshal(raw, &record); err != nil || record.Format != watchesFormat {
		aside := path + ".unreadable"
		if err := os.Rename(path, aside); err != nil {
			ws.path = ""
			return err
		}
		return fmt.Errorf("%s was not an %s record, so it is kept at %s", path, watchesFormat, aside)
	}
	ws.watches = record.Watches
	return nil
}

// keep replaces the file whole. Caller holds mu.
func (ws *watchStore) keep(watches []eventWatch) error {
	if ws.path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(watchesRecord{Format: watchesFormat, Watches: watches}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(ws.path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(ws.path+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(ws.path+".tmp", ws.path)
}

// add holds w in memory only once it is on disk.
func (ws *watchStore) add(w eventWatch) error {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	next := append(slices.Clone(ws.watches), w)
	if err := ws.keep(next); err != nil {
		return err
	}
	ws.watches = next
	return nil
}

// remove forgets a watch, saying whether it was held.
func (ws *watchStore) remove(id string) (bool, error) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	next := slices.DeleteFunc(slices.Clone(ws.watches), func(w eventWatch) bool { return w.ID == id })
	if len(next) == len(ws.watches) {
		return false, nil
	}
	ws.watches = next
	delete(ws.seen, id)
	delete(ws.etags, id)
	return true, ws.keep(next)
}

func (ws *watchStore) snapshot() []eventWatch {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	out := slices.Clone(ws.watches)
	slices.SortStableFunc(out, func(a, b eventWatch) int { return a.Created.Compare(b.Created) })
	return out
}

// failure records why a source could not be read, and says whether it is worth logging.
func (ws *watchStore) failure(id, text string, now time.Time) bool {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.seen == nil {
		ws.seen = map[string]watchFailure{}
	}
	last, known := ws.seen[id]
	loud := !known || last.text != text || now.Sub(last.logged) > watchErrorLog
	if loud {
		last.logged = now
	}
	last.text = text
	ws.seen[id] = last
	return loud
}

func (ws *watchStore) lastFailure(id string) string {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	return ws.seen[id].text
}

func (ws *watchStore) clearFailure(id string) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	delete(ws.seen, id)
}

func (ws *watchStore) etag(id string) string {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	return ws.etags[id]
}

func (ws *watchStore) setETag(id, tag string) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.etags == nil {
		ws.etags = map[string]string{}
	}
	ws.etags[id] = tag
}

// eventReader says whether a watch's event has happened, and what to tell the seat.
type eventReader interface {
	check(ctx context.Context, w eventWatch, etag string) (fired bool, text, nextETag string, err error)
}

// githubEvents reads pull requests and workflow runs for the watches that name them.
type githubEvents struct {
	api    string
	client *http.Client
	// bearer is the token a watch is read with, and rate holds a low credential back.
	bearer func(ctx context.Context, w eventWatch) (string, error)
	rate   rateGate
}

// rateFloor is the calls a credential keeps back for the seat that owns it. Seats share
// one account's quota, so a watch poll stops short of it (COI-6180).
const rateFloor = 200

type rateReading struct {
	remaining int
	reset     time.Time
}

// rateGate remembers each credential's last quota reading, by a hash so no token is kept
// as a key.
type rateGate struct {
	mu   sync.Mutex
	seen map[[32]byte]rateReading
}

func (r *rateGate) hold(token string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	last, ok := r.seen[sha256.Sum256([]byte(token))]
	if !ok || last.remaining >= rateFloor || !now.Before(last.reset) {
		return nil
	}
	return fmt.Errorf("GitHub's quota for this token is low (%d left, resets %s), so the watch is not read until then",
		last.remaining, last.reset.UTC().Format("15:04Z"))
}

func (r *rateGate) note(token string, header http.Header) {
	remaining, left := strconv.Atoi(header.Get("X-RateLimit-Remaining"))
	reset, when := strconv.ParseInt(header.Get("X-RateLimit-Reset"), 10, 64)
	if left != nil || when != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen == nil {
		r.seen = map[[32]byte]rateReading{}
	}
	r.seen[sha256.Sum256([]byte(token))] = rateReading{remaining: remaining, reset: time.Unix(reset, 0)}
}

// watchCredentials holds a seat's token for its watches in memory only, so a daemon
// restart drops it and a repeat `watch add` brings it back.
type watchCredentials struct {
	mu     sync.Mutex
	tokens map[string]string
}

func (c *watchCredentials) set(id, token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tokens == nil {
		c.tokens = map[string]string{}
	}
	c.tokens[id] = token
}

func (c *watchCredentials) get(id string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tokens[id]
}

func (c *watchCredentials) drop(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.tokens, id)
}

// get reads one API path. A 304 answers notModified, so a quiet watch spends no quota.
func (g *githubEvents) get(ctx context.Context, w eventWatch, path, etag string, out any) (nextETag string, notModified bool, err error) {
	token, err := g.bearer(ctx, w)
	if err != nil {
		return "", false, err
	}
	if err := g.rate.hold(token, time.Now()); err != nil {
		return "", false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.api+path, nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	response, err := g.client.Do(req)
	if err != nil {
		return "", false, err
	}
	defer response.Body.Close()
	g.rate.note(token, response.Header)
	payload, _ := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if response.StatusCode == http.StatusNotModified {
		return etag, true, nil
	}
	if response.StatusCode/100 != 2 {
		var failure struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(payload, &failure)
		return "", false, fmt.Errorf("GitHub answered %d %s", response.StatusCode, failure.Message)
	}
	return response.Header.Get("ETag"), false, json.Unmarshal(payload, out)
}

func (g *githubEvents) check(ctx context.Context, w eventWatch, etag string) (bool, string, string, error) {
	switch w.Kind {
	case kindPRMerged:
		return g.prMerged(ctx, w, etag)
	case kindRunsDone:
		return g.runsDone(ctx, w, etag)
	}
	return false, "", "", fmt.Errorf("no reader for %q events", w.Kind)
}

func (g *githubEvents) prMerged(ctx context.Context, w eventWatch, etag string) (bool, string, string, error) {
	var pr struct {
		State    string     `json:"state"`
		Merged   bool       `json:"merged"`
		MergedAt *time.Time `json:"merged_at"`
		MergeSHA string     `json:"merge_commit_sha"`
		Title    string     `json:"title"`
	}
	tag, same, err := g.get(ctx, w, "/repos/"+w.Repo+"/pulls/"+w.Ref, etag, &pr)
	if err != nil || same {
		return false, "", tag, err
	}
	switch {
	case pr.Merged:
		at := ""
		if pr.MergedAt != nil {
			at = " at " + pr.MergedAt.UTC().Format(time.RFC3339)
		}
		return true, fmt.Sprintf("%s merged%s, merge commit %s. %s", w.subject(), at, pr.MergeSHA, cleanLine(pr.Title, 120)), tag, nil
	case pr.State == "closed":
		return true, fmt.Sprintf("%s was closed without merging. %s", w.subject(), cleanLine(pr.Title, 120)), tag, nil
	}
	return false, "", tag, nil
}

func (g *githubEvents) runsDone(ctx context.Context, w eventWatch, etag string) (bool, string, string, error) {
	var runs struct {
		Runs []struct {
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"workflow_runs"`
	}
	path := "/repos/" + w.Repo + "/actions/runs?per_page=100&head_sha=" + w.Ref
	tag, same, err := g.get(ctx, w, path, etag, &runs)
	if err != nil || same {
		return false, "", tag, err
	}
	// No run yet is not done, since runs register a moment after the push.
	if len(runs.Runs) == 0 {
		return false, "", tag, nil
	}
	parts := make([]string, 0, len(runs.Runs))
	for _, run := range runs.Runs {
		if run.Status != "completed" {
			return false, "", tag, nil
		}
		parts = append(parts, run.Name+" "+run.Conclusion)
	}
	return true, fmt.Sprintf("every workflow run for %s completed: %s.", w.subject(), strings.Join(parts, ", ")), tag, nil
}

// eventSource is the reader, built on first use so a daemon with no watch holds none.
func (d *daemon) eventSource() eventReader {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.events != nil {
		return d.events
	}
	if d.github == nil {
		broker, err := newGithubBroker()
		if err != nil {
			d.logf("seat watches cannot read GitHub: %v", err)
			return nil
		}
		d.github = broker
	}
	broker := d.github
	d.events = &githubEvents{api: broker.api, client: &http.Client{Timeout: 20 * time.Second},
		bearer: func(ctx context.Context, w eventWatch) (string, error) {
			if token := d.watchCreds.get(w.ID); token != "" {
				return token, nil
			}
			token, err := broker.readToken(ctx, w.Repo)
			if err != nil {
				return "", fmt.Errorf("no seat token is held for it (a daemon restart drops it, so run `watch add` again), and the App read failed: %w", err)
			}
			return token, nil
		}}
	return d.events
}

// watchMessage is what the seat reads about a fired watch, ahead of its own note.
func watchMessage(w eventWatch, text string) string {
	body := fmt.Sprintf("Your watch %s fired, armed %s. %s", w.ID, w.Created.UTC().Format(time.RFC3339), text)
	if w.Note != "" {
		body += "\nYour note: " + w.Note
	}
	return body
}

// wake turns a fired watch into a due message on the seat timers' delivery, which
// keeps it on disk, follows the conversation and types it once.
func (d *daemon) wake(w eventWatch, text string, now time.Time) error {
	t := w.owner()
	t.ID, t.Event, t.Prompt, t.Due, t.Created = timerIDPrefix+randomID(4), w.ID, watchMessage(w, text), now, now
	if err := d.timers.add(t); err != nil {
		return err
	}
	d.watchCreds.drop(w.ID)
	_, err := d.watches.remove(w.ID)
	return err
}

// pollWatches reads each watch's source once and wakes the seats whose event happened.
func (d *daemon) pollWatches(ctx context.Context, now time.Time) {
	d.watchPoll.Lock()
	defer d.watchPoll.Unlock()
	for _, w := range d.watches.snapshot() {
		if !now.Before(w.Expires) {
			if err := d.wake(w, fmt.Sprintf("It expired unfired after %s, so %s did not happen in that time.",
				watchLife.Round(time.Hour), w.subject()), now); err != nil {
				d.logf("could not expire %s: %v", w.ID, err)
			}
			continue
		}
		source := d.eventSource()
		if source == nil {
			return
		}
		fired, text, tag, err := source.check(ctx, w, d.watches.etag(w.ID))
		if err != nil {
			if d.watches.failure(w.ID, err.Error(), now) {
				d.logf("%s on %s could not be read: %v", w.ID, w.subject(), err)
			}
			continue
		}
		d.watches.clearFailure(w.ID)
		if tag != "" {
			d.watches.setETag(w.ID, tag)
		}
		if !fired {
			continue
		}
		if err := d.wake(w, text, now); err != nil {
			d.logf("%s fired but could not be queued, so it tries again: %v", w.ID, err)
			continue
		}
		d.logf("%s fired: %s", w.ID, text)
		d.pushSessions()
	}
}

func (d *daemon) watchEvents(done <-chan struct{}, every time.Duration) {
	defer d.guard("watches")
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), every)
			d.pollWatches(ctx, time.Now().Round(0).UTC())
			cancel()
		}
	}
}

// parseWatchTarget reads `OWNER/REPO#N` for a merge and `OWNER/REPO@SHA` for runs.
func parseWatchTarget(kind, target string) (repo, ref string, err error) {
	sep := "#"
	switch kind {
	case kindPRMerged:
	case kindRunsDone:
		sep = "@"
	default:
		return "", "", fmt.Errorf("%q is not an event kind. The kinds are %s and %s", kind, kindPRMerged, kindRunsDone)
	}
	repo, ref, found := strings.Cut(strings.TrimSpace(target), sep)
	if !found {
		return "", "", fmt.Errorf("a %s watch names OWNER/REPO%sREF, not %q", kind, sep, target)
	}
	owner, name, err := parseGithubRepo(repo)
	if err != nil {
		return "", "", err
	}
	switch {
	case kind == kindPRMerged && !prRef.MatchString(ref):
		return "", "", fmt.Errorf("%q is not a pull request number", ref)
	case kind == kindRunsDone && !shaRef.MatchString(ref):
		return "", "", fmt.Errorf("%q is not a full 40 character commit sha", ref)
	}
	return owner + "/" + name, ref, nil
}

// addWatch registers a watch for the seat the token names, and no other.
func (d *daemon) addWatch(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, errors.New("the token names no live session, and a watch belongs to one"))
	}
	repo, ref, err := parseWatchTarget(message.Event, message.Target)
	if err != nil {
		return withExit(exitUsage, err)
	}
	if len(message.Body) > maxWatchNote {
		return withExit(exitUsage, fmt.Errorf("a watch's note is at most %d bytes, so name a file or a record instead", maxWatchNote))
	}
	token := message.WatchToken
	if len(token) > 512 || strings.ContainsAny(token, " \t\r\n") {
		return withExit(exitUsage, errors.New("the GitHub token sent with a watch is not a usable bearer token"))
	}
	held := 0
	for _, w := range d.watches.snapshot() {
		if !w.owner().follows(s) {
			continue
		}
		// The same event again is how a seat gives a restarted daemon its token back.
		if w.Kind == message.Event && w.Repo == repo && w.Ref == ref {
			if token != "" {
				d.watchCreds.set(w.ID, token)
				d.nudgeWatches()
			}
			return cl.c.write(frame{Type: "watch_added", ID: message.ID, Watches: []watchView{d.watchView(w, s.name)}})
		}
		held++
	}
	if held >= maxSeatWatches {
		return withExit(exitUsage, fmt.Errorf("this seat already holds %d watches, so cancel one first", held))
	}
	now := time.Now().Round(0).UTC()
	owner := seatRef(s)
	w := eventWatch{ID: watchIDPrefix + randomID(4), Kind: message.Event, Repo: repo, Ref: ref,
		Note: strings.TrimSpace(message.Body), Created: now, Expires: now.Add(watchLife), Role: owner.Role,
		Identity: owner.Identity, Seat: owner.Seat, Session: owner.Session, Started: owner.Started,
		Conversation: owner.Conversation}
	if token != "" {
		d.watchCreds.set(w.ID, token)
	}
	if err := d.watches.add(w); err != nil {
		d.watchCreds.drop(w.ID)
		return fmt.Errorf("the watch was not registered, since it could not be written to disk: %w", err)
	}
	d.logf("%s registered by %s for %s", w.ID, s.name, w.subject())
	d.nudgeWatches()
	return cl.c.write(frame{Type: "watch_added", ID: message.ID, Watches: []watchView{d.watchView(w, s.name)}})
}

func (d *daemon) watchView(w eventWatch, session string) watchView {
	return watchView{ID: w.ID, Kind: w.Kind, Subject: w.subject(), Note: cleanLine(w.Note, maxActivityRunes),
		Expires: w.Expires, Identity: w.Identity, Session: session, Error: d.watches.lastFailure(w.ID)}
}

// listWatches is every watch on this host, including one whose seat is not live.
func (d *daemon) listWatches(cl *client, message frame) error {
	seats := d.liveSeats()
	views := []watchView{}
	for _, w := range d.watches.snapshot() {
		session := ""
		if s := timerSeat(w.owner(), seats); s != nil {
			session = s.name
		}
		views = append(views, d.watchView(w, session))
	}
	return cl.c.write(frame{Type: "watches", ID: message.ID, Watches: views})
}

// cancelWatch is for the watch's own seat, the operator, and roles that may drop mail.
func (d *daemon) cancelWatch(cl *client, message frame) error {
	caller := d.byToken(message.Token)
	if caller == nil && d.clientDescendsFrom(cl, d.sessionRoots()) {
		return withExit(exitUsage, errors.New("a process inside a session must present its session token to cancel a watch"))
	}
	watches := d.watches.snapshot()
	index := slices.IndexFunc(watches, func(w eventWatch) bool { return w.ID == message.Target })
	if index < 0 {
		return withExit(exitUsage, fmt.Errorf("no watch %q is registered. `treectl watch list` shows them", message.Target))
	}
	w := watches[index]
	if caller != nil && !w.owner().follows(caller) && !clearRoles[caller.role] {
		return withExit(exitUsage, fmt.Errorf("%s belongs to %s, and only that seat, the operator or the director cancels it", w.ID, w.Identity))
	}
	d.watchCreds.drop(w.ID)
	if _, err := d.watches.remove(w.ID); err != nil {
		return fmt.Errorf("could not cancel %s: %w", w.ID, err)
	}
	return cl.c.write(frame{Type: "watch_cancelled", ID: message.ID, Text: w.ID + " cancelled"})
}

// nudgeWatches polls soon, so a watch on an event that already happened wakes at once.
func (d *daemon) nudgeWatches() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), watchEvery)
		defer cancel()
		d.pollWatches(ctx, time.Now().Round(0).UTC())
	}()
}

// formatWatchRow is one line of `watch list`.
func formatWatchRow(v watchView) string {
	seat := v.Session
	if seat == "" {
		seat = v.Identity + " (no live seat)"
	}
	row := fmt.Sprintf("%s  %-14s %-44s %s", v.ID, v.Kind, v.Subject, seat)
	if v.Error != "" {
		row += "  unreadable: " + v.Error
	}
	return row
}
