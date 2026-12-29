package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// publishedReplyFeature is in welcome when this daemon publishes pages or is in the mesh,
// so a client puts a reply box on a published page.
const publishedReplyFeature = "published-reply"

const (
	// meshPageOwner asks a peer whether it published a page, and meshPageReply hands
	// the owner's reply to the one that did. See references/mesh.md.
	meshPageOwner = "mesh_page_owner"
	meshPageReply = "mesh_page_reply"

	reasonNoPublisher = "no_publisher"
)

// replyAsk and replyTyped bound the wait on a peer, and on the seat's prompt.
const (
	replyAsk   = 5 * time.Second
	replyTyped = 3 * time.Second
)

const publishedDirName = "published"

// publishedPage is who published a page from this daemon, which the pages host keeps no
// record of. Published picks the latest when more than one host has one.
type publishedPage struct {
	Page    string    `json:"page"`
	Title   string    `json:"title"`
	Owner   string    `json:"owner"`
	Started time.Time `json:"started"`
	// Role names who else may hear a reply once that seat has ended.
	Role      string    `json:"role,omitempty"`
	Published time.Time `json:"published"`
}

func (d *daemon) publishedFile(page string) string {
	return filepath.Join(d.artifactDir, publishedDirName, page+".json")
}

// notePublished records the publishing seat, replacing an earlier owner when a page is
// published over. A failure to keep it is logged, and the page works until a restart.
func (d *daemon) notePublished(s *ptySession, page, title string) {
	entry := publishedPage{Page: page, Title: title, Owner: s.name, Started: s.started, Role: s.role, Published: time.Now().UTC()}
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
		// A record kept before it carried its own time was written when the page was.
		if info, err := os.Stat(file); err == nil && entry.Published.IsZero() {
			entry.Published = info.ModTime().UTC()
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

// publishedReply types the owner's words into the seat that published the page, which
// may be on any linked host. Nothing is stored, so every miss answers the client.
func (d *daemon) publishedReply(cl *client, message frame) error {
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot reply as the owner, use `treectl send`"); err != nil {
		if reasonFor(err) == reasonPasskeyRequired {
			return withReason(reasonLocked, errors.New("unlock this device before it replies to a page"))
		}
		return err
	}
	body := strings.TrimSpace(message.Body)
	switch {
	case body == "":
		return withExit(exitUsage, errors.New("the reply is empty"))
	case len(body) > maxSendBody:
		return errSendTooLong()
	case !pageIDPattern.MatchString(message.ArtifactID):
		return withReason(reasonNoArtifact, fmt.Errorf("%q is not a page id", clip(message.ArtifactID)))
	}
	// Off the client's read loop, since a peer may take the whole call limit.
	go func() {
		defer d.guard("page reply")
		answer, err := d.routeReply(message.ArtifactID, body)
		if err != nil {
			d.logf("a reply on %s was not sent: %v", message.ArtifactID, err)
			_ = cl.c.write(frame{Type: "error", ID: message.ID, ArtifactID: message.ArtifactID, Error: err.Error(), Code: exitCodeFor(err), Reason: reasonFor(err)})
			return
		}
		answer.Type, answer.ID, answer.ArtifactID = "page_replied", message.ID, message.ArtifactID
		_ = cl.c.write(answer)
	}()
	return nil
}

// publisherLookup is who published a page, from this host and every linked one. host is
// the linked publisher whose record is newest, and here says this host holds one.
type publisherLookup struct {
	entry   publishedPage
	here    bool
	host    string
	asked   []string
	unasked []string
}

// findPublisher asks every link whether it published page, and picks the latest.
func (d *daemon) findPublisher(page string) publisherLookup {
	found := publisherLookup{asked: []string{}, unasked: []string{}}
	found.entry, found.here = d.publishedOwner(page)
	links := d.mesh.links()
	answers, failures := make([]frame, len(links)), make([]error, len(links))
	var group sync.WaitGroup
	for index, link := range links {
		group.Add(1)
		go func() {
			defer group.Done()
			answers[index], failures[index] = link.call(frame{Type: meshPageOwner, PageID: page}, min(replyAsk, meshPace.call))
		}()
	}
	group.Wait()
	var latest time.Time
	if found.here {
		latest = found.entry.Published
	}
	for index, link := range links {
		if failures[index] != nil {
			found.unasked = append(found.unasked, failures[index].Error())
			continue
		}
		found.asked = append(found.asked, link.host)
		if at := answers[index].PublishedAt; answers[index].Held && at != nil && (latest.IsZero() || at.After(latest)) {
			found.host, latest = link.host, *at
		}
	}
	return found
}

// routeReply hands body to whoever published page last, this host or a linked one.
func (d *daemon) routeReply(page, body string) (frame, error) {
	found := d.findPublisher(page)
	entry, here, host, asked, unasked := found.entry, found.here, found.host, found.asked, found.unasked
	switch {
	case host != "":
		link := d.mesh.replyLink(host)
		if link == nil {
			return frame{}, withReason(reasonNoPublisher, fmt.Errorf("%s published this page and its link just closed, so the reply was not sent", host))
		}
		answer, err := link.call(frame{Type: meshPageReply, PageID: page, Body: body}, d.replyRelayed())
		if err != nil {
			return frame{}, withReason(reasonNoPublisher, fmt.Errorf("%s published this page and did not take the reply: %w", host, err))
		}
		if answer.Session != "" && !strings.Contains(answer.Session, "@") {
			answer.Session += "@" + host
		}
		return frame{Delivered: answer.Delivered, Session: answer.Session, State: answer.State}, nil
	case here:
		return d.deliverReply(entry, body)
	}
	why := "no machine that answered published this page, so the reply was not sent"
	if len(asked) > 0 {
		why += ". Asked: " + strings.Join(asked, ", ")
	}
	if len(unasked) > 0 {
		why += ". Could not ask: " + strings.Join(unasked, ", ")
	}
	return frame{}, withReason(reasonNoPublisher, errors.New(why))
}

// meshPublishedOwner answers whether this daemon published a page, and when.
func (d *daemon) meshPublishedOwner(message frame) frame {
	entry, ok := d.publishedOwner(message.PageID)
	if !ok {
		return frame{}
	}
	return frame{Held: true, PublishedAt: &entry.Published}
}

// relayedWords is the owner's reply a peer relays. The peer checked who sent it, so only
// a link that can be trusted to be that peer's daemon may carry it.
func (d *daemon) relayedWords(link *meshLink, message frame) (string, *frame) {
	refuse := func(err error) (string, *frame) {
		return "", &frame{Error: err.Error(), Code: exitCodeFor(err), Reason: reasonFor(err)}
	}
	if !d.mesh.mayRelayOwner(link) {
		d.logf("refused a reply %s relayed over a link it dialed, with one to it open", link.host)
		return refuse(withExit(exitUsage, errors.New("the owner's words come over the link this daemon dialed")))
	}
	body := strings.TrimSpace(message.Body)
	if body == "" || len(body) > maxSendBody {
		return refuse(withExit(exitUsage, errors.New("that reply is empty or too long")))
	}
	return body, nil
}

// meshTakeReply types a relayed reply on a page this daemon published.
func (d *daemon) meshTakeReply(link *meshLink, message frame) frame {
	body, refusal := d.relayedWords(link, message)
	if refusal != nil {
		return *refusal
	}
	refuse := func(err error) frame {
		return frame{Error: err.Error(), Code: exitCodeFor(err), Reason: reasonFor(err)}
	}
	entry, ok := d.publishedOwner(message.PageID)
	if !ok {
		return refuse(withReason(reasonNoPublisher, errors.New("this host no longer records who published that page")))
	}
	d.logf("%s relayed a reply on %s", link.host, entry.Page)
	answer, err := d.deliverReply(entry, body)
	if err != nil {
		return refuse(err)
	}
	return answer
}
