package main

import (
	"testing"
	"time"
)

// COI-6517: a seat launched before asked existed cannot say it, so a notify with no flag
// and no stated marker pushes, as every notify did before the default turned quiet.
func TestANotifyFromASeatThatCannotSayAskedPushes(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{})
	client := subscribedClient(t)
	reply, err := dialTest(t).c.request(frame{Type: "notify", Token: coordinator, Title: "Nera invite code", Body: "It is in the record."})
	if err != nil {
		t.Fatalf("a legacy notify: %v", err)
	}
	if reply.Broker == brokerSilent || reply.PushLeg == nil || reply.PushLeg.State == pushSilent {
		t.Fatalf("a legacy notify left the push legs silent: %q, %+v", reply.Broker, reply.PushLeg)
	}
	if live := nextFrame(t, client, "notify"); live.Notify == nil || live.Notify.Quiet {
		t.Fatalf("a legacy notify reached a client marked quiet: %+v", live)
	}
}

// COI-6517: a seat that states both flags false chose silence, and the default holds.
func TestANotifyThatStatesBothFlagsFalseStaysQuiet(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{})
	client := subscribedClient(t)
	reply, err := dialTest(t).c.request(frame{Type: "notify", Token: coordinator, Title: "Pin bump merged", Body: "Nothing to do.", Stated: true, NeedsYou: false, Asked: false})
	if err != nil {
		t.Fatalf("a stated notify: %v", err)
	}
	if reply.Broker != brokerSilent || reply.PushLeg == nil || reply.PushLeg.State != pushSilent {
		t.Fatalf("the legs of a stated-false ping = %q, %+v, want silent", reply.Broker, reply.PushLeg)
	}
	if live := nextFrame(t, client, "notify"); live.Notify == nil || !live.Notify.Quiet {
		t.Fatalf("a stated-false ping reaches a client marked quiet: %+v", live)
	}
}

// COI-6517: an older seat that asked for quiet still gets it, and one that needs Kai is
// kept as a need.
func TestALegacyNotifyKeepsWhatItSaid(t *testing.T) {
	t.Setenv(stateDirEnv, t.TempDir())
	coordinator, _ := notifyRig(t, daemonOptions{})
	client := subscribedClient(t)
	for name, f := range map[string]struct {
		frame frame
		quiet bool
	}{
		"quiet":     {frame{Quiet: true}, true},
		"needs_you": {frame{NeedsYou: true}, false},
	} {
		time.Sleep(notifyGap + 50*time.Millisecond)
		f.frame.Type, f.frame.Token, f.frame.Title, f.frame.Body = "notify", coordinator, "Legacy "+name, "Said it."
		reply, err := dialTest(t).c.request(f.frame)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if silent := reply.Broker == brokerSilent; silent != f.quiet {
			t.Errorf("%s: broker %q, want quiet=%v", name, reply.Broker, f.quiet)
		}
		if live := nextFrame(t, client, "notify"); live.Notify == nil || live.Notify.Quiet != f.quiet {
			t.Errorf("%s reached a client as %+v, want quiet=%v", name, live.Notify, f.quiet)
		}
	}
}

// COI-6517: the notify tool carries asked to the daemon, and every frame it builds states
// its flags, so only an older seat looks legacy.
func TestTheNotifyToolCarriesAskedAndStatesItsFlags(t *testing.T) {
	backend := fakeBackend()
	var got notifyArgs
	backend.notify = func(args notifyArgs) (notifyResult, error) {
		got = args
		return notifyResult{ID: "n1"}, nil
	}
	session := mcpClient(t, backend)
	if out, failed := callTool(t, session, "notify_kai", map[string]any{"title": "Answer", "body": "It is 42.", "asked": true}); failed {
		t.Fatalf("notify_kai: %s", out)
	}
	if !got.Asked || got.NeedsYou || got.Quiet {
		t.Fatalf("the backend got %+v, want asked alone", got)
	}
	message, err := notifyRequest(got)
	if err != nil || !message.Stated || !message.Asked || message.NeedsYou {
		t.Fatalf("the frame = %+v, %v, want stated and asked", message, err)
	}
	if bare, _ := notifyRequest(notifyArgs{Title: "t", Body: "b"}); !bare.Stated || bare.Asked || bare.NeedsYou {
		t.Fatalf("a bare frame = %+v, want stated with both flags false", bare)
	}
}
