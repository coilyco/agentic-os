package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"
)

// meshPageDirector asks a peer to type a reply into a live director, for a page whose
// host has no seat up to take it.
const meshPageDirector = "mesh_page_director"

// replyOpen bounds the wait for a seat opened for a reply.
var replyOpen = launchWait

// replyRelayed bounds a reply relayed to its publisher, which may be opening a seat.
func replyRelayed() time.Duration { return replyOpen + 30*time.Second }

var errSeatClosed = errors.New("the seat has closed")

// deliverReply types into the publishing seat, or hands the reply on once it has closed.
// The answer names the seat that got it.
func (d *daemon) deliverReply(entry publishedPage, body string) (frame, error) {
	if seat := d.session(entry.Owner); seat != nil && seat.started.Equal(entry.Started) {
		answer, err := d.typeReply(seat, entry, replyLine(entry.Title, body), body, true)
		if !errors.Is(err, errSeatClosed) {
			return answer, err
		}
	}
	return d.handOn(entry, body, true)
}

// handOn gives a closed publisher's reply to a seat of its role here, else a director
// here or on a linked host, else a seat of the role opened here.
func (d *daemon) handOn(entry publishedPage, body string, mayOpen bool) (frame, error) {
	line := heirLine(entry, body)
	for _, role := range []string{entry.Role, directorRole} {
		// An empty role would match any seat that has none.
		if role == "" {
			continue
		}
		if seat := d.session(d.liveSeatOf(role, nil)); seat != nil {
			answer, err := d.typeReply(seat, entry, line, body, mayOpen)
			if !errors.Is(err, errSeatClosed) {
				return answer, err
			}
		}
	}
	if answer, ok := d.relayToDirector(entry, body); ok {
		return answer, nil
	}
	if !mayOpen {
		return frame{}, withReason(reasonNoPublisher, fmt.Errorf("%s has closed and no seat is up to take the reply", entry.Owner))
	}
	return d.openForReply(entry, line, body)
}

// typeReply queues line for seat and waits a moment for the prompt to take it.
func (d *daemon) typeReply(seat *ptySession, entry publishedPage, line, body string, mayOpen bool) (frame, error) {
	pending := d.ownerPending(seat.name, line, body)
	seat.enqueue(pending)
	select {
	case <-pending.done:
	case <-time.After(replyTyped):
	}
	return d.watchReply(seat, pending, entry, body, mayOpen)
}

// watchReply answers for a queued reply. A seat that ends before reading it hands it on.
func (d *daemon) watchReply(seat *ptySession, pending *pendingSend, entry publishedPage, body string, mayOpen bool) (frame, error) {
	pending.whenLost(func() {
		select {
		case <-seat.done:
		default:
			// Dropped or not submitted, so it may still be in that seat's box.
			d.logf("a queued reply on %s failed at %s, which is still up", entry.Page, seat.name)
			return
		}
		d.logf("%s ended before reading a reply on %s, handing it on", seat.name, entry.Page)
		if _, err := d.handOn(entry, body, mayOpen); err != nil {
			d.logf("a reply on %s was lost: %v", entry.Page, err)
		}
	})
	got := pending.snapshot()
	if got.State != "failed" {
		d.logf("a reply on %s is %s for %s", entry.Page, got.State, seat.name)
		return frame{Delivered: 1, Session: seat.name, State: got.State}, nil
	}
	select {
	case <-seat.done:
		return frame{}, errSeatClosed
	default:
		return frame{}, withReason(reasonNoPublisher, fmt.Errorf("%s did not take the reply: %s", seat.name, got.Reason))
	}
}

// ownerPending is the owner's stamped words, waiting for target.
func (d *daemon) ownerPending(target, line, body string) *pendingSend {
	pending := &pendingSend{
		msg:  peerMessage{ID: randomID(6), From: "the owner", Target: target, Accepted: time.Now().UTC()},
		text: line,
		done: make(chan struct{}), d: d,
	}
	pending.shown, pending.cut = bodyHead(body)
	return pending
}

// openForReply opens a seat of the publisher's role and answers once it holds the reply.
func (d *daemon) openForReply(entry publishedPage, line, body string) (frame, error) {
	role := cmp.Or(entry.Role, directorRole)
	fail := func(err error) (frame, error) {
		return frame{}, withReason(reasonNoPublisher, fmt.Errorf("%s has closed and no %s seat took the reply: %w", entry.Owner, role, err))
	}
	if err := d.seatRoom(role); err != nil {
		return fail(err)
	}
	pending := d.ownerPending(role, line, body)
	d.launchFor(pending, role, "", false)
	deadline := time.After(replyOpen)
	for pending.snapshot().State == "launching" {
		select {
		case <-pending.done:
		case <-time.After(100 * time.Millisecond):
		case <-deadline:
			// Taken back, so no later seat gets words the owner was told were not sent.
			if d.dropOrphan(pending) {
				pending.setState("failed", "no seat opened in time")
				return fail(fmt.Errorf("none opened within %s", replyOpen))
			}
		}
	}
	got := pending.snapshot()
	if got.State == "failed" {
		return fail(errors.New(got.Reason))
	}
	if seat := d.session(got.Session); seat != nil {
		return d.watchReply(seat, pending, entry, body, false)
	}
	return frame{Delivered: 1, Session: got.Session, State: got.State}, nil
}

// dropOrphan takes back a held message, false when a seat has already taken it.
func (d *daemon) dropOrphan(pending *pendingSend) bool {
	d.mu.Lock()
	before := len(d.orphans)
	d.orphans = slices.DeleteFunc(d.orphans, func(p *pendingSend) bool { return p == pending })
	waiting := len(d.orphans) < before
	d.mu.Unlock()
	if waiting {
		d.saveOrphans()
	}
	return waiting
}

// relayToDirector asks each linked host in turn to type the reply into a live director.
func (d *daemon) relayToDirector(entry publishedPage, body string) (frame, bool) {
	for _, each := range d.mesh.links() {
		link := d.mesh.replyLink(each.host)
		if link == nil {
			continue
		}
		ask := frame{Type: meshPageDirector, PageID: entry.Page, Title: entry.Title, Session: entry.Owner, Body: body}
		answer, err := link.call(ask, meshPace.call)
		if err == nil && answer.Delivered > 0 {
			return frame{Delivered: 1, Session: answer.Session + "@" + link.host, State: answer.State}, true
		}
	}
	return frame{}, false
}

// meshTakeDirector types a relayed reply into a live director here, else Delivered 0.
func (d *daemon) meshTakeDirector(link *meshLink, message frame) frame {
	body, refusal := d.relayedWords(link, message)
	if refusal != nil {
		return *refusal
	}
	if !pageIDPattern.MatchString(message.PageID) {
		return frame{Error: "that is not a page id", Code: exitUsage}
	}
	seat := d.session(d.liveSeatOf(directorRole, nil))
	if seat == nil {
		return frame{}
	}
	entry := publishedPage{Page: message.PageID, Title: message.Title, Owner: message.Session}
	d.logf("%s relayed a reply on %s for a director", link.host, entry.Page)
	answer, err := d.typeReply(seat, entry, heirLine(entry, body), body, false)
	if err != nil {
		return frame{}
	}
	return answer
}
