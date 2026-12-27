package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// pageViewsFeature is in welcome on every daemon, so a client sends page_view and
// page_views_get only to one that counts. See references/page-views.md.
const pageViewsFeature = "page-views"

const (
	// viewDedupe is the window in which a page opened again is the same view.
	viewDedupe    = time.Minute
	viewsDirName  = "views"
	reasonNoPage  = "no_page"
	maxViewsCount = 1 << 30
)

// pageViews is one page's count. LastViewed is the last counted view, so a repeat inside
// viewDedupe moves neither field.
type pageViews struct {
	Views      int       `json:"views"`
	LastViewed time.Time `json:"last_viewed"`
}

// pageViewInfo is pageViews as a frame carries it. A page opened never has a zero time.
type pageViewInfo struct {
	Views      int    `json:"views"`
	LastViewed string `json:"last_viewed,omitempty"`
}

func (v pageViews) info() pageViewInfo {
	info := pageViewInfo{Views: v.Views}
	if !v.LastViewed.IsZero() {
		info.LastViewed = pageStamp(v.LastViewed)
	}
	return info
}

func (d *daemon) viewsFile(page string) string {
	return filepath.Join(d.artifactDir, viewsDirName, page+".json")
}

// restoreViews loads the counts an earlier daemon kept. A file it cannot read is left
// alone, since the daemon that wrote it may be newer.
func (d *daemon) restoreViews() {
	if d.artifactDir == "" {
		return
	}
	files, _ := filepath.Glob(filepath.Join(d.artifactDir, viewsDirName, "*.json"))
	d.viewsMu.Lock()
	defer d.viewsMu.Unlock()
	if d.viewCounts == nil {
		d.viewCounts = map[string]pageViews{}
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		var kept pageViews
		if err == nil {
			err = json.Unmarshal(raw, &kept)
		}
		page := filepath.Base(file)
		page = page[:len(page)-len(".json")]
		if err != nil || !pageIDPattern.MatchString(page) {
			d.logf("left %s alone, it is not a view count this daemon wrote", filepath.Base(file))
			continue
		}
		d.viewCounts[page] = kept
	}
}

// forgetViews drops a removed page's count.
func (d *daemon) forgetViews(page string) {
	d.viewsMu.Lock()
	delete(d.viewCounts, page)
	d.viewsMu.Unlock()
	if d.artifactDir != "" {
		_ = os.Remove(d.viewsFile(page))
	}
}

// countView adds one view at now, unless the last counted one was under viewDedupe ago.
// A failure to keep the count is logged, and the count holds until a restart.
func (d *daemon) countView(page string, now time.Time) (views pageViews, counted bool) {
	d.viewsMu.Lock()
	defer d.viewsMu.Unlock()
	if d.viewCounts == nil {
		d.viewCounts = map[string]pageViews{}
	}
	views = d.viewCounts[page]
	if !views.LastViewed.IsZero() && now.Sub(views.LastViewed) < viewDedupe {
		return views, false
	}
	if views.Views < maxViewsCount {
		views.Views++
	}
	views.LastViewed = now.UTC()
	d.viewCounts[page] = views
	if d.artifactDir != "" {
		if err := d.keepViews(page, views); err != nil {
			d.logf("could not keep the views of %s across a restart: %v", page, err)
		}
	}
	return views, true
}

func (d *daemon) keepViews(page string, views pageViews) error {
	encoded, err := json.Marshal(views)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(d.viewsFile(page)), 0o700)
	}
	if err != nil {
		return err
	}
	temporary := d.viewsFile(page) + ".tmp"
	if err = os.WriteFile(temporary, encoded, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, d.viewsFile(page))
}

// viewsOf is a page's count, zero for one never opened.
func (d *daemon) viewsOf(page string) pageViews {
	d.viewsMu.Lock()
	defer d.viewsMu.Unlock()
	return d.viewCounts[page]
}

