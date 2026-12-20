package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// pageReplyFeature is in welcome beside page-store. It tells a client to put its
// reply box on every hosted page.
const pageReplyFeature = "page-reply"

// replyKeyPrefix holds the owner's replies in a page's store. page_store_put refuses
// it, so no page script can leave words there as the owner. See the page-store reference.
const replyKeyPrefix = "treehouse.reply."

const maxReplyTitle = 80

// replyLine stamps a reply. A peer's stamp is `[from <role> <identity>]`, and no
// role has a space, so no seat can produce this one.
func replyLine(title, body string) string {
	title = strings.NewReplacer("]", ")", "[", "(", `"`, "'").Replace(caretControls(title))
	if runes := []rune(title); len(runes) > maxReplyTitle {
		title = string(runes[:maxReplyTitle]) + "..."
	}
	return fmt.Sprintf("%sthe owner, on page \"%s\"] %s", envelopeOpen, title, escapeBody(body))
}

// pageReply keeps the owner's words and types them into the hosting seat. It is its
// own frame, not a store write, so the page inside the frame cannot send one.
func (d *daemon) pageReply(cl *client, message frame) error {
	if !d.keepsPage(message.ArtifactID) {
		return d.publishedReply(cl, message)
	}
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot reply as the owner, use `treehouse send`"); err != nil {
		if reasonFor(err) == reasonPasskeyRequired {
			return withReason(reasonLocked, errors.New("unlock this device before it replies to a page"))
		}
		return err
	}
	body := strings.TrimSpace(message.Body)
	if body == "" {
		return withExit(exitUsage, errors.New("the reply is empty"))
	}
	value, err := json.Marshal(body)
	if err != nil {
		return err
	}
	key := fmt.Sprintf("%s%d-%s", replyKeyPrefix, time.Now().UnixMilli(), randomID(3))
	rev, err := d.storeWrite(message.ArtifactID, key, value, nil, byPerson, nil)
	if err != nil {
		return err
	}
	delivered := 0
	if seat, title := d.replySeat(message.ArtifactID); seat != nil {
		pending := &pendingSend{
			msg:  peerMessage{ID: randomID(6), From: "the owner", Target: seat.name, Accepted: time.Now().UTC()},
			text: replyLine(title, body),
			done: make(chan struct{}), d: d,
		}
		pending.shown, pending.cut = bodyHead(body)
		seat.enqueue(pending)
		if pending.snapshot().State != "failed" {
			delivered = 1
		}
	}
	return cl.c.write(frame{Type: "page_replied", ID: message.ID, ArtifactID: message.ArtifactID, Rev: rev, Delivered: delivered})
}

// keepsPage says whether this daemon hosts the page, rather than it being published.
func (d *daemon) keepsPage(id string) bool {
	if d.requireDurable() != nil {
		return false
	}
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	_, err := d.hostedLocked(id)
	return err == nil
}

// replySeat is the seat that hears a reply (noticeSeat), nil when none is up. The
// reply stays in the store either way.
func (d *daemon) replySeat(id string) (*ptySession, string) {
	d.apps.mu.Lock()
	entry, err := d.hostedLocked(id)
	if err != nil {
		d.apps.mu.Unlock()
		return nil, ""
	}
	owner, started, title, role := entry.Owner, entry.Started, entry.Title, entry.Role
	d.apps.mu.Unlock()
	seat := d.noticeSeat(owner, started, role)
	if seat == nil {
		return nil, ""
	}
	return seat, title
}
