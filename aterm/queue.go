package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

// queueFeature and redirectFeature tell a client the daemon answers those frames. A seat
// at a card cannot be closed while it holds mail, so a director empties it (COI-5354).
const (
	queueFeature    = "queue"
	redirectFeature = "redirect"
)

// heldMessage is one undelivered message as `queue` shows it. Own is a timer or answer
// the seat armed for itself, and Operator is Kai's words, shown only to her client.
type heldMessage struct {
	ID       string    `json:"id"`
	From     string    `json:"from"`
	SentAt   time.Time `json:"sent_at"`
	State    string    `json:"state"`
	Reason   string    `json:"reason,omitempty"`
	Typing   bool      `json:"typing,omitempty"`
	Own      bool      `json:"own,omitempty"`
	Operator bool      `json:"operator,omitempty"`
	Text     string    `json:"text,omitempty"`
}

func newQueueCommand() *cli.Command {
	return &cli.Command{
		Name:          "queue",
		ShellComplete: completeSessionName,
		Usage:         "read a session's undelivered messages, for the operator and the director",
		ArgsUsage:     "<role|identity|seat|session>",
		Description: "Targets resolve as `treehouse close`'s do. Each message prints with its id, sender, age and\n" +
			"body, so a seat held open by a card it never answered can be emptied without losing them.\n" +
			"A timer or answer the seat armed for itself prints marked `own`. Messages Kai composed print\n" +
			"without their text unless her own client asks. `treehouse redirect` moves them to a live\n" +
			"seat of the same role, and `treehouse drop` discards what is left. Only this host's seats.",
		Flags: []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "print the messages as JSON"}},
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 1 {
				return withExit(exitUsage, errors.New("treehouse queue needs one target. `treehouse agents` lists them"))
			}
			name, queued, err := queueTarget(cmd.Args().First())
			if err != nil {
				return err
			}
			if cmd.Bool("json") {
				raw, err := json.MarshalIndent(queued, "", "  ")
				if err != nil {
					return err
				}
				_, err = fmt.Fprintln(cmd.Root().Writer, string(raw))
				return err
			}
			_, err = fmt.Fprint(cmd.Root().Writer, queueText(name, queued, time.Now()))
			return err
		},
	}
}

func newRedirectCommand() *cli.Command {
	return &cli.Command{
		Name:          "redirect",
		ShellComplete: completeSessionName,
		Usage:         "move a session's undelivered messages to a live seat of its role, for the operator and the director",
		ArgsUsage:     "<from> <to>",
		Description: "Both resolve as `treehouse close`'s do, and must be two seats of one role. Each\n" +
			"message not yet being typed goes to the end of <to>'s queue under a daemon line that names the\n" +
			"seat it was sent to and who moved it, and its sender is told. A timer or answer the seat armed\n" +
			"for itself stays, and so does anything Kai composed, so read them with `treehouse queue` and\n" +
			"then `treehouse drop` the rest, which `treehouse close` waits on.\n" +
			"<to> may be `name@host` for a seat of the same role on a linked host, which a stuck seat's host\n" +
			"may not have. Each message is then sent there under the original sender's stamp, and the\n" +
			"sender's receipts come back over the mesh. <from> stays a seat on this host.",
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 2 {
				return withExit(exitUsage, errors.New("treehouse redirect needs the seat to empty and the seat to move its messages to"))
			}
			from, text, err := redirectTarget(cmd.Args().Get(0), cmd.Args().Get(1))
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.Root().Writer, "%s: %s\n", from, text)
			return err
		},
	}
}

// queueText is what `treehouse queue` prints: a line per message, then its body.
func queueText(name string, queued []heldMessage, now time.Time) string {
	if len(queued) == 0 {
		return name + ": no undelivered messages\n"
	}
	var out strings.Builder
	fmt.Fprintf(&out, "%s: %d undelivered message(s)\n", name, len(queued))
	for index, m := range queued {
		kind := m.State
		switch {
		case m.Typing:
			kind = "being typed"
		case m.Own:
			kind += ", own"
		case m.Operator:
			kind += ", composed by the operator"
		}
		age := now.Sub(m.SentAt).Round(time.Minute)
		fmt.Fprintf(&out, "%d. %s from %s, sent %s (%s ago), %s\n", index+1, m.ID, m.From, m.SentAt.UTC().Format("2006-01-02 15:04Z"), age, kind)
		for _, line := range strings.Split(m.Text, "\n") {
			if m.Text != "" {
				fmt.Fprintf(&out, "   %s\n", line)
			}
		}
	}
	return out.String()
}

