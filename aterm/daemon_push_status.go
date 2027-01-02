package main

import (
	"cmp"
	"errors"
	"time"
)

// pushStatus is what one daemon can say about its own push legs, for a client that asks
// why a host is not reaching the person (COI-6554).
type pushStatus struct {
	// WebPush is whether this daemon holds a VAPID key, so it can send to a browser.
	WebPush       bool `json:"web_push"`
	Subscriptions int  `json:"subscriptions"`
	// LastOK is the newest time a push service took a message, RFC 3339.
	LastOK string `json:"last_ok,omitempty"`
	// Broker is what a notify would do at the broker now: sent, no_link, unsupported or off.
	// The broker gives no receipt, so sent means handed to the link.
	Broker string `json:"broker"`
	// QuestionText is the owner's push.question_text setting, read and never written here.
	QuestionText bool `json:"question_text"`
}

const (
	// pushTestSession is the session a test push names. The broker's event needs one, and
	// no seat has it, so a tap opens the machine and selects nothing.
	pushTestSession = "push-test"
	pushTestTag     = "aterm-push-test"
)

// PushStatus reads the legs without sending. QuestionText is filled by the daemon, which
// holds the broker link and its settings.
func (u *localUsers) PushStatus() pushStatus {
	status := pushStatus{Broker: brokerOff}
	switch {
	case u.brokerState != nil:
		status.Broker = u.brokerState("notify")
	case u.brokerEvent != nil:
		status.Broker = brokerSent
	}
	if !u.push.enabled() {
		return status
	}
	status.WebPush = true
	var newest time.Time
	subs := u.push.store.list()
	status.Subscriptions = len(subs)
	for _, sub := range subs {
		if sub.LastOK.After(newest) {
			newest = sub.LastOK
		}
	}
	if !newest.IsZero() {
		status.LastOK = newest.UTC().Format(time.RFC3339)
	}
	return status
}

// pushStatusFrame answers push_status. A locked remote device may ask: the answer is
// counts and a time, never an endpoint.
func (d *daemon) pushStatusFrame(cl *client, message frame) error {
	status := d.users.PushStatus()
	if link := d.treehouse.Load(); link != nil && link.settings != nil {
		status.QuestionText = link.settings.Bool(link.identity.Owner, settingPushQuestionText, false)
	}
	return cl.c.write(frame{Type: "push_status", ID: message.ID, PushStatus: &status})
}

// pushTestFrame sends one real push through both legs and answers what each did. It
// alerts the person's devices, so a remote device unlocks first, and a seat cannot.
func (d *daemon) pushTestFrame(cl *client, message frame) error {
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot send the operator a test push"); err != nil {
		return err
	}
	if !d.reserveNotify(pushTestSession, time.Now()) {
		return withReason(reasonTooSoon, withExit(exitUsage, errors.New("a test push went out a moment ago, so try again after ten seconds")))
	}
	title := "Test push"
	body := "From " + cmp.Or(d.hostLabel(), "a Treehouse host") + ". If you read this, this host reaches you."
	out := d.users.NotifyPush(pushPayload{Kind: "notify", Session: pushTestSession, Title: title, Body: body, Tag: pushTestTag})
	push := out.Push.report(notifyPushWait)
	d.logf("test push: broker %s, push %s (%d of %d)", out.Broker, push.State, push.Accepted, push.Tried)
	return cl.c.write(frame{Type: "push_tested", ID: message.ID, Broker: out.Broker, PushLeg: &push})
}
