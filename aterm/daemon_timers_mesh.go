package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// A timer survives its daemon's loss (COI-5809): peers mirror it, and one elected durable
// peer sends it. Design: references/seat-timers.md, "When the host is gone".

const (
	// meshTimersFeature is how a peer says it takes mesh_timers and mesh_timer_claim.
	meshTimersFeature   = "mesh-timers"
	timerReplicasFile   = "timer-replicas.json"
	timerReplicasFormat = "aterm.timer-replicas.v1"
	// takeoverPrefix names the message a takeover types, apart from the owner's own.
	takeoverPrefix = "takeover-"
	// maxReplicaTimers bounds what one peer may make this host keep.
	maxReplicaTimers = 500
)

var (
	// timerSyncEvery is how often timers and claims are pushed with nothing changed, so
	// a frame that never arrived is repaired.
	timerSyncEvery = 30 * time.Second
	// timerSettle is how long after a start or a wake a long-late timer waits for the
	// links to return, so a peer that took it over can say so first.
	timerSettle = 45 * time.Second
)

var meshFeatures = []string{meshTimersFeature}

// timerClaim says a host took a timer over. Host is the owner and By the host that took
// it. Timer stays on the taker's own claim until its message is typed.
type timerClaim struct {
	Host  string     `json:"host"`
	ID    string     `json:"id"`
	Due   time.Time  `json:"due"`
	By    string     `json:"by,omitempty"`
	At    time.Time  `json:"at,omitempty"`
	Told  []string   `json:"told,omitempty"`
	Timer *seatTimer `json:"timer,omitempty"`
}

type replicaRecord struct {
	Format string                 `json:"format"`
	Hosts  map[string][]seatTimer `json:"hosts"`
	Claims []timerClaim           `json:"claims"`
}

// replicaStore holds the timers each peer owns and the claims this host has heard of.
type replicaStore struct {
	mu     sync.Mutex
	path   string
	hosts  map[string][]seatTimer
	claims []timerClaim
}

// replicaEntry is one held timer and the host that owns it.
type replicaEntry struct {
	Host  string
	Timer seatTimer
}

func (rs *replicaStore) load(path string) error {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.path, rs.hosts, rs.claims = path, map[string][]seatTimer{}, nil
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		rs.path = ""
		return err
	}
	var record replicaRecord
	if err := json.Unmarshal(raw, &record); err != nil || record.Format != timerReplicasFormat {
		aside := path + ".unreadable"
		if err := os.Rename(path, aside); err != nil {
			rs.path = ""
			return err
		}
		return fmt.Errorf("%s was not an %s record, so it is kept at %s", path, timerReplicasFormat, aside)
	}
	if record.Hosts != nil {
		rs.hosts = record.Hosts
	}
	rs.claims = record.Claims
	return nil
}

