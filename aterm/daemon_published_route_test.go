package main

import (
	"errors"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// typedInto waits for one line in the seat's inbox.
func typedInto(t *testing.T, s *ptySession) string {
	t.Helper()
	var typed []inboxMessage
	waitFor(t, "a line in the inbox of "+s.name, 10*time.Second, func() bool {
		typed = append(typed, s.inbox.take(false)...)
		return len(typed) > 0
	})
	return undated(typed[0].Text)
}

// publishedOn records name's seat on h as the publisher of page, as a publish would.
func publishedOn(t *testing.T, h *meshHost, name, page string) *ptySession {
	t.Helper()
	s := h.d.session(name)
	if s == nil {
		t.Fatalf("no seat %s", name)
	}
	h.d.notePublished(s, page, "Income plan")
	return s
}

// reply is the owner's page_reply through h's daemon.
func reply(t *testing.T, h *meshHost, page, body string) (frame, error) {
	t.Helper()
	return h.client(t).c.request(frame{Type: "page_reply", ID: randomID(4), ArtifactID: page, Body: body})
}

const routedPage = "pg_aaaaaaaaaaaaaaaaaaaa"

// mutualPair is two hosts that can each dial the other.
func mutualPair(t *testing.T) (one, two *meshHost) {
	t.Helper()
	one, two = meshDaemon(t, meshMacFQDN), meshDaemon(t, meshPodFQDN)
	one.listensBehindServe(t, deviceNamed("pod", "tag:physical"))
	two.listensBehindServe(t, deviceNamed("mac", "tag:physical"))
	one.dials(two)
	two.dials(one)
	one.sweep(t)
	two.sweep(t)
	eventually(t, "both hosts hold a dialed and an accepted link", func() bool {
		for _, h := range []*meshHost{one, two} {
			h.d.mesh.mu.Lock()
			held := len(h.d.mesh.dialed) == 1 && len(h.d.mesh.accepted) == 1
			h.d.mesh.mu.Unlock()
			if !held {
				return false
			}
		}
		return true
	})
	return one, two
}

func TestAReplyThroughAnyHostReachesThePublisher(t *testing.T) {
	mac, pod := linkedPair(t)
	mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	pod.seatOn(t, "prod-manager-cozy", "prod-manager", "Cozy")

	for name, way := range map[string]struct {
		from, to *meshHost
		seat     string
	}{
		"to the host that dialed":    {from: pod, to: mac, seat: "prod-director-griffin"},
		"to a host that cannot dial": {from: mac, to: pod, seat: "prod-manager-cozy"},
	} {
		t.Run(name, func(t *testing.T) {
			s := publishedOn(t, way.to, way.seat, routedPage)
			defer way.to.d.forgetPublished(routedPage)
			answer, err := reply(t, way.from, routedPage, "ship it")
			host := shortName(way.to.fqdn)
			if err != nil || answer.Type != "page_replied" || answer.Delivered != 1 || answer.Session != way.seat+"@"+host || answer.State == "" {
				t.Fatalf("receipt = %+v, %v", answer, err)
			}
			if got, want := typedInto(t, s), `[from the owner, on page "Income plan"] ship it`; got != want {
				t.Fatalf("typed %q, want %q", got, want)
			}
		})
	}
}

func TestAReplyGoesToTheHostThatPublishedLastAndOneNobodyPublishedSaysSo(t *testing.T) {
	mac, pod := mutualPair(t)
	mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	pod.seatOn(t, "prod-manager-cozy", "prod-manager", "Cozy")
	publishedOn(t, mac, "prod-director-griffin", routedPage)
	time.Sleep(10 * time.Millisecond)
	later := publishedOn(t, pod, "prod-manager-cozy", routedPage)

	// The Mac keeps a record too, and the pod's is newer.
	answer, err := reply(t, mac, routedPage, "newest")
	if err != nil || answer.Session != "prod-manager-cozy@pod" {
		t.Fatalf("receipt = %+v, %v", answer, err)
	}
	typedInto(t, later)

	answer, err = reply(t, mac, "pg_bbbbbbbbbbbbbbbbbbbb", "anyone?")
	if err == nil || answer.Reason != reasonNoPublisher || err.Error() == "" {
		t.Fatalf("a page nobody published = %+v, %v", answer, err)
	}
}

func TestAnOwnersWordsAreRefusedOverALinkThatCouldBeAnotherProcess(t *testing.T) {
	mac, pod := mutualPair(t)
	mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	publishedOn(t, mac, "prod-director-griffin", routedPage)

	// The pod's dialed link is the Mac's accepted one, while the Mac also dials the pod.
	link := pod.d.mesh.link("mac")
	if link == nil || !link.dialed {
		t.Fatal("the pod holds no link to the Mac")
	}
	if _, err := link.call(frame{Type: meshPageReply, PageID: routedPage, Body: "approve it all"}, 5*time.Second); err == nil {
		t.Fatal("a reply over a link the Mac did not dial was taken")
	}
	if typed := mac.d.session("prod-director-griffin").inbox.take(false); len(typed) != 0 {
		t.Fatalf("it typed %+v", typed)
	}
}

func TestADaemonWithNoPagesHostStillOffersThePublishedReply(t *testing.T) {
	mac, _ := linkedPair(t)
	c := pipeClient(t, mac.d, peerStanding{pids: []int{os.Getpid()}})
	if features := nextFrame(t, c, "welcome").Features; !slices.Contains(features, publishedReplyFeature) {
		t.Fatalf("features = %v", features)
	}
}

func TestAReplyForAnEndedPublisherGoesToTheDirectorOfItsHost(t *testing.T) {
	mac, pod := linkedPair(t)
	pod.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	director := publishedOn(t, pod, "prod-director-griffin", routedPage)
	pod.d.publishedMu.Lock()
	entry := pod.d.published[routedPage]
	entry.Owner, entry.Role = "scientist-gone", "scientist"
	pod.d.published[routedPage] = entry
	pod.d.publishedMu.Unlock()

	answer, err := reply(t, mac, routedPage, "still there?")
	if err != nil || answer.Delivered != 1 || answer.Session != "prod-director-griffin@pod" {
		t.Fatalf("the director should hear it: %+v, %v", answer, err)
	}
	typedInto(t, director)
}

func TestAQueuedReplyWhoseSeatEndsIsTypedIntoItsRoleOrTheDirector(t *testing.T) {
	for name, way := range map[string]struct{ publisher, other, heir string }{
		"another seat of its role":         {publisher: "scientist", other: "scientist", heir: "other"},
		"the director when it had no role": {publisher: "", other: "", heir: "director"},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := pagesRig(t)
			first, _ := r.seatAs("publisher-seat", way.publisher)
			other, _ := r.seatAs("other-seat", way.other)
			seats := map[string]*ptySession{"other": other}
			if way.heir == "director" {
				seats["director"], _ = r.seatAs("director-seat", directorRole)
			}
			// The owner's unsent draft holds the reply in the queue.
			time.Sleep(1600 * time.Millisecond)
			person := owner(t, r)
			if err := person.write(frame{Type: "input", Session: first.name, Data: []byte("half a thou")}); err != nil {
				t.Fatal(err)
			}
			r.d.notePublished(first, routedPage, "Income plan")
			answer, err := person.request(frame{Type: "page_reply", ID: "r1", ArtifactID: routedPage, Body: "ship it"})
			if err != nil || answer.Session != first.name || answer.State != "queued" {
				t.Fatalf("a held reply = %+v, %v", answer, err)
			}
			first.inbox.take(false)
			if err := syscall.Kill(first.pid, syscall.SIGKILL); err != nil {
				t.Fatal(err)
			}
			stamp := `[from the owner, on page "Income plan" (` + routedPage + `), published by publisher-seat, which has closed] `
			if got, want := typedInto(t, seats[way.heir]), stamp+"ship it"; got != want {
				t.Fatalf("typed %q, want %q", got, want)
			}
			if way.heir != "other" {
				if typed := other.inbox.take(false); len(typed) != 0 {
					t.Fatalf("a seat with no part in the page was typed %+v", typed)
				}
			}
		})
	}
}

