package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// A redirect to `name@host` sends each queued message to that host's daemon as a
// mesh_redirect, which stamps and queues it like a send. COI-5371.
const (
	meshRedirect = "mesh_redirect"
	// meshRedirectFeature says the daemon moves mail to a linked host's seat.
	meshRedirectFeature = "mesh-redirect"
)

// movedMessage is an undelivered message bound for a seat on another host. The receiver
// writes the stamp, and SenderHost is only a host the mover already named in it.
type movedMessage struct {
	// Seat and SeatRole are the seat it was sent to, as the mover names it.
	Seat     string `json:"seat"`
	SeatRole string `json:"seat_role"`
	// SenderRole, SenderIdentity and SenderHost are who sent it. No host is the mover's.
	SenderRole     string    `json:"sender_role"`
	SenderIdentity string    `json:"sender_identity"`
	SenderHost     string    `json:"sender_host,omitempty"`
	Body           string    `json:"body"`
	SentAt         time.Time `json:"sent_at"`
	// By is "role identity" of the director who moved it, or Operator for the client.
	By       string `json:"by,omitempty"`
	Operator bool   `json:"operator,omitempty"`
}

// priorMove opens a text an earlier redirect prefixed, so a second move keeps the body.
const priorMove = envelopeOpen + "aterm daemon] this was sent to "

// movable reads p back into what a peer needs to stamp it again. False means p is not
// the plain stamp of its sender, so it stays.
func movable(p *pendingSend) (movedMessage, bool) {
	snapshot := p.snapshot()
	p.mu.Lock()
	text, replyTo := p.text, p.replyTo
	p.mu.Unlock()
	for strings.HasPrefix(text, priorMove) {
		_, rest, found := strings.Cut(text, "\n")
		if !found {
			return movedMessage{}, false
		}
		text = rest
	}
	role, identity, found := strings.Cut(snapshot.From, " ")
	if !found || role == "aterm" || !safeRoleSlug(role) {
		return movedMessage{}, false
	}
	host := ""
	if at := strings.LastIndex(identity, "@"); at > 0 {
		identity, host = identity[:at], identity[at+1:]
	}
	body, found := strings.CutPrefix(strings.TrimSuffix(text, peerReplyLine(replyTo)), envelopeOpen+snapshot.From+"] ")
	if !found || !safeIdentity(identity) || (host != "" && !safeWord(host)) || strings.TrimSpace(body) == "" || len(body) > maxSendBody {
		return movedMessage{}, false
	}
	return movedMessage{SenderRole: role, SenderIdentity: identity, SenderHost: host, Body: body, SentAt: snapshot.sentAt()}, true
}

// takeOne removes p unless a write has started on it, and says where it was.
func (s *ptySession) takeOne(p *pendingSend) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := slices.Index(s.pending, p)
	if at < 0 || p == s.sending {
		return 0, false
	}
	s.pending = slices.Delete(s.pending, at, at+1)
	return at, true
}

// putBack returns a message takeOne removed, when the other host refused it.
func (s *ptySession) putBack(p *pendingSend, at int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = slices.Insert(s.pending, min(at, len(s.pending)), p)
}