func queueTarget(target string) (string, []heldMessage, error) {
	reply, err := adminRequest(queueFeature, frame{Type: "queue", Target: target})
	return reply.Session, reply.Queued, err
}

func redirectTarget(from, to string) (string, string, error) {
	reply, err := adminRequest(redirectFeature, frame{Type: "redirect", Target: from, To: to})
	return reply.Session, reply.Text, err
}

// adminRequest sends one director-gated frame. The token, when the caller runs in a
// session, is how the daemon learns whether its role may.
func adminRequest(feature string, message frame) (frame, error) {
	c, err := dialDaemon(false)
	if err != nil {
		return frame{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, feature) {
		return frame{}, fmt.Errorf("the running treehouse daemon predates %s. "+
			"It restarts on the upgraded binary after five idle minutes", message.Type)
	}
	for _, name := range []string{message.Target, message.To} {
		if _, host := splitHost(name); host != "" && !(message.Type == "redirect" && slices.Contains(c.features, meshRedirectFeature)) {
			return frame{}, withExit(exitUsage, fmt.Errorf("treehouse %s works on this host's seats, and %q names another host", message.Type, name))
		}
	}
	message.Token = strings.TrimSpace(os.Getenv(sessionTokenEnv))
	reply, err := c.request(message)
	if err != nil && reply.Code != 0 {
		return reply, withExit(reply.Code, err)
	}
	return reply, err
}

// queueCaller is who asks for a director's verb: a director seat, or the operator's
// client, which presents no token.
func (d *daemon) queueCaller(cl *client, token, what string) (*ptySession, error) {
	caller := d.byToken(token)
	switch {
	case caller != nil && !clearRoles[caller.role]:
		return nil, withExit(exitUsage, fmt.Errorf("the %s role may not %s, only the operator and the director do", caller.role, what))
	case caller == nil && d.clientDescendsFrom(cl, d.sessionRoots()):
		return nil, withExit(exitUsage, fmt.Errorf("a process inside a session must present its session token to %s", what))
	}
	return caller, nil
}

// queueSession answers a read of a seat's undelivered messages.
func (d *daemon) queueSession(cl *client, message frame) error {
	target, ref := splitRef(message.Target)
	s, err := d.oneNamed(target, ref != "")
	if err != nil {
		return err
	}
	caller, err := d.queueCaller(cl, message.Token, "read another seat's messages")
	if err != nil {
		return err
	}
	if err := d.staleTarget(caller, ref, s); err != nil {
		return err
	}
	by := "the operator's client"
	if caller != nil {
		by = caller.name
	}
	queued := s.queuedMessages(caller == nil)
	d.logf("queue read on session %s for %s: %d message(s)", s.name, by, len(queued))
	return cl.c.write(frame{Type: "queue", ID: message.ID, Session: s.name, Queued: queued})
}

// queuedMessages is what s holds that no write has started on, in delivery order.
func (s *ptySession) queuedMessages(operator bool) []heldMessage {
	s.mu.Lock()
	pending, sending := slices.Clone(s.pending), s.sending
	s.mu.Unlock()
	queued := make([]heldMessage, 0, len(pending))
	for _, p := range pending {
		snapshot := p.snapshot()
		p.mu.Lock()
		text, human := p.text, p.human
		p.mu.Unlock()
		m := heldMessage{
			ID: snapshot.ID, From: snapshot.From, SentAt: snapshot.sentAt(), State: snapshot.State, Reason: snapshot.Reason,
			Typing: p == sending, Own: ownMessage(p), Operator: human,
		}
		if !human || operator {
			m.Text = text
		}
		queued = append(queued, m)
	}
	return queued
}

// ownMessage is a timer or an answer the daemon queued for the seat that armed it. It
// reads "your own timer", so another seat would take it for its own.
func ownMessage(p *pendingSend) bool {
	return strings.HasPrefix(p.snapshot().ID, timerIDPrefix)
}

// redirectSession moves one seat's undelivered messages to another seat of its role.
func (d *daemon) redirectSession(cl *client, message frame) error {
	_, fromHost := splitHost(message.Target)
	_, toHost := splitHost(message.To)
	if rest, host := splitHost(message.Target); host != "" {
		if !d.isSelfHost(host) {
			return withExit(exitUsage, fmt.Errorf("%s is on %s, and a redirect runs on the host that holds the seat. "+
				"From a director there, `treehouse redirect %s <seat>@<this host>` moves its messages here", rest, host, rest))
		}
		message.Target = rest
	}
	fromName, fromRef := splitRef(message.Target)
	from, err := d.oneNamed(fromName, fromHost != "" || fromRef != "")
	if err != nil {
		return err
	}
	if rest, host := splitHost(message.To); host != "" {
		if !d.isSelfHost(host) {
			caller, err := d.queueCaller(cl, message.Token, "redirect another seat's messages")
			if err != nil {
				return err
			}
			if err := d.staleTarget(caller, fromRef, from); err != nil {
				return err
			}
			return d.redirectRemote(cl, message, from, caller, rest, host)
		}
		message.To = rest
	}
	toName, toRef := splitRef(message.To)
	to, err := d.oneNamed(toName, toHost != "" || toRef != "")
	if err != nil {
		return err
	}
	caller, err := d.queueCaller(cl, message.Token, "redirect another seat's messages")
	if err != nil {
		return err
	}
	switch {
	case from == to:
		return withExit(exitUsage, fmt.Errorf("%s is both ends of the redirect", from.name))
	case from.role != to.role:
		return withExit(exitUsage, fmt.Errorf("%s is a %s and %s is a %s. A redirect keeps a message with a seat of the same role, so name one",
			from.name, from.role, to.name, to.role))
	case caller == to:
		return withExit(exitUsage, fmt.Errorf("%s is this session, which would take its own messages", to.name))
	}
	for _, end := range []struct {
		s   *ptySession
		ref string
	}{{from, fromRef}, {to, toRef}} {
		if err := d.staleTarget(caller, end.ref, end.s); err != nil {
			return err
		}
	}
	by := "the operator's client"
	if caller != nil {
		by = caller.name
	}
	return cl.c.write(frame{Type: "redirected", ID: message.ID, Session: from.name, Text: d.redirectPending(from, to, by)})
}

// redirectPending moves what from has not started typing to to, and says what moved and
// what stayed. A message keeps its sender's stamp and gains a daemon line above it.
func (d *daemon) redirectPending(from, to *ptySession, by string) string {
	moved := from.takeUnless(func(p *pendingSend) bool { return p.human || ownMessage(p) })
	if len(moved) > 0 {
		sent := make([]string, 0, len(moved))
		for _, p := range moved {
			snapshot := p.snapshot()
			sent = append(sent, fmt.Sprintf("%s from %s", snapshot.ID, snapshot.From))
			d.moveMessage(p, from, to, by)
		}
		from.saveMail()
		from.nudge()
		to.saveMail()
		d.pushSessions()
		d.logf("redirect from session %s to %s for %s: %s", from.name, to.name, by, strings.Join(sent, ", "))
	}
	left := from.queuedMessages(false)
	text := fmt.Sprintf("moved %d message(s) to %s", len(moved), to.name)
	if len(moved) > 0 {
		text += ": " + strings.Join(movedIDs(moved), ", ")
	}
	if len(left) > 0 {
		ids := make([]string, 0, len(left))
		for _, m := range left {
			ids = append(ids, m.ID)
		}
		text += fmt.Sprintf(". %d stayed (%s), which `treehouse drop %s` discards", len(left), strings.Join(ids, ", "), from.name)
	}
	return text
}

func movedIDs(moved []*pendingSend) []string {
	ids := make([]string, 0, len(moved))
	for _, p := range moved {
		ids = append(ids, p.snapshot().ID)
	}
	return ids
}

// moveMessage puts p behind to's queue and tells its sender where it went.
func (d *daemon) moveMessage(p *pendingSend, from, to *ptySession, by string) {
	snapshot := p.snapshot()
	p.mu.Lock()
	body := strings.TrimSuffix(p.text, peerReplyLine(p.replyTo))
	p.text = envelope("aterm", "daemon", fmt.Sprintf("this was sent to %s at %s and moved to you by %s, who found it undelivered",
		from.name, snapshot.sentAt().UTC().Format("15:04Z on 2006-01-02"), by)) + "\n" + body
	p.msg.Target = to.name
	sender, remote := p.sender, p.remote
	p.mu.Unlock()
	to.enqueue(p)
	reason := fmt.Sprintf("redirected from %s to %s by %s", from.name, to.name, by)
	p.setState("queued", reason)
	notice := p.snapshot()
	switch {
	case remote != nil:
		go d.tellRemote(remote, eventReceipt, notice)
	case sender != nil:
		deliverReceipt(sender, notice)
	}
}
