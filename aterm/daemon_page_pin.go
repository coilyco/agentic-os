package main

import (
	"context"
	"errors"
	"time"
)

// pagePin keeps a published page past the pages host's retention, or lets it expire
// again. The host takes only the daemon's own token, so a seat asks here (COI-5881).
func (d *daemon) pagePin(cl *client, message frame) error {
	s := d.byToken(message.Token)
	if s == nil {
		return withExit(exitUsage, errors.New("treehouse page speaks for a session treehouse launched, and this token names no live one"))
	}
	if d.pages == nil {
		return withReason(reasonNoPages, errors.New("this daemon has no Treehouse pages host. Start it with --treehouse-pages"))
	}
	if !pageIDPattern.MatchString(message.PageID) {
		return withExit(exitUsage, errors.New("a page id is pg_ and 20 lowercase base32 characters"))
	}
	on := message.Type == "page_pin"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	item, err := d.pages.pin(ctx, message.PageID, on)
	if err != nil {
		return err
	}
	d.logf("%s set page %s pinned=%t", s.name, item.Page, on)
	item = d.linked(item)
	return cl.c.write(frame{Type: "page_pinned", ID: message.ID, Page: &item})
}
