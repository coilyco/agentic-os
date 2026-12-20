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
	return fmt.Sprintf("%sthe owner, on page \"%s\"] %s", envelopeOpen, stampSafe(title), escapeBody(body))
}

// heirLine is replyLine for a seat that did not publish the page, so it can act unasked.
func heirLine(page publishedPage, body string) string {
	return fmt.Sprintf("%sthe owner, on page \"%s\" (%s), published by %s, which has closed] %s",
		envelopeOpen, stampSafe(page.Title), page.Page, stampSafe(page.Owner), escapeBody(body))
}

// stampSafe keeps a name from closing the stamp it is written into.
func stampSafe(name string) string {
	name = strings.NewReplacer("]", ")", "[", "(", `"`, "'").Replace(caretControls(name))
	if runes := []rune(name); len(runes) > maxReplyTitle {
		name = string(runes[:maxReplyTitle]) + "..."
	}
	return name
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
	entry, hosted := d.hostedPublisher(message.ArtifactID)
	// Off the client's read loop, since a seat may have to open for it.
	go func() {
		defer d.guard("page reply")
		answer := frame{}
		if hosted {
			var err error
			if answer, err = d.deliverReply(entry, body); err != nil {
				d.logf("a reply on %s is kept and no seat got it: %v", entry.Page, err)
				answer = frame{}
			}
		}
		answer.Type, answer.ID, answer.ArtifactID, answer.Rev = "page_replied", message.ID, message.ArtifactID, rev
		_ = cl.c.write(answer)
	}()
	return nil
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

// hostedPublisher is who hosted a page, as a reply is delivered to.
func (d *daemon) hostedPublisher(id string) (publishedPage, bool) {
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	entry, err := d.hostedLocked(id)
	if err != nil {
		return publishedPage{}, false
	}
	return publishedPage{Page: id, Title: entry.Title, Owner: entry.Owner, Started: entry.Started, Role: entry.Role}, true
}

// replySeat is the seat that hears a typed page's answer (noticeSeat), nil if none is up.
func (d *daemon) replySeat(id string) (*ptySession, string) {
	page, ok := d.hostedPublisher(id)
	if !ok {
		return nil, ""
	}
	if seat := d.noticeSeat(page.Owner, page.Started, page.Role); seat != nil {
		return seat, page.Title
	}
	return nil, ""
}
