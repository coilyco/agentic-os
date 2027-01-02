package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A timer survives its daemon's loss (COI-5809): peers hold a replica-set copy, and one
// elected durable peer sends it. See references/seat-timers.md.
const (
	// meshTimersFeature is how a peer says it holds the timers and timer-claims sets.
	meshTimersFeature  = "timer-takeover"
	timersReplicaFile  = "replica-timers.json"
	claimsReplicaFile  = "replica-timer-claims.json"
	maxTimerTombstones = 1024
	// takeoverPrefix names the message a takeover types, apart from the owner's own.
	takeoverPrefix = "takeover-"
)

// timerSettle is how long after a start or a wake a long-late timer waits for the links
// to return, so a peer that took it over can say so first.
var timerSettle = 45 * time.Second

var meshFeatures = []string{meshTimersFeature, effortFeature, pinBudgetFeature}

// timerMirror is one pending timer as peers hold it, and the host that owns it.
type timerMirror struct {
	Origin string    `json:"origin"`
	Timer  seatTimer `json:"timer"`
}

// timerClaim says a host took a timer over. Timer stays on the taker's own claim until
// its message is typed, since the owner drops the original once it hears.
type timerClaim struct {
	Origin string     `json:"origin"`
	ID     string     `json:"id"`
	Due    time.Time  `json:"due"`
	By     string     `json:"by"`
	At     time.Time  `json:"at"`
	Timer  *seatTimer `json:"timer,omitempty"`
}

func timerKey(origin, id string) string { return origin + ":" + id }

// cleanReplica is a peer's timer held to what this host would arm itself. Where it runs
// is the peer's own, so the seat it follows is dropped.
func cleanReplica(t seatTimer) (seatTimer, bool) {
	if !strings.HasPrefix(t.ID, timerIDPrefix) || !safeWord(t.ID) || t.internal() || t.Due.IsZero() ||
		strings.TrimSpace(t.Prompt) == "" || len(t.Prompt) > maxTimerBody || !safeRoleSlug(t.Role) ||
		(t.Identity != "" && !safeIdentity(t.Identity)) {
		return seatTimer{}, false
	}
	return seatTimer{ID: t.ID, Prompt: t.Prompt, Due: t.Due.UTC(), Created: t.Created.UTC(), Role: t.Role,
		Identity: t.Identity, Seat: t.Seat}, true
}

func (d *daemon) loadTimerReplicas() {
	dir := filepath.Dir(d.ledgerDir)
	for set, file := range map[*replicaSet]string{&d.timerSet: timersReplicaFile, &d.claimSet: claimsReplicaFile} {
		if err := set.load(filepath.Join(dir, file)); err != nil {
			d.logf("peers' %s start empty: %v", set.name, err)
		}
	}
}

func (d *daemon) nudgeTimerSync() {
	select {
	case d.timerSync <- struct{}{}:
	default:
	}
}

// keepTimerSync levels the timers set with this host's own and drops any a peer took.
// One goroutine, so two passes never interleave and leave a stale entry.
func (d *daemon) keepTimerSync(done <-chan struct{}) {
	defer d.guard("timer sync")
	for {
		d.syncTimers()
		select {
		case <-done:
			return
		case <-d.timerSync:
		}
	}
}

func (d *daemon) syncTimers() {
	if !d.meshOn.Load() {
		return
	}
	d.dropClaimedTimers()
	d.mirrorTimers()
}