// redirectRemote moves from's queue to a seat on a linked host and answers the client at
// the end. The first refusal ends the run and that message goes back where it was.
func (d *daemon) redirectRemote(cl *client, message frame, from *ptySession, caller *ptySession, toName, host string) error {
	link := d.linkTo(host)
	if link == nil {
		return d.noLink(host)
	}
	name, ref := splitRef(toName)
	if name == "" || strings.Contains(name, "@") {
		return withExit(exitUsage, fmt.Errorf("a redirect to another host names one seat there, as name@%s", host))
	}
	by := "the operator's client"
	if caller != nil {
		by = caller.name
		if ref == "" {
			ref = d.seenRef(caller, name+"@"+link.host)
		}
		if ref == "" {
			return withExit(exitUsage, fmt.Errorf("%s@%s was not in a listing you took, and names are reused. "+
				"Run `treehouse agents` first, or use %s@<ref>@%s", name, link.host, name, link.host))
		}
	}
	target := name
	if ref != "" {
		target += "@" + ref
	}
	go func() {
		defer d.guard("mesh redirect")
		text, err := d.moveOver(link, from, caller, target, by)
		if err != nil {
			_ = cl.c.write(frame{Type: "error", ID: message.ID, Error: caretControls(clipTo(err.Error(), maxBlockedNotice)), Code: exitCodeFor(err)})
			return
		}
		_ = cl.c.write(frame{Type: "redirected", ID: message.ID, Session: from.name, Text: text})
	}()
	return nil
}

// moveOver does the moving for redirectRemote and says what moved and what stayed.
func (d *daemon) moveOver(link *meshLink, from, caller *ptySession, target, by string) (string, error) {
	dest := strings.SplitN(target, "@", 2)[0] + "@" + link.host
	var moved []string
	var refusal error
	stayed := map[string]string{}
	for _, p := range from.queuedPending(func(p *pendingSend) bool { return !p.human && !ownMessage(p) }) {
		payload, ok := movable(p)
		if !ok {
			stayed[p.snapshot().ID] = "not a plain peer message"
			continue
		}
		snapshot := p.snapshot()
		at, taken := from.takeOne(p)
		if !taken {
			continue
		}
		payload.Seat, payload.SeatRole, payload.Operator = from.name, from.role, caller == nil
		if caller != nil {
			payload.By = caller.role + " " + caller.identity
		}
		p.mu.Lock()
		sender, remote, notifyIdle := p.sender, p.remote, p.notifyIdle
		p.mu.Unlock()
		key := link.host + "/" + snapshot.ID
		d.mesh.owe(key, owedReceipt{sender: sender, remote: remote, notifyIdle: notifyIdle, expires: time.Now().Add(owedFor),
			from: snapshot.From, target: dest, accepted: snapshot.sentAt()})
		reply, err := link.call(frame{Type: meshRedirect, SendID: snapshot.ID, Target: target, Moved: &payload,
			Urgent: snapshot.Urgent, Deadline: snapshot.Deadline, NotifyIdle: notifyIdle}, meshPace.call)
		if err == nil && reply.Message == nil {
			err = fmt.Errorf("%s answered without a message state", link.host)
		}
		if err != nil {
			d.mesh.settle(key)
			from.putBack(p, at)
			refusal = err
			break
		}
		// A message taken within the wait has no receipt event coming, and its sender
		// heard "held" long ago, so the reply is the receipt.
		if finalState(reply.Message.State) {
			d.meshNotice(link, frame{Type: meshEvent, Kind: eventReceipt, SendID: snapshot.ID, Message: reply.Message})
		}
		moved = append(moved, fmt.Sprintf("%s from %s", snapshot.ID, snapshot.From))
	}
	if len(moved) > 0 {
		from.saveMail()
		from.nudge()
		d.pushSessions()
		d.logf("redirect from session %s to %s for %s: %s", from.name, dest, by, strings.Join(moved, ", "))
	}
	text := fmt.Sprintf("moved %d message(s) to %s", len(moved), dest)
	if len(moved) > 0 {
		text += ": " + strings.Join(moved, ", ")
	}
	left := from.queuedMessages(false)
	if len(left) > 0 {
		ids := make([]string, 0, len(left))
		for _, m := range left {
			ids = append(ids, m.ID)
		}
		text += fmt.Sprintf(". %d stayed (%s), which `treehouse drop %s` discards", len(left), strings.Join(ids, ", "), from.name)
	}
	if refusal != nil {
		text += ". " + clipTo(refusal.Error(), maxBlockedNotice)
		if len(moved) == 0 {
			return "", refusal
		}
	}
	return text, nil
}