// keep replaces the file whole. Caller holds mu. An empty path keeps it in memory.
func (rs *replicaStore) keep() error {
	if rs.path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(replicaRecord{Format: timerReplicasFormat, Hosts: rs.hosts, Claims: rs.claims}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(rs.path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(rs.path+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(rs.path+".tmp", rs.path)
}

func (rs *replicaStore) claimIndex(host, id string) int {
	return slices.IndexFunc(rs.claims, func(c timerClaim) bool { return c.ID == id && strings.EqualFold(c.Host, host) })
}

// replace sets what host owns, minus anything already taken over. It says whether the
// held set changed.
func (rs *replicaStore) replace(host string, timers []seatTimer) (bool, error) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	host = strings.ToLower(host)
	if rs.hosts == nil {
		rs.hosts = map[string][]seatTimer{}
	}
	kept := make([]seatTimer, 0, len(timers))
	for _, t := range timers {
		if rs.claimIndex(host, t.ID) < 0 {
			kept = append(kept, t)
		}
	}
	if slices.EqualFunc(rs.hosts[host], kept, func(a, b seatTimer) bool { return a.ID == b.ID && a.Due.Equal(b.Due) && a.Prompt == b.Prompt }) {
		return false, nil
	}
	if len(kept) == 0 {
		delete(rs.hosts, host)
	} else {
		rs.hosts[host] = kept
	}
	return true, rs.keep()
}

// pending is every held timer no host has taken, soonest first.
func (rs *replicaStore) pending() []replicaEntry {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	var out []replicaEntry
	for host, timers := range rs.hosts {
		for _, t := range timers {
			if rs.claimIndex(host, t.ID) < 0 {
				out = append(out, replicaEntry{Host: host, Timer: t})
			}
		}
	}
	slices.SortFunc(out, func(a, b replicaEntry) int {
		return cmp.Or(a.Timer.Due.Compare(b.Timer.Due), strings.Compare(a.Timer.ID, b.Timer.ID))
	})
	return out
}

// claim records that by took host's timer, and forgets the copy. The first claim
// stands, so a second never moves it. It says whether this one was new.
func (rs *replicaStore) claim(c timerClaim) (bool, error) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	c.Host = strings.ToLower(c.Host)
	if rs.claimIndex(c.Host, c.ID) >= 0 {
		return false, nil
	}
	rs.claims = append(rs.claims, c)
	rs.dropReplica(c.Host, c.ID)
	return true, rs.keep()
}

// dropReplica forgets one held timer. Caller holds mu.
func (rs *replicaStore) dropReplica(host, id string) {
	timers := slices.DeleteFunc(slices.Clone(rs.hosts[host]), func(t seatTimer) bool { return t.ID == id })
	if len(timers) == 0 {
		delete(rs.hosts, host)
		return
	}
	rs.hosts[host] = timers
}

// untold is the claims host has not been told of yet. The taker is never told its own.
func (rs *replicaStore) untold(host string) []timerClaim {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	var out []timerClaim
	for _, c := range rs.claims {
		if !slices.ContainsFunc(c.Told, func(h string) bool { return strings.EqualFold(h, host) }) && !strings.EqualFold(c.By, host) {
			c.Timer = nil
			out = append(out, c)
		}
	}
	return out
}

func (rs *replicaStore) told(c timerClaim, host string) error {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if i := rs.claimIndex(c.Host, c.ID); i >= 0 && !slices.Contains(rs.claims[i].Told, host) {
		rs.claims[i].Told = append(rs.claims[i].Told, host)
		return rs.keep()
	}
	return nil
}

// owned is this host's own claims whose message is not yet typed.
func (rs *replicaStore) owned() []timerClaim {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	var out []timerClaim
	for _, c := range rs.claims {
		if c.Timer != nil {
			out = append(out, c)
		}
	}
	return out
}

// finish forgets what a typed message needed, keeping the claim to refuse a late copy.
func (rs *replicaStore) finish(id string) error {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	changed := false
	for i := range rs.claims {
		if rs.claims[i].ID == id && rs.claims[i].Timer != nil {
			rs.claims[i].Timer, changed = nil, true
		}
	}
	if !changed {
		return nil
	}
	return rs.keep()
}

// sweep drops what no seat would take any more, on the owner's own schedule.
func (rs *replicaStore) sweep(now time.Time) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	changed := false
	rs.claims = slices.DeleteFunc(rs.claims, func(c timerClaim) bool {
		gone := c.Timer == nil && now.Sub(c.Due) > timerDrop
		changed = changed || gone
		return gone
	})
	for host, timers := range rs.hosts {
		kept := slices.DeleteFunc(slices.Clone(timers), func(t seatTimer) bool { return now.Sub(t.Due) > timerDrop })
		if len(kept) != len(timers) {
			changed = true
			if len(kept) == 0 {
				delete(rs.hosts, host)
			} else {
				rs.hosts[host] = kept
			}
		}
	}
	if changed {
		_ = rs.keep()
	}
}

// cleanReplica is a peer's timer held to what this host would arm itself. Where it runs
// is the peer's own, so the seat it follows is dropped.
func cleanReplica(t seatTimer) (seatTimer, bool) {
	if !strings.HasPrefix(t.ID, timerIDPrefix) || !safeWord(t.ID) || t.Answer != "" || t.Due.IsZero() ||
		strings.TrimSpace(t.Prompt) == "" || len(t.Prompt) > maxTimerBody || !safeRoleSlug(t.Role) ||
		(t.Identity != "" && !safeIdentity(t.Identity)) {
		return seatTimer{}, false
	}
	return seatTimer{ID: t.ID, Prompt: t.Prompt, Due: t.Due.UTC(), Created: t.Created.UTC(), Role: t.Role,
		Identity: t.Identity, Seat: t.Seat}, true
}

