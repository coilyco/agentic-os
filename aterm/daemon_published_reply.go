package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// publishedReplyFeature is in welcome when this daemon publishes pages, so a client puts
// a reply box on a published page. The reply is typed into the seat that published it.
const publishedReplyFeature = "published-reply"

const publishedDirName = "published"

// publishedPage is who published a page from this daemon. The shared pages host keeps no
// owner, so this is the only record of which seat a reply goes to.
type publishedPage struct {
	Page    string    `json:"page"`
	Title   string    `json:"title"`
	Owner   string    `json:"owner"`
	Started time.Time `json:"started"`
}

func (d *daemon) publishedFile(page string) string {
	return filepath.Join(d.artifactDir, publishedDirName, page+".json")
}

// notePublished records the publishing seat, replacing an earlier owner when a page is
// published over. A failure to keep it is logged, and the page works until a restart.
func (d *daemon) notePublished(s *ptySession, page, title string) {
	entry := publishedPage{Page: page, Title: title, Owner: s.name, Started: s.started}
	d.publishedMu.Lock()
	if d.published == nil {
		d.published = map[string]publishedPage{}
	}
	d.published[page] = entry
	d.publishedMu.Unlock()
	if d.artifactDir == "" {
		return
	}
	encoded, err := json.Marshal(entry)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(d.publishedFile(page)), 0o700)
	}
	if err == nil {
		temporary := d.publishedFile(page) + ".tmp"
		if err = os.WriteFile(temporary, encoded, 0o600); err == nil {
			err = os.Rename(temporary, d.publishedFile(page))
		}
	}
	if err != nil {
		d.logf("could not keep who published %s across a restart: %v", page, err)
	}
}

// forgetPublished drops a page's owner when the page is deleted.
func (d *daemon) forgetPublished(page string) {
	d.publishedMu.Lock()
	delete(d.published, page)
	d.publishedMu.Unlock()
	if d.artifactDir != "" {
		_ = os.Remove(d.publishedFile(page))
	}
}

// restorePublished loads the owners an earlier daemon kept.
func (d *daemon) restorePublished() {
	if d.artifactDir == "" {
		return
	}
	files, _ := filepath.Glob(filepath.Join(d.artifactDir, publishedDirName, "*.json"))
	d.publishedMu.Lock()
	defer d.publishedMu.Unlock()
	for _, file := range files {
		raw, err := os.ReadFile(file)
		var entry publishedPage
		if err == nil {
			err = json.Unmarshal(raw, &entry)
		}
		if err != nil || !pageIDPattern.MatchString(entry.Page) {
			d.logf("left %s alone, it is not a published page this daemon wrote", filepath.Base(file))
			continue
		}
		if d.published == nil {
			d.published = map[string]publishedPage{}
		}
		d.published[entry.Page] = entry
	}
}

func (d *daemon) publishedOwner(page string) (publishedPage, bool) {
	d.publishedMu.Lock()
	defer d.publishedMu.Unlock()
	entry, ok := d.published[page]
	return entry, ok
}

// publishedReply types the owner's words into the publishing seat. The pages host has no
// store, so an ended seat is reported undelivered and the client keeps the draft.
func (d *daemon) publishedReply(cl *client, message frame, entry publishedPage) error {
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
	delivered := 0
	if seat := d.session(entry.Owner); seat != nil && seat.started.Equal(entry.Started) {
		pending := &pendingSend{
			msg:  peerMessage{ID: randomID(6), From: "the owner", Target: seat.name, Accepted: time.Now().UTC()},
			text: replyLine(entry.Title, body),
			done: make(chan struct{}), d: d,
		}
		pending.shown, pending.cut = bodyHead(body)
		seat.enqueue(pending)
		if pending.snapshot().State != "failed" {
			delivered = 1
		}
	}
	return cl.c.write(frame{Type: "page_replied", ID: message.ID, ArtifactID: message.ArtifactID, Delivered: delivered})
}
