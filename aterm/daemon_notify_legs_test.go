package main

import (
	"testing"
	"time"
)

// COI-6377: the reply names what each leg did, so a seat cannot read "offered" as "seen".
func TestNotifyReplyNamesBrokerAndPushLegs(t *testing.T) {
	coordinator, _ := notifyRig(t, daemonOptions{})
	reply, err := notifyFrame(t, coordinator, "Decision needed", "Ship it?")
	if err != nil {
		t.Fatalf("notify: %v", err)
	}
	if reply.Broker != brokerOff || reply.PushLeg == nil || reply.PushLeg.State != pushDisabled {
		t.Fatalf("legs = broker %q, push %+v, want off and disabled with no broker or VAPID key", reply.Broker, reply.PushLeg)
	}
}

func TestNotifyReplyCountsWhatThePushServicesAccepted(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	standInPushService(t)
	coordinator, _ := notifyRig(t, daemonOptions{VAPIDKey: mustKey(t)})
	browser := dialTest(t).c
	sub, _, _ := testSubscription(t, "https://fcm.googleapis.com/fcm/send/phone")
	if _, err := browser.request(frame{Type: "push_subscribe", Push: &sub}); err != nil {
		t.Fatal(err)
	}
	_ = browser.Close()
	reply, err := notifyFrame(t, coordinator, "Decision needed", "Ship it?")
	if err != nil || reply.PushLeg == nil || reply.PushLeg.State != pushSettled || reply.PushLeg.Tried != 1 || reply.PushLeg.Accepted != 1 {
		t.Fatalf("notify = %+v, %v, want push settled, 1 tried, 1 accepted", reply.PushLeg, err)
	}
}

func TestNotifyReplySaysWhenNoBrowserIsSubscribed(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{VAPIDKey: mustKey(t)})
	reply, err := notifyFrame(t, coordinator, "Decision needed", "Ship it?")
	if err != nil || reply.PushLeg == nil || reply.PushLeg.State != pushNoSubscriptions {
		t.Fatalf("notify = %+v, %v, want no_subscriptions", reply.PushLeg, err)
	}
}

func TestAPushLegStillRunningReportsPendingNotAccepted(t *testing.T) {
	never := make(chan pushCount)
	got := pushLeg{State: pushSending, Settled: never}.report(10 * time.Millisecond)
	if got.State != pushPending || got.Accepted != 0 {
		t.Fatalf("report = %+v, want pending with nothing accepted", got)
	}
	done := make(chan pushCount, 1)
	done <- pushCount{Accepted: 1, Tried: 2}
	got = pushLeg{State: pushSending, Settled: done}.report(time.Second)
	if got != (pushReport{State: pushSettled, Tried: 2, Accepted: 1}) {
		t.Fatalf("report = %+v, want settled 1 of 2", got)
	}
}

func TestBrokerLinkNamesWhyAnEventWillNotLeave(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	for name, link := range map[string]*brokerLink{
		brokerNoLink:      {d: d},
		brokerUnsupported: {d: d, cur: &brokerSession{}},
		brokerSent:        {d: d, cur: &brokerSession{notifyKind: true}},
	} {
		if got := link.eventState("notify"); got != name {
			t.Errorf("a link for %s said %q", name, got)
		}
	}
	if got := (&brokerLink{d: d, cur: &brokerSession{}}).eventState("done"); got != brokerSent {
		t.Errorf("a done event said %q, want sent without the notify feature", got)
	}
}

func TestANotifyIDReachesOnlyABrokerThatListsNotifyNote(t *testing.T) {
	msg := brokerMsg{Type: "treehouse.reg.event.v1", Kind: "notify", Note: "0123456789abcdef"}
	if got := noteIDForBroker(msg, true); got.Note != msg.Note {
		t.Fatalf("a broker with notify-note gets the id: %+v", got)
	}
	if got := noteIDForBroker(msg, false); got.Note != "" {
		t.Fatalf("an older broker would end the link on it: %+v", got)
	}
}