func (d *daemon) nudgeTimerSync() {
	select {
	case d.timerSync <- struct{}{}:
	default:
	}
}

// keepTimerSync pushes this host's timers and claims to every linked peer, when they
// change, when a link comes up, and on a slow beat.
func (d *daemon) keepTimerSync(done <-chan struct{}) {
	defer d.guard("timer sync")
	ticker := time.NewTicker(timerSyncEvery)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-d.timerSync:
		case <-ticker.C:
		}
		d.syncTimers()
	}
}

// syncTimers is one push to every peer that takes timers.
func (d *daemon) syncTimers() {
	var own []seatTimer
	for _, t := range d.timers.snapshot() {
		if t.Answer == "" {
			own = append(own, t)
		}
	}
	var group sync.WaitGroup
	for _, link := range d.mesh.links() {
		if !link.has(meshTimersFeature) {
			continue
		}
		group.Add(1)
		go func() {
			defer group.Done()
			defer d.guard("timer sync")
			d.syncTimersTo(link, own)
		}()
	}
	group.Wait()
}

func (d *daemon) syncTimersTo(link *meshLink, own []seatTimer) {
	if _, err := link.call(frame{Type: meshTimers, MeshTimers: own}, meshPace.call); err != nil {
		return
	}
	for _, c := range d.replicas.untold(link.host) {
		if _, err := link.call(frame{Type: meshTimerClaim, TimerClaim: &c}, meshPace.call); err != nil {
			return
		}
		if err := d.replicas.told(c, link.host); err != nil {
			d.logf("could not record that %s was told of %s: %v", link.host, c.ID, err)
		}
	}
}

// meshTimersIn keeps the timers a peer says it holds. They are keyed by the host this
// daemon established the link with, never by a name in the frame.
func (d *daemon) meshTimersIn(link *meshLink, message frame) frame {
	var kept []seatTimer
	for _, t := range message.MeshTimers {
		if clean, ok := cleanReplica(t); ok && len(kept) < maxReplicaTimers {
			kept = append(kept, clean)
		}
	}
	changed, err := d.replicas.replace(link.host, kept)
	if err != nil {
		d.logf("could not keep %s's timers: %v", link.host, err)
	}
	if changed {
		d.logf("holding %d timer(s) for %s", len(kept), link.host)
	}
	return frame{}
}

// meshTimerClaimIn records that a peer took a timer over. When the timer is this host's
// own, it is dropped unsent: the peer has sent it.
func (d *daemon) meshTimerClaimIn(link *meshLink, message frame) frame {
	c := message.TimerClaim
	if c == nil || !safeWord(c.Host) || !safeWord(c.ID) || !strings.HasPrefix(c.ID, timerIDPrefix) {
		return frame{Error: "that claim names no usable host and timer", Code: exitUsage}
	}
	if d.isSelfHost(c.Host) {
		held, err := d.timers.remove(c.ID)
		if err != nil {
			d.logf("could not forget %s after %s took it: %v", c.ID, link.host, err)
		}
		if held {
			d.withdrawQueued(c.ID)
			d.pushSessions()
			d.logf("%s was taken over by %s, so it is not sent from here", c.ID, link.host)
		}
		return frame{}
	}
	fresh, err := d.replicas.claim(timerClaim{Host: c.Host, ID: c.ID, Due: c.Due.UTC(), By: strings.ToLower(link.host), At: c.At.UTC()})
	if err != nil {
		d.logf("could not record the claim on %s: %v", c.ID, err)
	}
	if fresh {
		d.logf("%s took %s's %s over", link.host, c.Host, c.ID)
		d.nudgeTimerSync()
	}
	return frame{}
}

// timersUnsettled is whether a long-late timer should wait, because this daemon has just
// started or woken and a peer may be about to say it took the timer over.
func (d *daemon) timersUnsettled(now time.Time) bool {
	return d.mesh.trust != nil && now.UnixNano() < d.settleUntil.Load()
}

func (d *daemon) holdLateTimers(until time.Time) { d.settleUntil.Store(until.UnixNano()) }