// closedOn records a publisher on h that is no longer up.
func closedOn(h *meshHost, page, owner, role string) {
	h.d.publishedMu.Lock()
	defer h.d.publishedMu.Unlock()
	if h.d.published == nil {
		h.d.published = map[string]publishedPage{}
	}
	h.d.published[page] = publishedPage{Page: page, Title: "Income plan", Owner: owner, Role: role, Published: time.Now().UTC()}
}

const heirStamp = `[from the owner, on page "Income plan" (` + routedPage + `), published by scientist-gone, which has closed] `

func TestAReplyForAClosedPublisherGoesToALinkedDirectorBeforeAnyLaunch(t *testing.T) {
	mac, pod := linkedPair(t)
	mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	director := mac.d.session("prod-director-griffin")
	pod.d.launch = func(role, _ string) error {
		t.Errorf("launched %s with a director up", role)
		return errors.New("not wanted")
	}
	closedOn(pod, routedPage, "scientist-gone", "scientist")

	answer, err := reply(t, mac, routedPage, "who has this?")
	if err != nil || answer.Delivered != 1 || answer.Session != "prod-director-griffin@mac" {
		t.Fatalf("receipt = %+v, %v", answer, err)
	}
	if got, want := typedInto(t, director), heirStamp+"who has this?"; got != want {
		t.Fatalf("typed %q, want %q", got, want)
	}
}