// tracksPage says whether this daemon counts the page: one it hosts, or one a seat
// here published. A page published from another host is that host's to count.
func (d *daemon) tracksPage(page string) bool {
	d.publishedMu.Lock()
	_, published := d.published[page]
	d.publishedMu.Unlock()
	if published {
		return true
	}
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	_, err := d.hostedLocked(page)
	return err == nil
}

// viewerRefusal lets only a person's client count a view, and unlike typing asks for no
// unlock, since opening a page sends a seat nothing.
func (d *daemon) viewerRefusal(cl *client) error {
	under := d.descender(d.sessionRoots())
	if !clientUnder(cl, under) {
		return nil
	}
	if len(cl.pids) == 0 {
		return withReason(reasonPeerUnread, errors.New("the daemon could not tell which process this connection is, so it counts no view"))
	}
	return withReason(reasonSessionDescendant, errors.New("a process inside a treehouse session opens no page as a person, so it counts no view"))
}

// pageViewed is a person opening a page, as the client reports it.
func (d *daemon) pageViewed(cl *client, message frame) error {
	if err := d.viewerRefusal(cl); err != nil {
		return err
	}
	if !pageIDPattern.MatchString(message.PageID) {
		return withExit(exitUsage, errors.New("a page id is pg_ and 20 lowercase base32 characters"))
	}
	if !d.tracksPage(message.PageID) {
		return withReason(reasonNoPage, fmt.Errorf("this daemon counts no views of %q", message.PageID))
	}
	views, counted := d.countView(message.PageID, time.Now())
	info := views.info()
	return cl.c.write(frame{Type: "page_viewed", ID: message.ID, PageID: message.PageID, Views: &info.Views, LastViewed: info.LastViewed, Counted: &counted})
}

// pageViewsGet is every page this daemon counts, for the client's list to mark the
// unopened ones.
func (d *daemon) pageViewsGet(cl *client, message frame) error {
	if err := d.viewerRefusal(cl); err != nil {
		return err
	}
	counts := map[string]pageViewInfo{}
	d.publishedMu.Lock()
	for page := range d.published {
		counts[page] = d.viewsOf(page).info()
	}
	d.publishedMu.Unlock()
	d.apps.mu.Lock()
	for id, entry := range d.apps.artifacts {
		if entry.Origin == originTreehouse {
			counts[id] = d.viewsOf(id).info()
		}
	}
	d.apps.mu.Unlock()
	return cl.c.write(frame{Type: "page_views", ID: message.ID, PageViews: counts})
}

// withViews adds the count to a published page this daemon tracks, and appends the
// pages it hosts, so one list answers for both.
func (d *daemon) withViews(items []pageItem) []pageItem {
	for index, item := range items {
		d.publishedMu.Lock()
		_, mine := d.published[item.Page]
		d.publishedMu.Unlock()
		if mine {
			items[index] = d.viewed(item)
		}
	}
	d.apps.mu.Lock()
	defer d.apps.mu.Unlock()
	for id, entry := range d.apps.artifacts {
		if entry.Origin != originTreehouse {
			continue
		}
		hosted := pageItem{Page: id, Title: entry.Title, Updated: entry.UpdatedAt, Hosted: true}
		items = append(items, d.viewed(hosted))
	}
	return items
}

func (d *daemon) viewed(item pageItem) pageItem {
	info := d.viewsOf(item.Page).info()
	item.Views, item.LastViewed = &info.Views, info.LastViewed
	return item
}

// pageListLine is one page as list_pages and `treehouse page list` print it. The counts
// follow the title, so a reader of the first three columns is unaffected.
func pageListLine(p pageItem) string {
	line := fmt.Sprintf("%s  %s  %s", p.Page, p.Updated, p.Title)
	switch {
	case p.Pinned:
		line += "  pinned"
	case p.Expires != "":
		line += "  expires=" + p.Expires
	}
	if p.Views == nil {
		return line
	}
	last := p.LastViewed
	if last == "" {
		last = "never"
	}
	return fmt.Sprintf("%s  views=%d last_viewed=%s", line, *p.Views, last)
}
