package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func askPushStatus(t *testing.T, client *conn, id string) pushStatus {
	t.Helper()
	if err := client.write(frame{Type: "push_status", ID: id}); err != nil {
		t.Fatal(err)
	}
	reply := nextFrame(t, client, "push_status")
	if reply.PushStatus == nil {
		t.Fatalf("a push_status reply carries its status: %+v", reply)
	}
	return *reply.PushStatus
}

func TestPushStatusCountsSubscriptionsAndNamesTheLastAcceptedSend(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	bodies := standInPushService(t)
	testDaemonWith(t, daemonOptions{VAPIDKey: mustKey(t)})
	client := dialTest(t).c

	if got := askPushStatus(t, client, "a"); !got.WebPush || got.Subscriptions != 0 || got.LastOK != "" || got.Broker != brokerOff {
		t.Fatalf("a daemon with a key and no subscriber reads on, empty and never sent: %+v", got)
	}

	sub, ua, auth := testSubscription(t, "https://fcm.googleapis.com/fcm/send/phone")
	if err := client.write(frame{Type: "push_subscribe", ID: "s", Push: &sub}); err != nil {
		t.Fatal(err)
	}
	nextFrame(t, client, "push_subscribed")
	if got := askPushStatus(t, client, "b"); got.Subscriptions != 1 || got.LastOK != "" {
		t.Fatalf("a subscriber that was never sent to has no last delivery: %+v", got)
	}

	if err := client.write(frame{Type: "push_test", ID: "t"}); err != nil {
		t.Fatal(err)
	}
	tested := nextFrame(t, client, "push_tested")
	if tested.PushLeg == nil || tested.PushLeg.State != pushSettled || tested.PushLeg.Accepted != 1 || tested.PushLeg.Tried != 1 || tested.Broker != brokerOff {
		t.Fatalf("one subscriber took the test push and there is no broker: %+v %+v", tested.PushLeg, tested.Broker)
	}
	var payload pushPayload
	if err := json.Unmarshal(decryptPush(t, ua, auth, <-bodies), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Kind != "notify" || payload.Title != "Test push" || payload.Tag != pushTestTag || payload.Session != pushTestSession {
		t.Fatalf("the browser gets a titled test, not a seat's ping: %+v", payload)
	}

	got := askPushStatus(t, client, "c")
	at, err := time.Parse(time.RFC3339, got.LastOK)
	if err != nil || time.Since(at) > time.Minute {
		t.Fatalf("an accepted send stamps the last delivery: %+v (%v)", got, err)
	}
}

func TestPushTestSaysPushIsOffWhenTheDaemonHasNoKey(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	testDaemon(t)
	client := dialTest(t).c
	if got := askPushStatus(t, client, "a"); got.WebPush || got.Subscriptions != 0 || got.Broker != brokerOff {
		t.Fatalf("a daemon with no VAPID key still answers, and says it cannot send: %+v", got)
	}
	if err := client.write(frame{Type: "push_test", ID: "t"}); err != nil {
		t.Fatal(err)
	}
	if tested := nextFrame(t, client, "push_tested"); tested.PushLeg == nil || tested.PushLeg.State != pushDisabled {
		t.Fatalf("with no key the test reports the leg disabled: %+v", tested.PushLeg)
	}
}

func TestPushTestIsHeldToOneEveryTenSeconds(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	standInPushService(t)
	testDaemonWith(t, daemonOptions{VAPIDKey: mustKey(t)})
	client := dialTest(t).c
	for _, id := range []string{"one", "two"} {
		if err := client.write(frame{Type: "push_test", ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	nextFrame(t, client, "push_tested")
	if refused := nextFrame(t, client, "error"); refused.ID != "two" {
		t.Fatalf("a second test inside the gap is refused: %+v", refused)
	}
}

func TestALockedRemoteDeviceReadsPushStatusButCannotSendATest(t *testing.T) {
	d, _ := wsDaemon(t)
	if d.lockedOut("push_status") {
		t.Error("push_status is counts and a time, so a locked device may read it")
	}
	if !d.lockedOut("push_test") {
		t.Error("push_test sends an alert to the person's devices, so a remote one unlocks first")
	}
}

func TestPushStoreKeepsTheLastDeliveryAcrossARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "push.json")
	store, err := loadPushStore(path)
	if err != nil {
		t.Fatal(err)
	}
	sub, _, _ := testSubscription(t, "https://fcm.googleapis.com/fcm/send/phone")
	if err := store.add(sub); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2027, 1, 2, 19, 30, 0, 0, time.UTC)
	store.markOK(sub.Endpoint, when)
	reloaded, err := loadPushStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.list(); len(got) != 1 || !got[0].LastOK.Equal(when) {
		t.Fatalf("the last accepted send outlives a restart: %+v", got)
	}
}
