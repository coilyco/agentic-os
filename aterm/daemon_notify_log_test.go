package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func logEvent(id string, at time.Time) notifyEvent {
	return notifyEvent{ID: id, Session: "eng-platform-beetle-ox", Role: "eng-platform", Identity: "Beetle-Ox",
		Title: "Decision needed", Body: "Ship it?", At: at.UTC().Format(time.RFC3339)}
}

func TestTheNotifyLogKeepsUnseenNoticesThroughARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), notifyLogFile)
	now := time.Date(2026, 12, 29, 21, 0, 0, 0, time.UTC)
	var log notifyLog
	if err := log.load(path); err != nil {
		t.Fatalf("a missing file is an empty log: %v", err)
	}
	log.now = func() time.Time { return now }
	for _, id := range []string{"a1", "b2", "c3"} {
		if err := log.add(logEvent(id, now)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := log.markSeen("b2"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the log is kept 0600: %v, %v", info, err)
	}
	restarted := notifyLog{now: log.now}
	if err := restarted.load(path); err != nil {
		t.Fatal(err)
	}
	got := restarted.unseen()
	if len(got) != 2 || got[0].ID != "a1" || got[1].ID != "c3" {
		t.Fatalf("a restart keeps the unseen ones, oldest first: %+v", got)
	}
	_ = os.WriteFile(path, []byte(`{"format":"other"}`), 0o600)
	if err := restarted.load(path); err == nil || len(restarted.unseen()) != 0 {
		t.Fatal("a file in another format starts empty and says so")
	}
}

func TestTheNotifyLogKeepsTheNewestTwoHundredForSevenDays(t *testing.T) {
	now := time.Date(2026, 12, 29, 21, 0, 0, 0, time.UTC)
	log := notifyLog{now: func() time.Time { return now }}
	if err := log.add(logEvent("old", now.Add(-7*24*time.Hour-time.Minute))); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < notifyLogKeep+5; i++ {
		if err := log.add(logEvent(randomID(8), now)); err != nil {
			t.Fatal(err)
		}
	}
	got := log.unseen()
	if len(got) != notifyLogKeep {
		t.Fatalf("kept %d, want the newest %d", len(got), notifyLogKeep)
	}
	for _, event := range got {
		if event.ID == "old" {
			t.Fatal("a notice past 7 days is dropped")
		}
	}
}

func TestAPingWithNoClientAttachedIsFoundOnTheNextSubscribeOnceWithNoChime(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{})
	reply, err := notifyFrame(t, coordinator, "Decision needed", "Ship it?")
	if err != nil || reply.NotifyID == "" {
		t.Fatalf("notify = %+v, %v", reply, err)
	}
	phone := subscribedClient(t)
	replayed := nextFrame(t, phone, "notify")
	if !replayed.Replay || replayed.Notify == nil || replayed.Notify.ID != reply.NotifyID || replayed.Notify.Title != "Decision needed" {
		t.Fatalf("the replay = %+v, want a replay of the missed ping", replayed)
	}

	desktop := subscribedClient(t)
	if again := nextFrame(t, desktop, "notify"); !again.Replay || again.Notify.ID != reply.NotifyID {
		t.Fatalf("a second device finds it too: %+v", again)
	}
	cleared, err := phone.request(frame{Type: "notice_seen", NotifyID: reply.NotifyID})
	if err != nil || cleared.Type != "notice_seen" || len(cleared.Unseen) != 0 {
		t.Fatalf("notice_seen = %+v, %v, want an empty unseen list", cleared, err)
	}
	if heard := nextFrame(t, desktop, "notice_seen"); len(heard.Unseen) != 0 {
		t.Fatalf("the other device hears the clear: %+v", heard)
	}
	fresh := subscribedClient(t)
	for deadline := time.Now().Add(400 * time.Millisecond); time.Now().Before(deadline); {
		_ = fresh.raw.SetReadDeadline(deadline)
		got, err := fresh.read()
		if err != nil {
			break
		}
		if got.Type == "notify" {
			t.Fatalf("a cleared ping comes back on subscribe: %+v", got)
		}
	}
	_ = fresh.raw.SetReadDeadline(time.Time{})
}

func TestALiveNotifyIsNotMarkedAReplay(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{})
	client := subscribedClient(t)
	if _, err := notifyFrame(t, coordinator, "Decision needed", "Ship it?"); err != nil {
		t.Fatal(err)
	}
	if live := nextFrame(t, client, "notify"); live.Replay {
		t.Fatalf("a ping sent to an attached client is not a replay: %+v", live)
	}
}

