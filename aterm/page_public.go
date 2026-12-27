package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// publicAsk is a seat's request for a public link, filed beside a private publish. It
// never makes the page public: the owner approves on a card (COI-5733).
type publicAsk struct {
	// Expires is a number of days such as 7d, or never. Empty means the server's 7d.
	Expires string `json:"expires,omitempty"`
}

// publicExpiresPattern is treehouse.pages.public.v1's own pattern, so a bad value is
// refused at the seat's call and not after the owner has been asked.
var publicExpiresPattern = regexp.MustCompile(`^(never|[1-9][0-9]{0,2}d)$`)

func (a *publicAsk) validate() error {
	if a != nil && a.Expires != "" && !publicExpiresPattern.MatchString(a.Expires) {
		return withExit(exitUsage, errors.New("expires is a number of days such as 7d, or never"))
	}
	return nil
}

// publicAskFlags reads --public and --expires. An expiry with no --public is a mistake,
// since nothing would carry it.
func publicAskFlags(public bool, expires string) (*publicAsk, error) {
	if !public {
		if expires != "" {
			return nil, withExit(exitUsage, errors.New("--expires goes with --public"))
		}
		return nil, nil
	}
	ask := &publicAsk{Expires: expires}
	return ask, ask.validate()
}

// shareItem is the part of treehouse.pages.share.v1 the daemon reads.
type shareItem struct {
	ID      string `json:"id"`
	Page    string `json:"page"`
	Digest  string `json:"digest"`
	Expires string `json:"expires"`
	State   string `json:"state"`
	Token   string `json:"token"`
	URL     string `json:"url"`
}

func (p *pagesClient) jsonCall(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	ctype := ""
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader, ctype = bytes.NewReader(raw), "application/json"
	}
	return p.do(ctx, method, path, ctype, reader, out)
}

// shareRequest files the seat's request for a public link. The digest is the one the
// daemon computed over the bytes it scanned, and the server refuses a page that differs.
func (p *pagesClient) shareRequest(ctx context.Context, page, digest, expires string) (shareItem, error) {
	var item shareItem
	err := p.jsonCall(ctx, http.MethodPost, "/v1/pages/"+page+"/share-request", map[string]string{"digest": digest, "expires": expires}, &item)
	return item, err
}

// shares lists a page's requests, which is how a seat learns how one ended.
func (p *pagesClient) shares(ctx context.Context, page string) ([]shareItem, error) {
	var reply struct {
		Requests []shareItem `json:"requests"`
	}
	err := p.jsonCall(ctx, http.MethodGet, "/v1/pages/"+page+"/share-requests", nil, &reply)
	return reply.Requests, err
}

func (p *pagesClient) endLink(ctx context.Context, page, token string) error {
	return p.jsonCall(ctx, http.MethodDelete, "/v1/pages/"+page+"/public/"+token, nil, nil)
}

func (p *pagesClient) withdraw(ctx context.Context, request string) error {
	return p.jsonCall(ctx, http.MethodDelete, "/v1/share-requests/"+request, nil, nil)
}

// findingsLine names what the scan found without the matched text.
func findingsLine(found []pageFinding, kind string) string {
	var parts []string
	for _, f := range found {
		if f.Kind == kind {
			parts = append(parts, fmt.Sprintf("%s in %s:%d", f.Rule, f.File, f.Line))
		}
	}
	return strings.Join(parts, ", ")
}