// mirrorTimers brings this host's entries in the timers set level with its own timers.
// Timers the daemon arms for a late answer are not shared.
func (d *daemon) mirrorTimers() {
	origin := d.replicaName()
	kept := map[string]bool{}
	for _, t := range d.timers.snapshot() {
		clean, ok := cleanReplica(t)
		if !ok {
			continue
		}
		value, err := json.Marshal(timerMirror{Origin: origin, Timer: clean})
		if err != nil {
			continue
		}
		key := timerKey(origin, t.ID)
		kept[key] = true
		if held, ok := d.timerSet.get(key); ok && bytes.Equal(held, value) {
			continue
		}
		if _, err := d.timerSet.put(key, value); err != nil {
			d.logf("could not copy %s to peers: %v", t.ID, err)
		}
	}
	for _, entry := range d.timerSet.live() {
		if strings.HasPrefix(entry.Key, origin+":") && !kept[entry.Key] {
			if _, _, err := d.timerSet.remove(entry.Key); err != nil {
				d.logf("could not take %s back from peers: %v", entry.Key, err)
			}
		}
	}
}

// dropClaimedTimers forgets, unsent, each of this host's timers a peer has sent.
func (d *daemon) dropClaimedTimers() {
	origin := d.replicaName()
	for _, claim := range d.timerClaims() {
		if !strings.EqualFold(claim.Origin, origin) {
			continue
		}
		held, err := d.timers.remove(claim.ID)
		if err != nil {
			d.logf("could not forget %s after %s took it: %v", claim.ID, claim.By, err)
		}
		if held {
			d.withdrawQueued(claim.ID)
			d.pushSessions()
			d.logf("%s was taken over by %s, so it is not sent from here", claim.ID, claim.By)
		}
	}
}

// timerClaims is every live claim, held to the key it sits under.
func (d *daemon) timerClaims() []timerClaim {
	var out []timerClaim
	for _, entry := range d.claimSet.live() {
		var claim timerClaim
		if json.Unmarshal(entry.Value, &claim) == nil && safeWord(claim.Origin) && safeWord(claim.ID) &&
			timerKey(claim.Origin, claim.ID) == entry.Key {
			out = append(out, claim)
		}
	}
	return out
}

// heldTimer is a peer's pending timer that no host has taken.
type heldTimer struct {
	Origin string
	Timer  seatTimer
}

// heldTimers is the peers' timers this host holds, soonest first.
func (d *daemon) heldTimers() []heldTimer {
	origin := d.replicaName()
	var out []heldTimer
	for _, entry := range d.timerSet.live() {
		var mirror timerMirror
		if json.Unmarshal(entry.Value, &mirror) != nil || !safeWord(mirror.Origin) || strings.EqualFold(mirror.Origin, origin) ||
			timerKey(mirror.Origin, mirror.Timer.ID) != entry.Key {
			continue
		}
		clean, ok := cleanReplica(mirror.Timer)
		if _, taken := d.claimSet.get(entry.Key); !ok || taken {
			continue
		}
		out = append(out, heldTimer{Origin: mirror.Origin, Timer: clean})
	}
	slices.SortFunc(out, func(a, b heldTimer) int {
		return cmp.Or(a.Timer.Due.Compare(b.Timer.Due), strings.Compare(a.Timer.ID, b.Timer.ID))
	})
	return out
}

// owedClaims is this host's own claims whose message is not yet typed.
func (d *daemon) owedClaims() []timerClaim {
	origin := d.replicaName()
	var out []timerClaim
	for _, claim := range d.timerClaims() {
		if claim.Timer != nil && strings.EqualFold(claim.By, origin) {
			out = append(out, claim)
		}
	}
	return out
}

func (d *daemon) putClaim(claim timerClaim) error {
	value, err := json.Marshal(claim)
	if err != nil {
		return err
	}
	_, err = d.claimSet.put(timerKey(claim.Origin, claim.ID), value)
	return err
}

// finishTakeover forgets what a typed message needed, keeping the claim to refuse a
// second taker.
func (d *daemon) finishTakeover(id string) {
	for _, claim := range d.owedClaims() {
		if claim.ID != id {
			continue
		}
		claim.Timer = nil
		if err := d.putClaim(claim); err != nil {
			d.logf("could not record %s as finished: %v", id, err)
		}
	}
}

