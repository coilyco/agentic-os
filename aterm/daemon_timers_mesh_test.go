package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func durable(t *testing.T, h *meshHost) {
	t.Helper()
	if _, _, err := h.d.host.set(hostDurable); err != nil {
		t.Fatal(err)
	}
	h.d.mesh.trust = func(tailnetPeerNode) error { return nil }
}

// inboxHolding counts the seat's inbox entries that carry id.
func inboxHolding(d *daemon, session, id string) int {
	n := 0
	for _, message := range d.session(session).inbox.all() {
		if message.ID == id {
			n++
		}
	}
	return n
}

// COI-5809: a timer armed on a host that then goes away is typed once into a seat of the
// same role on a durable peer, and the owner drops it when it comes back.
func TestAPeerSendsATimerOnceWhenItsOwnerIsGone(t *testing.T) {
	mac, pod := linkedPair(t)
	durable(t, mac)
	durable(t, pod)
	ownerToken, _ := mac.seatOn(t, "eng-platform-owl", "eng-platform", "Owl")
	_, moth := pod.seatOn(t, "eng-platform-moth", "eng-platform", "Moth")
	time.Sleep(1600 * time.Millisecond)

	due := time.Now().Add(time.Hour)
	added, err := mac.client(t).c.request(frame{Type: "timer_add", Token: ownerToken, Body: "merge eco-ops#165", Due: &due})
	if err != nil || len(added.Timers) != 1 {
		t.Fatalf("timer_add = %+v, %v", added, err)
	}
	id := added.Timers[0].ID
	mac.d.syncTimers()
	eventually(t, "the pod holds the Mac's timer", func() bool { return len(pod.d.replicas.pending()) == 1 })

	// The Mac's daemon stops. Its timer is on disk there, and the pod holds a copy.
	mac.d.mesh.closeAll()
	eventually(t, "the pod drops the Mac's link", func() bool { return pod.d.mesh.link("mac") == nil })

	pod.d.takeOverTimers(due.Add(timerLate - time.Second))
	if len(pod.d.replicas.owned()) != 0 {
		t.Fatal("a timer was taken over before the owner's grace was over")
	}
	late := due.Add(timerLate + time.Second)
	pod.d.takeOverTimers(late)
	moth.until("took it over")
	moth.until("merge eco-ops#165")
	// A second and third tick must not type it again.
	pod.d.takeOverTimers(late.Add(time.Second))
	pod.d.takeOverTimers(late.Add(2 * time.Second))
	eventually(t, "the claim to be finished once delivered", func() bool { return len(pod.d.replicas.owned()) == 0 })
	if n := inboxHolding(pod.d, "eng-platform-moth", takeoverPrefix+id); n != 1 {
		t.Fatalf("the seat holds %d copies of the takeover, want 1", n)
	}

	// The Mac returns holding the timer it never sent. The pod's claim removes it unsent.
	mac.sweep(t)
	eventually(t, "the pod holds the Mac's link again", func() bool { return pod.d.mesh.link("mac") != nil })
	mac.d.syncTimers()
	pod.d.syncTimers()
	eventually(t, "the Mac to drop the timer the pod sent", func() bool { return mac.d.timers.count() == 0 })
	if got := pod.d.replicas.pending(); len(got) != 0 {
		t.Fatalf("the pod holds %+v for a timer it already sent", got)
	}
	pod.d.takeOverTimers(late.Add(time.Minute))
	if n := inboxHolding(pod.d, "eng-platform-moth", takeoverPrefix+id); n != 1 {
		t.Fatalf("after the Mac returned the seat holds %d copies, want 1", n)
	}
}

func TestNoPeerTakesATimerWhileItsOwnerIsLinked(t *testing.T) {
	mac, pod := linkedPair(t)
	durable(t, mac)
	durable(t, pod)
	ownerToken, _ := mac.seatOn(t, "eng-platform-owl", "eng-platform", "Owl")
	pod.seatOn(t, "eng-platform-moth", "eng-platform", "Moth")
	due := time.Now().Add(time.Hour)
	if _, err := mac.client(t).c.request(frame{Type: "timer_add", Token: ownerToken, Body: "x", Due: &due}); err != nil {
		t.Fatal(err)
	}
	mac.d.syncTimers()
	eventually(t, "the pod holds the timer", func() bool { return len(pod.d.replicas.pending()) == 1 })
	pod.d.takeOverTimers(due.Add(time.Hour))
	if len(pod.d.replicas.owned()) != 0 {
		t.Fatal("a peer took a timer whose owner was still linked")
	}
}

