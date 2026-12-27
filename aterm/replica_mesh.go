package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Replica sets over the mesh link (COI-5810): pushed as they change, and reconciled on
// link-up and every few minutes. See references/replica.md.
const (
	meshReplicaSync = "mesh_replica_sync"
	meshReplicaPush = "mesh_replica_push"
	// replicaBatchBytes cuts one reply before it passes maxFrame. One entry is at most
	// maxReplicaValue, so a batch always holds one.
	replicaBatchBytes = 3 << 20
	// replicaSyncRounds bounds one reconcile of one set, a guard against a peer that
	// always says more follow.
	replicaSyncRounds = 256
)

// replicaEvery is how often a held link reconciles every set. Tests shorten it.
var replicaEvery = 5 * time.Minute

var replicaBy = regexp.MustCompile(`[^a-z0-9_-]+`)

// replicas is every set this daemon holds, by name, and the clock they share.
type replicas struct {
	mu    sync.Mutex
	clock *replicaClock
	sets  map[string]*replicaSet
}

func newReplicas() *replicas {
	return &replicas{clock: &replicaClock{}, sets: map[string]*replicaSet{}}
}

// replicaName is how this daemon signs its stamps: its tailnet name, which is one per
// daemon and is the name a peer already calls it by.
func (d *daemon) replicaName() string {
	if d.mesh.self == nil {
		return "local"
	}
	self, err := d.mesh.self()
	name := replicaBy.ReplaceAllString(strings.ToLower(shortName(strings.TrimSuffix(self, "."))), "-")
	if err != nil || name == "" {
		return "local"
	}
	return name
}

// registerReplica adds a set under the daemon's clock and name, and pushes its local
// changes to the mesh unless the set already has a local hook.
func (d *daemon) registerReplica(set *replicaSet) *replicaSet {
	set.clock, set.by = d.replica.clock, d.replicaName
	if set.local == nil {
		set.local = func(entries []replicaEntry) { d.replicaPush(set, entries) }
	}
	d.replica.mu.Lock()
	d.replica.sets[set.name] = set
	d.replica.mu.Unlock()
	return set
}

func (d *daemon) replicaNamed(name string) *replicaSet {
	d.replica.mu.Lock()
	defer d.replica.mu.Unlock()
	return d.replica.sets[name]
}

func (d *daemon) replicaAll() []*replicaSet {
	d.replica.mu.Lock()
	defer d.replica.mu.Unlock()
	out := make([]*replicaSet, 0, len(d.replica.sets))
	for _, set := range d.replica.sets {
		out = append(out, set)
	}
	return out
}

// replicaPush sends changed entries to every linked peer, without waiting on any. A peer
// that did not get them has them at the next reconcile.
func (d *daemon) replicaPush(set *replicaSet, entries []replicaEntry) {
	for _, link := range d.mesh.links() {
		go func() {
			defer d.guard("replica push")
			if _, err := link.call(frame{Type: meshReplicaPush, ReplicaSet: set.name, ReplicaEntries: entries}, meshPace.call); err != nil {
				d.logf("could not push %s to %s: %v", set.name, link.host, err)
			}
		}()
	}
}

// batch cuts entries to what one frame carries.
func batch(entries []replicaEntry) (carried []replicaEntry, more bool) {
	size := 0
	for index, each := range entries {
		size += len(each.Value) + len(each.Key) + len(each.At) + 64
		if size > replicaBatchBytes && index > 0 {
			return entries[:index], true
		}
	}
	return entries, false
}

// reconcile brings one set level with a peer: it takes what the peer holds newer, and
// sends what the peer lacks or holds older.
func (d *daemon) reconcile(link *meshLink, set *replicaSet) error {
	for round := range replicaSyncRounds {
		reply, err := link.call(frame{Type: meshReplicaSync, ReplicaSet: set.name, ReplicaHave: set.have()}, meshPace.call)
		if err != nil {
			return err
		}
		if _, err := set.merge(reply.ReplicaEntries); err != nil {
			return err
		}
		if round == 0 {
			if err := d.replicaSend(link, set, set.entriesFor(reply.ReplicaWant)); err != nil {
				return err
			}
		}
		if !reply.ReplicaMore {
			return nil
		}
	}
	return nil
}

// replicaSend pushes entries in frames of bounded size.
func (d *daemon) replicaSend(link *meshLink, set *replicaSet, entries []replicaEntry) error {
	for len(entries) > 0 {
		carried, more := batch(entries)
		if _, err := link.call(frame{Type: meshReplicaPush, ReplicaSet: set.name, ReplicaEntries: carried}, meshPace.call); err != nil {
			return err
		}
		if !more {
			return nil
		}
		entries = entries[len(carried):]
	}
	return nil
}

// reconcileAll runs every set against a peer. A peer that predates a set, or replicas
// altogether, answers an error and is left alone until the next round.
func (d *daemon) reconcileAll(link *meshLink) {
	for _, set := range d.replicaAll() {
		if err := d.reconcile(link, set); err != nil {
			d.logf("could not reconcile %s with %s: %v", set.name, link.host, err)
			return
		}
	}
}

// watchReplicas reconciles a link when it comes up and every replicaEvery until it drops.
func (d *daemon) watchReplicas(link *meshLink, done <-chan struct{}) {
	defer d.guard("replica watch")
	tick := time.NewTicker(replicaEvery)
	defer tick.Stop()
	for {
		d.reconcileAll(link)
		select {
		case <-done:
			return
		case <-tick.C:
		}
	}
}

// meshReplicaSynced answers a peer's reconcile of one set. A set this daemon does not
// hold answers empty, so a newer peer is not an error to an older one.
func (d *daemon) meshReplicaSynced(message frame) frame {
	set := d.replicaNamed(message.ReplicaSet)
	if set == nil {
		return frame{}
	}
	give, want := set.diff(message.ReplicaHave)
	carried, more := batch(give)
	return frame{ReplicaEntries: carried, ReplicaWant: want, ReplicaMore: more}
}

// meshReplicaPushed takes entries a peer sends.
func (d *daemon) meshReplicaPushed(message frame) frame {
	if set := d.replicaNamed(message.ReplicaSet); set != nil {
		if _, err := set.merge(message.ReplicaEntries); err != nil {
			name, _ := json.Marshal(clip(set.name))
			return frame{Error: "could not keep the " + string(name) + " set: " + err.Error(), Code: exitUsage}
		}
	}
	return frame{}
}