// sweepTimerSets drops what no seat would take any more, on the owner's own schedule.
func (d *daemon) sweepTimerSets(now time.Time) {
	for _, entry := range d.timerSet.live() {
		var mirror timerMirror
		if json.Unmarshal(entry.Value, &mirror) == nil && now.Sub(mirror.Timer.Due) > timerDrop {
			_, _, _ = d.timerSet.remove(entry.Key)
		}
	}
	for _, claim := range d.timerClaims() {
		if claim.Timer == nil && now.Sub(claim.Due) > timerDrop {
			_, _, _ = d.claimSet.remove(timerKey(claim.Origin, claim.ID))
		}
	}
}

// timersUnsettled is whether a long-late timer should wait, because this daemon has just
// started or woken and a peer may be about to say it took the timer over.
func (d *daemon) timersUnsettled(now time.Time) bool {
	return d.meshOn.Load() && now.UnixNano() < d.settleUntil.Load()
}

func (d *daemon) holdLateTimers(until time.Time) { d.settleUntil.Store(until.UnixNano()) }

// takeoverElected is whether this host has the lowest name among the linked durable hosts
// that take timers. Two durable hosts that cannot see each other both elect themselves.
func (d *daemon) takeoverElected(owner string) bool {
	if d.hostKind() != hostDurable {
		return false
	}
	me := d.replicaName()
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
	if !d.meshOn.Load() {
		return
	}
	d.sweepTimerSets(now)
	for _, held := range d.heldTimers() {
		t := held.Timer
		if now.Sub(t.Due) <= timerLate || d.timersUnsettled(now) || d.mesh.link(held.Origin) != nil ||
			!d.takeoverElected(held.Origin) {
			continue
		}
		// A timer no seat here could run stays with its home host, which keeps it until it
		// returns, so nothing is claimed, dropped or sent to Kai (COI-6182).
		if d.takeoverSeat(t) == nil {
			if _, seen := d.keptHome.LoadOrStore(timerKey(held.Origin, t.ID), true); !seen {
				d.logf("%s has no %s seat here, so it stays with %s", t.ID, t.Role, held.Origin)
			}
			continue
		}
		claim := timerClaim{Origin: held.Origin, ID: t.ID, Due: t.Due, By: d.replicaName(), At: now.UTC(), Timer: &t}
		if err := d.putClaim(claim); err != nil {
			d.logf("could not keep the claim on %s, so it is not sent: %v", t.ID, err)
			continue
		}
		d.logf("%s is %s past due and %s is unreachable, so this host takes it over",
			t.ID, now.Sub(t.Due).Round(time.Second), held.Origin)
	}
	for _, claim := range d.owedClaims() {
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

// sendTakeover types one claimed timer into a seat here. A seat that went away since the
// claim hands the timer back to its home host instead of dropping it.
func (d *daemon) sendTakeover(claim timerClaim, now time.Time) {
	t, id := *claim.Timer, takeoverPrefix+claim.ID
	if d.timers.busy(id, now) {
		return
	}
	s := d.takeoverSeat(t)
	if s == nil {
		if _, _, err := d.claimSet.remove(timerKey(claim.Origin, claim.ID)); err != nil {
			d.logf("could not hand %s back to %s: %v", claim.ID, claim.Origin, err)
			return
		}
		d.logf("%s lost its %s seat here, so it is handed back to %s", claim.ID, t.Role, claim.Origin)
		return
	}
	p := &pendingSend{
		msg:   peerMessage{ID: id, From: "treehouse timer", Target: s.name, Accepted: now.UTC(), SentAt: t.Due.UTC()},
		text:  takeoverMessage(claim.Origin, claim.By, t),
		shown: cleanLine(t.Prompt, maxNotifyBody),
		done:  make(chan struct{}),
		d:     d,
	}
	d.timers.track(id, p)
	d.logf("%s is taken over from %s, sending it to %s", claim.ID, claim.Origin, s.name)
	s.enqueue(p)
}