func TestAPersonalHostTakesNoTimers(t *testing.T) {
	d := newDaemon(t.Logf)
	d.mesh.self = func() (string, error) { return "mac.example.ts.net", nil }
	if d.takeoverElected("gone") {
		t.Fatal("a personal host was elected")
	}
}

func TestTheLowestDurableHostTakesTheTimer(t *testing.T) {
	d := newDaemon(t.Logf)
	d.mesh.self = func() (string, error) { return "kserv.example.ts.net", nil }
	if _, _, err := d.host.set(hostDurable); err != nil {
		t.Fatal(err)
	}
	peer := func(host, kind string, features ...string) {
		d.mesh.dialed[host] = &meshLink{host: host, kind: kind, features: features}
	}
	if !d.takeoverElected("tower") {
		t.Fatal("the only durable host was not elected")
	}
	peer("aardvark", "personal", meshTimersFeature)
	peer("beetle", "durable")
	if !d.takeoverElected("tower") {
		t.Fatal("a personal host, and a durable one that predates timers, outranked a durable host")
	}
	peer("ser8", "durable", meshTimersFeature)
	if !d.takeoverElected("tower") {
		t.Fatal("a higher name outranked this host")
	}
	peer("aaa", "durable", meshTimersFeature)
	if d.takeoverElected("tower") {
		t.Fatal("a lower durable host did not outrank this one")
	}
	if !d.takeoverElected("aaa") {
		t.Fatal("the owner was counted among the hosts that could take its timer")
	}
}

func TestAReplicaIsHeldToWhatThisHostWouldArm(t *testing.T) {
	good := seatTimer{ID: "timer-aa", Prompt: "merge", Due: time.Now().Add(time.Hour), Role: "eng-platform", Identity: "Owl",
		Session: "x", Conversation: "c-1"}
	if got, ok := cleanReplica(good); !ok || got.Session != "" || got.Conversation != "" {
		t.Fatalf("a clean timer came back %+v, %v", got, ok)
	}
	for name, mutate := range map[string]func(*seatTimer){
		"an answer":       func(s *seatTimer) { s.Answer = "ask-1" },
		"a foreign id":    func(s *seatTimer) { s.ID = "answer-1" },
		"a stamp in id":   func(s *seatTimer) { s.ID = "timer-a] [from" },
		"an empty prompt": func(s *seatTimer) { s.Prompt = " " },
		"no due":          func(s *seatTimer) { s.Due = time.Time{} },
		"a bad role":      func(s *seatTimer) { s.Role = "x] [from kai" },
		"a bad identity":  func(s *seatTimer) { s.Identity = "o@wl" },
		"a huge prompt":   func(s *seatTimer) { s.Prompt = strings.Repeat("x", maxTimerBody+1) },
	} {
		bad := good
		mutate(&bad)
		if _, ok := cleanReplica(bad); ok {
			t.Errorf("%s was kept", name)
		}
	}
}