// takeoverElected is whether this host has the lowest name among the linked durable hosts
// that take timers. Two durable hosts that cannot see each other both elect themselves.
func (d *daemon) takeoverElected(owner string) bool {
	if d.hostKind() != hostDurable || d.mesh.self == nil {
		return false
	}
	self, err := d.mesh.self()
	if err != nil {
		return false
	}
	me := strings.ToLower(shortName(self))
	for _, link := range d.mesh.links() {
		if link.kind == string(hostDurable) && link.has(meshTimersFeature) && !strings.EqualFold(link.host, owner) &&
			strings.ToLower(link.host) < me {
			return false
		}
	}
	return true
}

// takeOverTimers sends the timers of a host that has gone, and retries the ones whose
// message did not reach a seat.
func (d *daemon) takeOverTimers(now time.Time) {
	if d.mesh.trust == nil {
		return
	}
	d.replicas.sweep(now)
	for _, entry := range d.replicas.pending() {
		t := entry.Timer
		if now.Sub(t.Due) <= timerLate || d.mesh.link(entry.Host) != nil || !d.takeoverElected(entry.Host) {
			continue
		}
		self, _ := d.mesh.self()
		claim := timerClaim{Host: entry.Host, ID: t.ID, Due: t.Due, By: strings.ToLower(shortName(self)), At: now.UTC(), Timer: &t}
		fresh, err := d.replicas.claim(claim)
		if err != nil {
			d.logf("could not keep the claim on %s: %v", t.ID, err)
		}
		if fresh {
			d.logf("%s is %s past due and %s is unreachable, so this host takes it over",
				t.ID, now.Sub(t.Due).Round(time.Second), entry.Host)
			d.nudgeTimerSync()
		}
	}
	for _, claim := range d.replicas.owned() {
		d.sendTakeover(claim, now)
	}
}

// takeoverSeat is a live seat of the timer's role, idle ones first.
func (d *daemon) takeoverSeat(t seatTimer) *ptySession {
	var first *ptySession
	for _, s := range d.liveSeats() {
		if s.role != t.Role {
			continue
		}
		if s.view().State == stateIdle {
			return s
		}
		if first == nil {
			first = s
		}
	}
	return first
}

func takeoverMessage(owner, self string, t seatTimer) string {
	who := cmp.Or(t.Identity, t.Role)
	head := fmt.Sprintf("Timer %s, armed %s by %s on %s, was due %s. %s has been unreachable since, so %s took it over, "+
		"and no other host sends it. %s may already have acted on it, so check the window has not passed.",
		t.ID, t.Created.UTC().Format(time.RFC3339), who, owner, t.Due.UTC().Format(time.RFC3339), owner, self, who)
	return envelope("treehouse", takeoverPrefix+t.ID, head+"\n"+t.Prompt)
}

// sendTakeover types one claimed timer into a seat here. With no seat of the role it
// tells Kai instead, once, naming the host and the due time and none of the prompt.
func (d *daemon) sendTakeover(claim timerClaim, now time.Time) {
	t, id := *claim.Timer, takeoverPrefix+claim.ID
	if d.timers.busy(id, now) {
		return
	}
	self, _ := d.mesh.self()
	s := d.takeoverSeat(t)
	if s == nil {
		body := fmt.Sprintf("%s's timer due %s on %s has no %s seat to take it, so it was not sent.",
			cmp.Or(t.Identity, t.Role), t.Due.UTC().Format("15:04Z"), claim.Host, t.Role)
		d.ping(&ptySession{name: claim.Host, role: t.Role, identity: t.Identity}, "Seat timer not delivered", cleanLine(body, maxNotifyBody), "")
		d.logf("%s has no %s seat here, so Kai was told and it is dropped", claim.ID, t.Role)
		if err := d.replicas.finish(claim.ID); err != nil {
			d.logf("could not record %s as finished: %v", claim.ID, err)
		}
		return
	}
	p := &pendingSend{
		msg:   peerMessage{ID: id, From: "treehouse timer", Target: s.name, Accepted: now.UTC(), SentAt: t.Due.UTC()},
		text:  takeoverMessage(claim.Host, shortName(self), t),
		shown: cleanLine(t.Prompt, maxNotifyBody),
		done:  make(chan struct{}),
		d:     d,
	}
	d.timers.track(id, p)
	d.logf("%s is taken over from %s, sending it to %s", claim.ID, claim.Host, s.name)
	s.enqueue(p)
}