func TestANoticeSeenIsJudgedAsAPinIs(t *testing.T) {
	d, _ := wsDaemon(t)
	device := pipeClient(t, d, peerStanding{web: true, remote: true})
	nextFrame(t, device, "welcome")
	if reply, err := device.request(frame{Type: "notice_seen", NotifyID: "a1b2c3d4"}); err == nil || reply.Reason != reasonPasskeyRequired {
		t.Fatalf("a locked device's notice_seen = %+v, %v, want %s", reply, err, reasonPasskeyRequired)
	}
	wsSession(t, d, true)
	inside := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, inside, "welcome")
	if reply, err := inside.request(frame{Type: "notice_seen", NotifyID: "a1b2c3d4"}); err == nil || reply.Reason != reasonSessionDescendant {
		t.Fatalf("a process inside a seat = %+v, %v, want %s", reply, err, reasonSessionDescendant)
	}
}

// A client that subscribes while a notice is sent gets it once: from its replay if the
// notice was kept first, live if the client was attached first. Never both (COI-6405).
func TestANoticeSentWhileAClientSubscribesArrivesOnce(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	d, _ := wsDaemon(t)
	for round := range 40 {
		client := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
		nextFrame(t, client, "welcome")
		id := fmt.Sprintf("race-%02d", round)
		sent := make(chan error, 1)
		go func() {
			sent <- d.keepAndShowNotice(notifyEvent{ID: id, Title: "t", Body: "b", At: time.Now().UTC().Format(time.RFC3339)})
		}()
		if _, err := client.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
			t.Fatalf("subscribe: %v", err)
		}
		if err := <-sent; err != nil {
			t.Fatal(err)
		}
		copies := 0
		for deadline := time.Now().Add(100 * time.Millisecond); time.Now().Before(deadline); {
			_ = client.raw.SetReadDeadline(deadline)
			got, err := client.read()
			if err != nil {
				break
			}
			if got.Type == "notify" && got.Notify != nil && got.Notify.ID == id {
				copies++
			}
		}
		_ = client.raw.SetReadDeadline(time.Time{})
		if copies != 1 {
			t.Fatalf("round %d: the notice reached the client %d times, want once", round, copies)
		}
		client.Close()
	}
}

func TestNotifyKeepsWhatItAsksAndNotifyLogAnswersNewestFirstWithWhatIsSeen(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{})
	deadline := time.Date(2026, 12, 31, 17, 0, 0, 0, time.FixedZone("x", -8*3600))
	asked, err := dialTest(t).c.request(frame{Type: "notify", Token: coordinator, Title: "Gate", Body: "Approve the pin?",
		NeedsYou: true, Deadline: &deadline, Link: "https://linear.app/coilyco/issue/COI-6416"})
	if err != nil {
		t.Fatalf("a needs_you notify: %v", err)
	}
	time.Sleep(notifyGap + 50*time.Millisecond)
	fyi, err := notifyFrame(t, coordinator, "Done", "Merged.")
	if err != nil {
		t.Fatal(err)
	}
	client := subscribedClient(t)
	if _, err := client.request(frame{Type: "notice_seen", NotifyID: fyi.NotifyID}); err != nil {
		t.Fatal(err)
	}
	log, err := client.request(frame{Type: "notify_log"})
	if err != nil || log.Type != "notify_log" || log.Pings == nil || log.SeenIDs == nil {
		t.Fatalf("notify_log = %+v, %v", log, err)
	}
	pings := *log.Pings
	if len(pings) != 2 || pings[0].ID != fyi.NotifyID || pings[1].ID != asked.NotifyID {
		t.Fatalf("newest first, seen or not: %+v", pings)
	}
	if got := pings[1]; !got.Needs || got.Deadline != "2027-01-01T01:00:00Z" || got.Link != "https://linear.app/coilyco/issue/COI-6416" {
		t.Fatalf("the ask is kept: %+v", got)
	}
	if pings[0].Needs || pings[0].Deadline != "" || pings[0].Link != "" {
		t.Fatalf("a plain notify is FYI: %+v", pings[0])
	}
	if seen := *log.SeenIDs; len(seen) != 1 || seen[0] != fyi.NotifyID {
		t.Fatalf("seen = %v, want only the cleared one", seen)
	}
	if again := nextFrame(t, subscribedClient(t), "notify"); !again.Replay || again.Notify.ID != asked.NotifyID {
		t.Fatalf("the unseen replay still comes on subscribe, only the unseen: %+v", again)
	}
}