// queuedPending is the queued messages keep selects, in order, that a run may take.
func (s *ptySession) queuedPending(keep func(*pendingSend) bool) []*pendingSend {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*pendingSend
	for _, p := range s.pending {
		if p != s.sending && keep(p) {
			out = append(out, p)
		}
	}
	return out
}

// meshRedirected queues a moved message from the daemon at the other end of link on the
// seat it names. The mover's role is that daemon's word, and is checked again here.
func (d *daemon) meshRedirected(link *meshLink, message frame) frame {
	refuse := func(code int, format string, args ...any) frame {
		return frame{Error: fmt.Sprintf(format, args...), Code: code}
	}
	moved := message.Moved
	if moved == nil || !safeWord(message.SendID) || !safeRoleSlug(moved.SenderRole) || !safeIdentity(moved.SenderIdentity) ||
		(moved.SenderHost != "" && !safeWord(moved.SenderHost)) || !safeWord(moved.Seat) || !safeRoleSlug(moved.SeatRole) {
		return refuse(exitUsage, "that redirect names no usable sender, seat and id")
	}
	by := "the operator on " + link.host
	if !moved.Operator {
		role, identity, found := strings.Cut(moved.By, " ")
		if !found || !clearRoles[role] || !safeIdentity(identity) {
			return refuse(exitUsage, "only the operator and the director may redirect a session's messages to another host")
		}
		by = role + " " + identity + "@" + link.host
	}
	if strings.TrimSpace(moved.Body) == "" || len(moved.Body) > maxSendBody {
		return refuse(exitUsage, "the message is empty or too long")
	}
	name, ref := splitRef(strings.TrimSpace(message.Target))
	if name == "" || strings.Contains(name, "@") || (!moved.Operator && ref == "") {
		return refuse(exitUsage, "a redirect over the mesh names a session on this host and its ref, and is not relayed on")
	}
	s, err := d.oneTarget(name)
	if err != nil {
		return frame{Error: err.Error(), Code: exitCodeFor(err)}
	}
	switch {
	case ref != "" && ref != sessionRef(s.name, s.started):
		return refuse(exitUsage, "%s is a different session now than the one you listed. Run `treehouse agents`", s.name)
	case s.role != moved.SeatRole:
		return refuse(exitUsage, "%s@%s is a %s and %s is a %s. A redirect needs the same role",
			moved.Seat, link.host, moved.SeatRole, s.name, s.role)
	}
	sender := moved.SenderIdentity + "@" + link.host
	if moved.SenderHost != "" {
		sender = moved.SenderIdentity + "@" + moved.SenderHost
	}
	note := fmt.Sprintf("this was sent to %s@%s at %s and moved to you by %s, who found it undelivered",
		moved.Seat, link.host, moved.SentAt.UTC().Format("15:04Z on 2006-01-02"), by)
	pending := &pendingSend{
		msg: peerMessage{ID: message.SendID, From: moved.SenderRole + " " + sender, Target: s.name, Accepted: time.Now().UTC(),
			SentAt: moved.SentAt, Urgent: message.Urgent, Deadline: message.Deadline},
		text:       envelope("aterm", "daemon", note) + "\n" + envelope(moved.SenderRole, sender, moved.Body),
		replyTo:    sender,
		done:       make(chan struct{}),
		d:          d,
		remote:     &remoteSender{host: link.host},
		notifyIdle: message.NotifyIdle,
	}
	pending.shown, pending.cut = bodyHead(moved.Body)
	s.enqueue(pending)
	d.logf("redirect from %s to session %s by %s: %s", link.host, s.name, by, message.SendID)
	select {
	case <-pending.done:
	case <-time.After(3 * time.Second):
	}
	snapshot := pending.snapshot()
	if !finalState(snapshot.State) {
		pending.armReceipt()
	}
	return frame{Message: &snapshot}
}
