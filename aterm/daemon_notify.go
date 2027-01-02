package main

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
)

const (
	maxNotifyTitle = 60
	maxNotifyBody  = 140
	// notifyGap is the least time between two notifies from one seat.
	notifyGap = 10 * time.Second
)

// notifyEvent is what a client plays once per id. The daemon keeps it, see notify_log.
type notifyEvent struct {
	ID       string `json:"id"`
	Session  string `json:"session"`
	Role     string `json:"role"`
	Identity string `json:"identity"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	At       string `json:"at"`
	// Page is the Treehouse page a tap opens, in place of the seat.
	Page string `json:"page,omitempty"`
	// Needs marks a ping that asks the person something, by Deadline (RFC 3339), about
	// Link. A missing Needs reads as FYI.
	Needs    bool   `json:"needs,omitempty"`
	Deadline string `json:"deadline,omitempty"`
	Link     string `json:"link,omitempty"`
	// Quiet marks a ping kept for the Notifications page alone: no phone or watch push.
	// pingOutcome sets it on every ping that is neither a need nor asked for.
	Quiet bool `json:"quiet,omitempty"`
}

// notifyAsk is what a notify says beyond its words: whether it needs the person, by
// when, and the record it is about. Asked is a result she requested, pushed like a need.
type notifyAsk struct {
	Needs    bool
	Asked    bool
	Deadline string
	Link     string
	Quiet    bool
	// Legacy is a notify from a seat that cannot say asked, so its silence pushes as it did.
	Legacy bool
}

// maxNotifyLink bounds a link, which only ever names a record.
const maxNotifyLink = 300

// notifyAskOf checks a notify frame's needs_you, deadline and link. A deadline means
// nothing without needs_you, so it is refused rather than dropped.
func notifyAskOf(message frame) (notifyAsk, error) {
	ask := notifyAsk{Needs: message.NeedsYou, Asked: message.Asked, Quiet: message.Quiet}
	if ask.Quiet && (ask.Needs || ask.Asked) {
		return notifyAsk{}, withReason(reasonBadText, withExit(exitUsage, errors.New("a quiet ping pushes nothing, so it cannot set needs_you or asked")))
	}
	if message.Deadline != nil {
		if !ask.Needs {
			return notifyAsk{}, withReason(reasonBadText, withExit(exitUsage, errors.New("a deadline needs needs_you")))
		}
		ask.Deadline = message.Deadline.UTC().Format(time.RFC3339)
	}
	if link := strings.TrimSpace(message.Link); link != "" {
		parsed, err := url.Parse(link)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || len(link) > maxNotifyLink || cleanLine(link, maxNotifyLink) != link || strings.ContainsAny(link, " \t") {
			return notifyAsk{}, withReason(reasonBadText, withExit(exitUsage, errors.New("a link is an https URL of at most 300 characters")))
		}
		ask.Link = link
	}
	return ask, nil
}

// notify answers a coordinator seat's ping for Kai. The token names the seat, and the
// roster must mark its role pinned_by_default. See references/seat-state.md.
func (d *daemon) notify(cl *client, message frame) error {
	sender := d.byToken(message.Token)
	if sender == nil {
		return withExit(exitUsage, errors.New("treectl notify speaks for a session treehouse launched, and this token names no live one"))
	}
	if message.Target != "" || message.Session != "" {
		return withExit(exitUsage, errors.New("notify never names a seat: it speaks for the session its token belongs to"))
	}
	roster, err := d.roster(context.Background())
	if err != nil {
		return withReason(reasonRosterUnavailable, withExit(exitFailure,
			errors.New("the role roster could not be read, so no seat may notify")))
	}
	if !coordinatorRole(roster, sender.role) {
		return withReason(reasonNotCoordinator, withExit(exitUsage,
			errors.New("only a coordinator role may notify Kai, and this seat's role is not one")))
	}
	title, body := cleanLine(message.Title, maxNotifyTitle), cleanLine(message.Body, maxNotifyBody)
	if title == "" || body == "" {
		return withReason(reasonBadText, withExit(exitUsage, errors.New("notify needs a title and a body with text in them")))
	}
	if message.PageID != "" && !pageIDPattern.MatchString(message.PageID) {
		return withExit(exitUsage, errors.New("a page id is pg_ and 20 lowercase base32 characters"))
	}
	ask, err := notifyAskOf(message)
	if err != nil {
		return err
	}
	ask.Legacy = !message.Stated && !ask.Needs && !ask.Asked && !ask.Quiet
	if !d.reserveNotify(sender.name, time.Now()) {
		return withReason(reasonTooSoon, withExit(exitUsage, errors.New("this seat notified a moment ago, so try again after ten seconds")))
	}
	event, delivered, out := d.pingOutcome(sender, title, body, message.PageID, ask)
	push := out.Push.report(notifyPushWait)
	d.logf("notify %s from %s: offered %d, broker %s, push %s (%d of %d)", event.ID, event.Session, delivered, out.Broker, push.State, push.Accepted, push.Tried)
	return cl.c.write(frame{Type: "notified", ID: message.ID, NotifyID: event.ID, Session: event.Session, Delivered: delivered, Broker: out.Broker, PushLeg: &push})
}

// ping puts a coordinator seat's words in front of the person: attached clients, then
// pushes. page is the Treehouse page a tap opens, empty for the seat.
func (d *daemon) ping(sender *ptySession, title, body, page string, ask notifyAsk) (notifyEvent, int) {
	event, delivered, _ := d.pingOutcome(sender, title, body, page, ask)
	return event, delivered
}

// pingOutcome is ping, plus what the broker and Web Push legs did, and the one push gate:
// needs, asked or a legacy sender pushes, and a call site saying nothing is quiet.
func (d *daemon) pingOutcome(sender *ptySession, title, body, page string, ask notifyAsk) (notifyEvent, int, pushOutcome) {
	ask.Quiet = ask.Quiet || !(ask.Needs || ask.Asked || ask.Legacy)
	event := notifyEvent{
		ID: randomID(8), Session: sender.name, Role: sender.role, Identity: sender.identity,
		Title: title, Body: body, At: time.Now().UTC().Format(time.RFC3339), Page: page,
		Needs: ask.Needs, Deadline: ask.Deadline, Link: ask.Link, Quiet: ask.Quiet,
	}
	delivered := d.subscriberCount()
	if err := d.keepAndShowNotice(event); err != nil {
		d.logf("notify %s was not kept: %v", event.ID, err)
	}
	if ask.Quiet {
		return event, delivered, pushOutcome{Broker: brokerSilent, Push: pushLeg{State: pushSilent}}
	}
	tag := "aterm-" + event.Session
	if page != "" {
		tag = "treehouse-page-" + page
	}
	out := d.users.NotifyPush(pushPayload{
		Kind: "notify", Session: event.Session, Role: event.Role, Identity: event.Identity,
		Title: title, Body: body, Tag: tag, Page: page, Note: event.ID,
	})
	return event, delivered, out
}

// pingPage says a coordinator seat published a page. It has its own slot, so a notify
// right after is not refused for it.
func (d *daemon) pingPage(s *ptySession, title, page string, ask notifyAsk) {
	if d.reserveNotify("page:"+s.name, time.Now()) {
		d.ping(s, cleanLine(title, maxNotifyTitle), cleanLine(cmp.Or(s.identity, s.name)+" published a page.", maxNotifyBody), page, ask)
	}
}

// coordinatorRole is whether the roster marks slug as one whose seats start pinned.
func coordinatorRole(roster listedRoster, slug string) bool {
	for _, role := range roster.Roles {
		if role.Slug == slug {
			return role.PinnedByDefault
		}
	}
	return false
}

// reserveNotify takes the seat's slot, or says it already notified within notifyGap.
func (d *daemon) reserveNotify(name string, now time.Time) bool {
	d.notifyMu.Lock()
	defer d.notifyMu.Unlock()
	if last, ok := d.notifyLast[name]; ok && now.Sub(last) < notifyGap {
		return false
	}
	if d.notifyLast == nil {
		d.notifyLast = map[string]time.Time{}
	}
	d.notifyLast[name] = now
	return true
}

func (d *daemon) subscriberCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.subscribers)
}

// The broker leg of a notify: what brokerLink did with the event. brokerSent is handed to
// the link, because the broker answers with no receipt.
const (
	brokerOff         = "off"
	brokerSent        = "sent"
	brokerNoLink      = "no_link"
	brokerUnsupported = "unsupported"
	// brokerSilent is a quiet ping, which neither the broker nor Web Push was given.
	brokerSilent = "silent"
)

// The Web Push leg: pushSending until the fan-out ends, then pushSettled with counts.
const (
	pushDisabled        = "disabled"
	pushNoSubscriptions = "no_subscriptions"
	pushSilent          = "silent"
	pushSending         = "sending"
	pushSettled         = "settled"
	// pushPending is a fan-out still running when the reply had to go.
	pushPending = "pending"
)

// notifyPushWait is how long a notify reply waits for the push services, a var for tests.
var notifyPushWait = 3 * time.Second

// pushCount is how many subscriptions took a fan-out, of those tried.
type pushCount struct{ Accepted, Tried int }

// pushLeg is the daemon's own Web Push for one payload. Settled receives once the fan-out
// ends, and is nil unless State is pushSending.
type pushLeg struct {
	State   string
	Settled <-chan pushCount
}

// pushOutcome is what NotifyPush did with a payload besides offering it to clients.
type pushOutcome struct {
	Broker string
	Push   pushLeg
}

// pushReport is the Web Push leg of a `notified` reply.
type pushReport struct {
	State    string `json:"state"`
	Tried    int    `json:"tried,omitempty"`
	Accepted int    `json:"accepted,omitempty"`
}

// report waits up to wait for a running fan-out, so the reply names what the push
// services answered, and falls back to pushPending when they are slow.
func (l pushLeg) report(wait time.Duration) pushReport {
	if l.Settled == nil {
		return pushReport{State: l.State}
	}
	select {
	case count := <-l.Settled:
		return pushReport{State: pushSettled, Tried: count.Tried, Accepted: count.Accepted}
	case <-time.After(wait):
		return pushReport{State: pushPending}
	}
}