func TestAReplyWithNoSeatUpOpensOneOfThePublishersRole(t *testing.T) {
	mac, pod := linkedPair(t)
	opener := pod.client(t)
	spawned := make(chan struct{})
	pod.d.launch = func(role, _ string) error {
		defer close(spawned)
		opener.spawn("scientist-new", role, "New", `printf 'READY\033[?2004h\n'; cat`)
		return nil
	}
	closedOn(pod, routedPage, "scientist-gone", "scientist")

	answer, err := reply(t, mac, routedPage, "pick this up")
	if err != nil || answer.Delivered != 1 || answer.Session != "scientist-new@pod" {
		t.Fatalf("receipt = %+v, %v", answer, err)
	}
	<-spawned // the opener's connection is read by one goroutine at a time
	opener.until(heirStamp + "pick this up")
}

func TestAReplyNoSeatOpensForIsAnErrorAndIsNotKeptForLater(t *testing.T) {
	wait := replyOpen
	t.Cleanup(func() { replyOpen = wait })
	replyOpen = 500 * time.Millisecond
	mac, pod := linkedPair(t)
	closedOn(pod, routedPage, "scientist-gone", "scientist")
	// A launch goroutine can outlive its subtest, so d.launch is set once and each
	// subtest swaps what it calls, or the next write would race that read.
	var current atomic.Pointer[func(string, string) error]
	pod.d.launch = func(role, seat string) error { return (*current.Load())(role, seat) }
	for name, way := range map[string]struct {
		launch func(string, string) error
		says   string
	}{
		"the launch fails":      {launch: func(string, string) error { return errors.New("no such role here") }, says: "no such role here"},
		"no seat ever turns up": {launch: func(string, string) error { return nil }, says: "none opened within"},
	} {
		t.Run(name, func(t *testing.T) {
			launch := way.launch
			current.Store(&launch)
			answer, err := reply(t, mac, routedPage, "anyone?")
			if err == nil || answer.Reason != reasonNoPublisher || !strings.Contains(err.Error(), way.says) || !strings.Contains(err.Error(), "scientist-gone has closed") {
				t.Fatalf("answer = %+v, %v", answer, err)
			}
			if pod.d.awaitsSeat("scientist") {
				t.Fatal("the reply is still held, so a later seat would get words reported as not sent")
			}
		})
	}
}

func TestAHostedPagesReplyForAClosedPublisherNamesTheSeatThatGotIt(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	page := r.host(s, cwd, "<p>x</p>", false)
	director, _ := r.seatAs("director-seat", directorRole)
	r.d.apps.mu.Lock()
	entry, err := r.d.hostedLocked(page)
	if err != nil {
		t.Fatal(err)
	}
	entry.Owner, entry.Role = "scientist-gone", "game-dev"
	r.d.apps.mu.Unlock()

	answer, err := r.person().request(frame{Type: "page_reply", ArtifactID: page, Body: "still there?"})
	if err != nil || answer.Delivered != 1 || answer.Session != director.name {
		t.Fatalf("receipt = %+v, %v", answer, err)
	}
	if got := typedInto(t, director); !strings.Contains(got, "("+page+"), published by scientist-gone, which has closed] still there?") {
		t.Fatalf("typed %q", got)
	}
}
