package main

import (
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
	h.d.meshOn.Store(true)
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
	eventually(t, "the pod holds the Mac's timer", func() bool { return len(pod.d.heldTimers()) == 1 })

	// The Mac's daemon stops. Its timer is on disk there, and the pod holds a copy.
	mac.d.mesh.closeAll()
	eventually(t, "the pod drops the Mac's link", func() bool { return pod.d.mesh.link("mac") == nil })

	pod.d.takeOverTimers(due.Add(timerLate - time.Second))
	if len(pod.d.owedClaims()) != 0 {
		t.Fatal("a timer was taken over before the owner's grace was over")
	}
	late := due.Add(timerLate + time.Second)
	pod.d.takeOverTimers(late)
	moth.until("took it over")
	moth.until("merge eco-ops#165")
	// A second and third tick must not type it again.
	pod.d.takeOverTimers(late.Add(time.Second))
	pod.d.takeOverTimers(late.Add(2 * time.Second))
	eventually(t, "the claim to be finished once delivered", func() bool { return len(pod.d.owedClaims()) == 0 })
	if n := inboxHolding(pod.d, "eng-platform-moth", takeoverPrefix+id); n != 1 {
		t.Fatalf("the seat holds %d copies of the takeover, want 1", n)
	}

	// The Mac returns holding the timer it never sent. The pod's claim removes it unsent.
	mac.sweep(t)
	eventually(t, "the pod holds the Mac's link again", func() bool { return pod.d.mesh.link("mac") != nil })
	eventually(t, "the Mac hears the claim", func() bool { return len(mac.d.timerClaims()) == 1 })
	mac.d.syncTimers()
	if mac.d.timers.count() != 0 {
		t.Fatal("the Mac kept a timer the pod had sent")
	}
	eventually(t, "the pod to see the Mac's timer withdrawn", func() bool { return len(pod.d.timerSet.live()) == 0 })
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
	eventually(t, "the pod holds the timer", func() bool { return len(pod.d.heldTimers()) == 1 })
	pod.d.takeOverTimers(due.Add(time.Hour))
	if len(pod.d.owedClaims()) != 0 || len(pod.d.timerClaims()) != 0 {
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

func meshOnlyDaemon(t *testing.T, fqdn string) *daemon {
	t.Helper()
	d := newDaemon(t.Logf)
	d.mesh.self = func() (string, error) { return fqdn, nil }
	d.meshOn.Store(true)
	return d
}

func TestAHostMirrorsItsOwnTimersAndWithdrawsThemWhenTheyEnd(t *testing.T) {
	d := meshOnlyDaemon(t, "mac.example.ts.net")
	due := time.Now().Add(time.Hour)
	for _, armed := range []seatTimer{
		{ID: "timer-aa", Prompt: "merge", Due: due, Role: "eng-platform", Identity: "Owl"},
		{ID: "timer-bb", Prompt: "late answer", Due: due, Role: "eng-platform", Answer: "ask-1"},
	} {
		if err := d.timers.add(armed); err != nil {
			t.Fatal(err)
		}
	}
	d.syncTimers()
	if _, ok := d.timerSet.get("mac:timer-aa"); !ok {
		t.Fatal("a pending timer was not shared")
	}
	if _, ok := d.timerSet.get("mac:timer-bb"); ok {
		t.Fatal("a late answer's timer was shared")
	}
	if _, err := d.timers.remove("timer-aa"); err != nil {
		t.Fatal(err)
	}
	d.syncTimers()
	if _, ok := d.timerSet.get("mac:timer-aa"); ok {
		t.Fatal("a delivered timer stayed on the peers")
	}
}

func TestTimersAndClaimsSurviveARestart(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "ledger")
	due := time.Now().Add(-time.Hour)
	first := meshOnlyDaemon(t, "pod.example.ts.net")
	first.ledgerDir = ledger
	first.loadTimerReplicas()
	for _, id := range []string{"timer-aa", "timer-bb"} {
		mirror := `{"origin":"mac","timer":{"id":"` + id + `","prompt":"p","due":"` + due.UTC().Format(time.RFC3339) + `","role":"eng-platform"}}`
		if _, err := first.timerSet.put("mac:"+id, []byte(mirror)); err != nil {
			t.Fatal(err)
		}
	}
	if err := first.putClaim(timerClaim{Origin: "mac", ID: "timer-aa", Due: due, By: "ser8"}); err != nil {
		t.Fatal(err)
	}
	second := meshOnlyDaemon(t, "pod.example.ts.net")
	second.ledgerDir = ledger
	second.loadTimerReplicas()
	if got := second.heldTimers(); len(got) != 1 || got[0].Timer.ID != "timer-bb" {
		t.Fatalf("after a restart the pod would take %+v", got)
	}
}

// COI-6182: a timer no seat here could run stays with its home host, unannounced.
func TestAHostWithNoSeatOfTheRoleLeavesTheTimerWithItsOwner(t *testing.T) {
	d := takeoverRig(t, "timer-aa", "eng-platform", "Owl")
	d.takeOverTimers(time.Now())
	if len(d.timerClaims()) != 0 || len(d.owedClaims()) != 0 {
		t.Fatalf("a timer with no seat of its role was claimed: %+v", d.timerClaims())
	}
	if len(d.heldTimers()) != 1 {
		t.Fatalf("the timer was not kept for its home host: %+v", d.heldTimers())
	}
	d.takeOverTimers(time.Now().Add(time.Second))
	if n := len(d.timerClaims()); n != 0 {
		t.Fatalf("a second pass claimed it: %d", n)
	}
}

// A seat of the role that closes between the claim and the send hands the timer back.
func TestAClaimWhoseSeatWentAwayIsHandedBack(t *testing.T) {
	d := takeoverRig(t, "timer-bb", "eng-platform", "Owl")
	due := time.Now().Add(-time.Hour)
	armed := seatTimer{ID: "timer-bb", Prompt: "merge", Due: due, Role: "eng-platform", Identity: "Owl"}
	if err := d.putClaim(timerClaim{Origin: "mac", ID: "timer-bb", Due: due, By: d.replicaName(), At: time.Now(), Timer: &armed}); err != nil {
		t.Fatal(err)
	}
	d.takeOverTimers(time.Now())
	if len(d.timerClaims()) != 0 || len(d.owedClaims()) != 0 {
		t.Fatalf("a claim with no seat to send it was kept: %+v", d.timerClaims())
	}
}

// COI-6182: a daemon that has just started takes nothing over, since the peer it cannot
// see yet may be about to link. After the settle time it takes the timer.
func TestADaemonJustStartedTakesNoTimerOverUntilItSettles(t *testing.T) {
	mac, pod := linkedPair(t)
	durable(t, mac)
	durable(t, pod)
	ownerToken, _ := mac.seatOn(t, "eng-platform-owl", "eng-platform", "Owl")
	_, moth := pod.seatOn(t, "eng-platform-moth", "eng-platform", "Moth")
	time.Sleep(1600 * time.Millisecond)
	due := time.Now().Add(time.Hour)
	if _, err := mac.client(t).c.request(frame{Type: "timer_add", Token: ownerToken, Body: "merge eco-ops#165", Due: &due}); err != nil {
		t.Fatal(err)
	}
	mac.d.syncTimers()
	eventually(t, "the pod holds the Mac's timer", func() bool { return len(pod.d.heldTimers()) == 1 })
	mac.d.mesh.closeAll()
	eventually(t, "the pod drops the Mac's link", func() bool { return pod.d.mesh.link("mac") == nil })

	late := due.Add(timerLate + time.Second)
	pod.d.holdLateTimers(late.Add(timerSettle))
	pod.d.takeOverTimers(late)
	if len(pod.d.timerClaims()) != 0 {
		t.Fatalf("a timer was taken over inside the settle time: %+v", pod.d.timerClaims())
	}
	pod.d.takeOverTimers(late.Add(timerSettle + time.Second))
	moth.until("took it over")
	if len(pod.d.timerClaims()) != 1 {
		t.Fatalf("the timer was not taken over once the daemon settled: %+v", pod.d.timerClaims())
	}
}

// takeoverRig is a durable pod holding the mirror of a peer's long-late timer.
func takeoverRig(t *testing.T, id, role, identity string) *daemon {
	t.Helper()
	d := meshOnlyDaemon(t, "pod.example.ts.net")
	if _, _, err := d.host.set(hostDurable); err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(-time.Hour)
	mirror := `{"origin":"mac","timer":{"id":"` + id + `","prompt":"merge","due":"` + due.UTC().Format(time.RFC3339) +
		`","role":"` + role + `","identity":"` + identity + `"}}`
	if _, err := d.timerSet.put("mac:"+id, []byte(mirror)); err != nil {
		t.Fatal(err)
	}
	return d
}

// A daemon that has just started or woken holds a long-late timer back, since a peer
// may be about to say it took it over.
func TestALongLateTimerWaitsForTheLinksAfterAWake(t *testing.T) {
	d := newDaemon(t.Logf)
	now := time.Now()
	if d.timersUnsettled(now) {
		t.Fatal("a daemon with no mesh held a timer back")
	}
	d.meshOn.Store(true)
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