func TestNotifyRefusesADeadlineWithNoAskAndALinkThatIsNotHTTPS(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{})
	at := time.Now().Add(time.Hour)
	for _, c := range []struct {
		name string
		f    frame
	}{
		{"a deadline with no needs_you", frame{Deadline: &at}},
		{"an http link", frame{NeedsYou: true, Link: "http://example.com/x"}},
		{"a link with a space", frame{Link: "https://example.com/a b"}},
		{"a link of no host", frame{Link: "https:///x"}},
	} {
		c.f.Type, c.f.Token, c.f.Title, c.f.Body = "notify", coordinator, "Hello", "World"
		if reply, err := dialTest(t).c.request(c.f); err == nil || reply.Reason != reasonBadText {
			t.Errorf("%s = %+v, %v, want %s", c.name, reply, err, reasonBadText)
		}
	}
	if pings, _ := (&notifyLog{}).history(); len(pings) != 0 {
		t.Fatal("an empty log answers an empty list")
	}
}

// COI-6371: a quiet ping lands on the Notifications page and reaches neither push leg.
func TestAQuietNotifyIsKeptAndShownButNeverPushed(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{})
	client := subscribedClient(t)
	reply, err := dialTest(t).c.request(frame{Type: "notify", Token: coordinator, Title: "Pin bump merged", Body: "Nothing to do.", Quiet: true})
	if err != nil {
		t.Fatalf("a quiet notify: %v", err)
	}
	if reply.Broker != brokerSilent || reply.PushLeg == nil || reply.PushLeg.State != pushSilent {
		t.Fatalf("the legs of a quiet ping = %q, %+v, want silent", reply.Broker, reply.PushLeg)
	}
	if live := nextFrame(t, client, "notify"); live.Notify == nil || !live.Notify.Quiet || live.Notify.Needs {
		t.Fatalf("an attached client still gets it, marked quiet: %+v", live)
	}
	if kept, _ := dialTest(t).c.request(frame{Type: "notify_log"}); kept.Pings == nil || len(*kept.Pings) != 1 || !(*kept.Pings)[0].Quiet {
		t.Fatalf("the quiet ping is kept: %+v", kept)
	}
}

func TestANotifyThatIsQuietAndNeedsKaiOrIsAskedForIsRefused(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{})
	for name, f := range map[string]frame{
		"quiet with needs_you": {Quiet: true, NeedsYou: true},
		"quiet with asked":     {Quiet: true, Asked: true},
	} {
		f.Type, f.Token, f.Title, f.Body = "notify", coordinator, "Gate", "Approve?"
		if reply, err := dialTest(t).c.request(f); err == nil || reply.Reason != reasonBadText {
			t.Errorf("%s = %+v, %v, want %s", name, reply, err, reasonBadText)
		}
	}
}

// COI-6371: a notify that states neither needs_you nor asked is quiet by default.
func TestANotifyThatSaysNothingOfNeedOrAskIsQuietByDefault(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{})
	client := subscribedClient(t)
	reply, err := dialTest(t).c.request(frame{Type: "notify", Token: coordinator, Title: "Pin bump merged", Body: "Nothing to do.", Stated: true})
	if err != nil {
		t.Fatalf("a bare notify: %v", err)
	}
	if reply.Broker != brokerSilent || reply.PushLeg == nil || reply.PushLeg.State != pushSilent {
		t.Fatalf("the legs of a bare ping = %q, %+v, want silent", reply.Broker, reply.PushLeg)
	}
	if live := nextFrame(t, client, "notify"); live.Notify == nil || !live.Notify.Quiet {
		t.Fatalf("an attached client gets it marked quiet: %+v", live)
	}
}

// COI-6371: needs_you and asked each open the push legs, and neither is marked quiet.
func TestANotifyThatNeedsKaiOrWasAskedForIsNotQuiet(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{})
	client := subscribedClient(t)
	for name, f := range map[string]frame{
		"needs_you": {NeedsYou: true},
		"asked":     {Asked: true},
	} {
		time.Sleep(notifyGap + 50*time.Millisecond)
		f.Type, f.Token, f.Title, f.Body = "notify", coordinator, "Result "+name, "Here it is."
		reply, err := dialTest(t).c.request(f)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if reply.Broker == brokerSilent || reply.PushLeg == nil || reply.PushLeg.State == pushSilent {
			t.Errorf("%s left the push legs silent: %q, %+v", name, reply.Broker, reply.PushLeg)
		}
		if live := nextFrame(t, client, "notify"); live.Notify == nil || live.Notify.Quiet {
			t.Errorf("%s reached a client marked quiet: %+v", name, live)
		}
	}
}