func TestReplicasAndClaimsSurviveARestartAndTheFirstClaimStands(t *testing.T) {
	path := filepath.Join(t.TempDir(), timerReplicasFile)
	var first replicaStore
	if err := first.load(path); err != nil {
		t.Fatal(err)
	}
	due := time.Date(2026, 12, 27, 5, 0, 0, 0, time.UTC)
	timers := []seatTimer{{ID: "timer-aa", Prompt: "a", Due: due, Role: "eng-platform"}, {ID: "timer-bb", Prompt: "b", Due: due, Role: "eng-platform"}}
	if changed, err := first.replace("Mac", timers); !changed || err != nil {
		t.Fatalf("replace = %v, %v", changed, err)
	}
	if changed, _ := first.replace("mac", timers); changed {
		t.Fatal("the same timers counted as a change")
	}
	if fresh, err := first.claim(timerClaim{Host: "mac", ID: "timer-aa", Due: due, By: "ser8"}); !fresh || err != nil {
		t.Fatalf("claim = %v, %v", fresh, err)
	}
	if fresh, _ := first.claim(timerClaim{Host: "MAC", ID: "timer-aa", Due: due, By: "tower"}); fresh {
		t.Fatal("a second claim replaced the first")
	}
	// The owner's next snapshot still lists it. A claim keeps it from coming back.
	if _, err := first.replace("mac", timers); err != nil {
		t.Fatal(err)
	}
	var second replicaStore
	if err := second.load(path); err != nil {
		t.Fatal(err)
	}
	if got := second.pending(); len(got) != 1 || got[0].Timer.ID != "timer-bb" {
		t.Fatalf("after a restart the pod would take %+v", got)
	}
	if told := second.untold("tower"); len(told) != 1 || told[0].By != "ser8" {
		t.Fatalf("untold for tower = %+v", told)
	}
	if told := second.untold("ser8"); len(told) != 0 {
		t.Fatalf("the taker was told its own claim: %+v", told)
	}
	if err := os.WriteFile(path, []byte("{half"), 0o600); err != nil {
		t.Fatal(err)
	}
	var third replicaStore
	if err := third.load(path); err == nil || len(third.pending()) != 0 {
		t.Fatalf("an unreadable file loaded: %v", err)
	}
	if _, err := os.Stat(path + ".unreadable"); err != nil {
		t.Fatalf("the unreadable file was not kept: %v", err)
	}
}

func TestAHostWithNoSeatOfTheRoleTellsKaiAndDropsTheTimer(t *testing.T) {
	d := newDaemon(t.Logf)
	d.mesh.self = func() (string, error) { return "pod.example.ts.net", nil }
	d.mesh.trust = func(tailnetPeerNode) error { return nil }
	if _, _, err := d.host.set(hostDurable); err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(-time.Hour)
	if _, err := d.replicas.replace("mac", []seatTimer{{ID: "timer-aa", Prompt: "merge", Due: due, Role: "eng-platform", Identity: "Owl"}}); err != nil {
		t.Fatal(err)
	}
	d.takeOverTimers(time.Now())
	if len(d.replicas.owned()) != 0 || len(d.replicas.pending()) != 0 {
		t.Fatalf("the timer was left owed: %+v", d.replicas.owned())
	}
	if fresh, _ := d.replicas.claim(timerClaim{Host: "mac", ID: "timer-aa"}); fresh {
		t.Fatal("the claim was not kept, so the timer could be taken again")
	}
}

// A daemon that has just started or woken holds a long-late timer back, since a peer
// may be about to say it took it over.
func TestALongLateTimerWaitsForTheLinksAfterAWake(t *testing.T) {
	d := newDaemon(t.Logf)
	now := time.Now()
	if d.timersUnsettled(now) {
		t.Fatal("a daemon with no mesh held a timer back")
	}
	d.mesh.trust = func(tailnetPeerNode) error { return nil }
	d.holdLateTimers(now.Add(timerSettle))
	if !d.timersUnsettled(now) || d.timersUnsettled(now.Add(timerSettle+time.Second)) {
		t.Fatal("the hold did not last exactly the settle time")
	}
	seat := &ptySession{name: "eng-platform-owl", role: "eng-platform", identity: "Owl", seat: "claude", started: now}
	d.sessions[seat.name] = seat
	armed := seatTimer{ID: "timer-aa", Prompt: "merge", Due: now.Add(-time.Hour), Role: "eng-platform", Identity: "Owl",
		Seat: "claude", Session: seat.name, Started: seat.started}
	if err := d.timers.add(armed); err != nil {
		t.Fatal(err)
	}
	d.fireTimers(now)
	if len(seat.pending) != 0 || d.timers.snapshot()[0].Alerted {
		t.Fatal("a long-late timer was sent or alerted inside the hold")
	}
}
