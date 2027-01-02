package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coilyco/agentic-os/aos-cli/roles"
)

// notifyRoster points the daemon's role list at the fixture with the flagged role
// pinned_by_default. Empty flags none.
func notifyRoster(t *testing.T, flagged string) {
	t.Helper()
	table := fixtureRoles(t, fixture(t, "roster.json"))
	for index := range table.Roles {
		table.Roles[index].PinnedByDefault = table.Roles[index].Slug == flagged
	}
	previous := daemonRoleTable
	daemonRoleTable = func() (roles.Document, error) { return table, nil }
	t.Cleanup(func() { daemonRoleTable = previous })
}

// notifyRig is a daemon with a coordinator seat and a worker seat, and their tokens.
func notifyRig(t *testing.T, options daemonOptions) (coordinator, worker string) {
	t.Helper()
	notifyRoster(t, "eng-platform")
	testDaemonWith(t, options)
	boss := dialTest(t)
	boss.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	coordinator = boss.token()
	hand := dialTest(t)
	hand.spawn("scientist-evie", "scientist", "Evie", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	return coordinator, hand.token()
}

// notifyFrame sends a ping that pushes, so it is marked asked. A bare notify is quiet.
func notifyFrame(t *testing.T, token, title, body string) (frame, error) {
	t.Helper()
	return dialTest(t).c.request(frame{Type: "notify", Token: token, Title: title, Body: body, Asked: true})
}

func subscribedClient(t *testing.T) *conn {
	t.Helper()
	c := dialTest(t).c
	if _, err := c.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	return c
}

func TestNotifyFromACoordinatorSeatReachesASubscribedClientOnce(t *testing.T) {
	coordinator, _ := notifyRig(t, daemonOptions{})
	client := subscribedClient(t)
	reply, err := notifyFrame(t, coordinator, "Decision needed", "Ship the pin bump?")
	if err != nil || reply.Type != "notified" || reply.Session != "eng-platform-beetle-ox" || reply.NotifyID == "" || reply.Delivered < 1 {
		t.Fatalf("notify = %+v, %v, want notified with an id and a delivery count", reply, err)
	}
	event := nextFrame(t, client, "notify").Notify
	if event == nil || event.ID != reply.NotifyID || event.Session != "eng-platform-beetle-ox" || event.Role != "eng-platform" ||
		event.Identity != "Beetle-Ox" || event.Title != "Decision needed" || event.Body != "Ship the pin bump?" {
		t.Fatalf("the client's event = %+v", event)
	}
	if _, err := time.Parse(time.RFC3339, event.At); err != nil {
		t.Fatalf("at %q is not RFC 3339: %v", event.At, err)
	}
	// A later subscriber finds it once, flagged so it plays no chime (COI-6389).
	late := subscribedClient(t)
	if replayed := nextFrame(t, late, "notify"); !replayed.Replay || replayed.Notify == nil || replayed.Notify.ID != event.ID {
		t.Fatalf("a late subscriber was sent %+v, want a replay of %s", replayed, event.ID)
	}
}

func TestNotifyIsRefusedWithAReasonAClientCanBranchOn(t *testing.T) {
	coordinator, worker := notifyRig(t, daemonOptions{})
	// In order: only the fourth succeeds, and the fifth is its second within ten seconds.
	for _, test := range []struct {
		name, token, title, body, reason string
		refused                          bool
	}{
		{"a worker seat", worker, "Hello", "World", reasonNotCoordinator, true},
		{"no body", coordinator, "Hello", " \t\n ", reasonBadText, true},
		{"only control characters", coordinator, "\x1b\x07", "World", reasonBadText, true},
		{"the first allowed", coordinator, "Hello", "World", "", false},
		{"a second at once", coordinator, "Hello again", "World", reasonTooSoon, true},
		{"a token that names no seat", "not-a-token", "Hello", "World", "", true},
	} {
		reply, err := notifyFrame(t, test.token, test.title, test.body)
		if !test.refused {
			if err != nil || reply.Type != "notified" {
				t.Fatalf("%s = %+v, %v, want notified", test.name, reply, err)
			}
			continue
		}
		if err == nil || reply.Reason != test.reason {
			t.Fatalf("%s = %+v, %v, want an error with reason %q", test.name, reply, err, test.reason)
		}
	}
}

func TestNotifyCleansAndBoundsItsText(t *testing.T) {
	coordinator, _ := notifyRig(t, daemonOptions{})
	client := subscribedClient(t)
	long := strings.Repeat("é", 200)
	if _, err := notifyFrame(t, coordinator, "a\x1b[31mb\nc"+long, "x\ty\x00"+long); err != nil {
		t.Fatalf("notify: %v", err)
	}
	event := nextFrame(t, client, "notify").Notify
	if strings.ContainsAny(event.Title+event.Body, "\x1b\x00\n\t") || !strings.HasPrefix(event.Title, "a[31mb c") {
		t.Fatalf("control characters should drop and white space read as one space: %q / %q", event.Title, event.Body)
	}
	if len([]rune(event.Title)) > maxNotifyTitle || len([]rune(event.Body)) > maxNotifyBody {
		t.Fatalf("title %d and body %d runes, want at most %d and %d", len([]rune(event.Title)), len([]rune(event.Body)), maxNotifyTitle, maxNotifyBody)
	}
}

// A role list that marks no role as a coordinator lets nobody notify.
func TestNotifyRefusesEverySeatWhileTheRosterMarksNoCoordinator(t *testing.T) {
	notifyRoster(t, "")
	testDaemon(t)
	seat := dialTest(t)
	seat.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 30`)
	reply, err := notifyFrame(t, seat.token(), "Hello", "World")
	if err == nil || reply.Reason != reasonNotCoordinator {
		t.Fatalf("notify = %+v, %v, want not_coordinator", reply, err)
	}
}

func TestNotifyFailsClosedWhenTheRosterCannotBeRead(t *testing.T) {
	previous := daemonRoleTable
	daemonRoleTable = func() (roles.Document, error) { return roles.Document{}, fmt.Errorf("unreadable") }
	t.Cleanup(func() { daemonRoleTable = previous })
	testDaemon(t)
	seat := dialTest(t)
	seat.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 30`)
	reply, err := notifyFrame(t, seat.token(), "Hello", "World")
	if err == nil || reply.Reason != reasonRosterUnavailable {
		t.Fatalf("notify = %+v, %v, want roster_unavailable", reply, err)
	}
}