// askPublic files the request that rides a private publish, and says how it went. The
// publish already succeeded, so every outcome here is a note and never an error.
func (d *daemon) askPublic(s *ptySession, page, title string, files []pageFile, ask *publicAsk) string {
	found := scanPageFiles(files)
	if hasFinding(found, findingSecret) {
		return "public link refused, the page stays private: " + findingsLine(found, findingSecret)
	}
	expires := ask.Expires
	if expires == "" {
		expires = "7d"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	item, err := d.pages.shareRequest(ctx, page, pageDigest(files), expires)
	if err != nil {
		return "public link not requested, the page stays private: " + err.Error()
	}
	d.logf("%s asked for a public link to page %s, request %s", s.name, page, item.ID)
	d.shareWatch.add(d, s, page, item.ID)
	note := fmt.Sprintf("public link requested as %s, expiring %s. The page stays private until the owner approves on a card. "+
		"I will type the link here when they do.", item.ID, expires)
	if personal := findingsLine(found, findingPersonal); personal != "" {
		note += " The card will list personal data: " + personal + "."
	}
	return note
}

// sharePoll is how often a live seat's open requests are read.
const sharePoll = 30 * time.Second

// shareWatcher tells a live seat how its requests ended. It is memory only, so a restart
// forgets them and the seat reads the same state from the pages host.
type shareWatcher struct {
	mu      sync.Mutex
	asked   map[string]watchedShare
	running bool
}

type watchedShare struct {
	page string
	seat *ptySession
}

// add watches request id, and drops an older request of the same page since the server
// superseded it.
func (w *shareWatcher) add(d *daemon, s *ptySession, page, id string) {
	w.mu.Lock()
	if w.asked == nil {
		w.asked = map[string]watchedShare{}
	}
	for old, entry := range w.asked {
		if entry.page == page {
			delete(w.asked, old)
		}
	}
	w.asked[id] = watchedShare{page: page, seat: s}
	start := !w.running
	w.running = true
	w.mu.Unlock()
	if start {
		go w.loop(d)
	}
}

func (w *shareWatcher) loop(d *daemon) {
	for {
		time.Sleep(sharePoll)
		if !w.poll(d) {
			return
		}
	}
}

// poll reads each watched page once and reports whether any request is still open.
func (w *shareWatcher) poll(d *daemon) bool {
	w.mu.Lock()
	pages := map[string]bool{}
	for _, entry := range w.asked {
		pages[entry.page] = true
	}
	if len(pages) == 0 {
		w.running = false
		w.mu.Unlock()
		return false
	}
	w.mu.Unlock()
	for page := range pages {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		items, err := d.pages.shares(ctx, page)
		cancel()
		if err != nil {
			continue
		}
		for _, item := range items {
			w.settle(d, item)
		}
	}
	return true
}

// settle tells the seat how a watched request ended, once, and stops watching it.
func (w *shareWatcher) settle(d *daemon, item shareItem) {
	w.mu.Lock()
	entry, ok := w.asked[item.ID]
	if ok && item.State != "pending" {
		delete(w.asked, item.ID)
	} else {
		ok = false
	}
	w.mu.Unlock()
	if !ok {
		return
	}
	if text := shareOutcome(item); text != "" {
		tellSender(entry.seat, text)
	}
}

// shareOutcome is what the seat is told when a request leaves pending.
func shareOutcome(item shareItem) string {
	switch item.State {
	case "approved":
		return fmt.Sprintf("the owner approved the public link for page %s, expiring %s: %s", item.Page, item.Expires, item.URL)
	case "denied":
		return fmt.Sprintf("the owner declined the public link for page %s. It stays private.", item.Page)
	case "lapsed":
		return fmt.Sprintf("the public link request for page %s went unanswered and lapsed. It stays private, and publish_page with public asks again.", item.Page)
	case "superseded":
		return fmt.Sprintf("the public link request for page %s no longer matches the page, which changed after it was asked. It stays private, and publish_page with public asks again.", item.Page)
	}
	return ""
}

// pageUnshare ends a page's public links with the daemon's publish token and withdraws
// a request still waiting on the owner.
func (d *daemon) pageUnshare(cl *client, message frame) error {
	if d.byToken(message.Token) == nil {
		return withExit(exitUsage, errors.New("treehouse page speaks for a session treehouse launched, and this token names no live one"))
	}
	if d.pages == nil {
		return withReason(reasonNoPages, errors.New("this daemon has no Treehouse pages host. Start it with --treehouse-pages"))
	}
	if !pageIDPattern.MatchString(message.PageID) {
		return withExit(exitUsage, errors.New("a page id is pg_ and 20 lowercase base32 characters"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	items, err := d.pages.shares(ctx, message.PageID)
	if err != nil {
		return err
	}
	ended, withdrawn := 0, 0
	for _, item := range items {
		switch {
		case item.State == "approved" && item.Token != "":
			if err := d.pages.endLink(ctx, message.PageID, item.Token); err != nil {
				return err
			}
			ended++
		case item.State == "pending":
			if err := d.pages.withdraw(ctx, item.ID); err != nil {
				return err
			}
			withdrawn++
		}
	}
	d.shareWatch.forget(message.PageID)
	text := fmt.Sprintf("page %s: public links ended %d, requests withdrawn %d", message.PageID, ended, withdrawn)
	return cl.c.write(frame{Type: "page_unshared", ID: message.ID, PageID: message.PageID, Text: text})
}

func (w *shareWatcher) forget(page string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for id, entry := range w.asked {
		if entry.page == page {
			delete(w.asked, id)
		}
	}
}
