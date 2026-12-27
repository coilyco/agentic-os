package main

import (
	"fmt"
	"time"
)

// maxSendWait caps how long a send holds its reply for the final state.
const maxSendWait = 2 * time.Minute

// finalState is whether a message has nothing left to report.
func finalState(state string) bool { return state == "delivered" || state == "failed" }

// armReceipt asks for a receipt in the sender's inbox once this message is final, for
// one that was not when the sender was answered. See docs/aterm-daemon.md.
func (p *pendingSend) armReceipt() {
	p.mu.Lock()
	p.armed = true
	final := finalState(p.msg.State)
	p.mu.Unlock()
	if final {
		p.sendReceipt()
	}
}

// sendReceipt types the receipt once, and only when one was armed.
func (p *pendingSend) sendReceipt() {
	p.mu.Lock()
	if !p.armed || p.receiptSent || (p.sender == nil && p.remote == nil) {
		p.mu.Unlock()
		return
	}
	p.receiptSent = true
	snapshot, sender, remote, launched := p.msg, p.sender, p.remote, p.launched
	p.mu.Unlock()
	if remote != nil {
		go p.d.tellRemote(remote, eventReceipt, snapshot)
		return
	}
	deliverReceipt(sender, snapshot)
	if line, ok := launchFailureNotice(snapshot, launched); ok {
		tellSender(sender, line)
	}
}

// launchFailureNotice is typed to a sender whose launched seat died before taking its
// message, since the inbox receipt is never typed and queued was all it saw (COI-6051).
func launchFailureNotice(message peerMessage, launched bool) (string, bool) {
	if !launched || message.State != "failed" {
		return "", false
	}
	return receiptText(message), true
}

// deliverReceipt files a daemon-stamped receipt in the sender's inbox, for read_messages.
// It is never typed into the session, where it landed in dialogs and drafts.
func deliverReceipt(sender *ptySession, message peerMessage) {
	select {
	case <-sender.done:
		return
	default:
	}
	sender.inbox.add(inboxMessage{
		ID: randomID(6), From: "aterm daemon", Received: time.Now().UTC(),
		Text: envelope("aterm", "daemon", receiptText(message)),
	})
}

// tellSender queues one daemon-stamped line in the sender's session, unless it ended.
func tellSender(sender *ptySession, text string) {
	select {
	case <-sender.done:
		return
	default:
	}
	notice := &pendingSend{
		msg:  peerMessage{ID: randomID(6), From: "aterm daemon", Target: sender.name, Accepted: time.Now().UTC()},
		text: envelope("aterm", "daemon", text),
		done: make(chan struct{}),
	}
	sender.enqueue(notice)
}

// receiptText names the message and where it landed. It never carries the body.
func receiptText(message peerMessage) string {
	where := message.Session
	if where == "" {
		where = message.Target
	}
	line := fmt.Sprintf("message %s to %s: %s", message.ID, where, message.State)
	if message.Reason != "" {
		line += ": " + message.Reason
	}
	return line
}