func TestNotifyPushesToABrowserThatIsNotConnected(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	bodies := standInPushService(t)
	coordinator, _ := notifyRig(t, daemonOptions{VAPIDKey: mustKey(t)})
	browser := dialTest(t).c
	sub, ua, auth := testSubscription(t, "https://fcm.googleapis.com/fcm/send/phone")
	if _, err := browser.request(frame{Type: "push_subscribe", Push: &sub}); err != nil {
		t.Fatal(err)
	}
	_ = browser.Close()
	sent, err := notifyFrame(t, coordinator, "Decision needed", "Ship it?")
	if err != nil {
		t.Fatalf("notify: %v", err)
	}
	select {
	case body := <-bodies:
		var payload pushPayload
		if err := json.Unmarshal(decryptPush(t, ua, auth, body), &payload); err != nil {
			t.Fatal(err)
		}
		want := pushPayload{Kind: "notify", Session: "eng-platform-beetle-ox", Role: "eng-platform", Identity: "Beetle-Ox",
			Title: "Decision needed", Body: "Ship it?", Tag: "aterm-eng-platform-beetle-ox", Note: sent.NotifyID}
		if payload != want {
			t.Fatalf("push = %+v, want %+v", payload, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no push reached the subscribed browser")
	}
}

func TestWelcomeOffersNotify(t *testing.T) {
	testDaemon(t)
	if features := dialTest(t).c.features; !slices.Contains(features, notifyFeature) {
		t.Fatalf("welcome features %v lack %q", features, notifyFeature)
	}
}
