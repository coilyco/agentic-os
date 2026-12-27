package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// dismissalsSyncEvery is how often a daemon with a pages host folds its set into the
// account's, and the longest a dismissal on another host takes to arrive (COI-4822).
const dismissalsSyncEvery = 2 * time.Minute

// pagesHostDismissals keeps the pages host's own pages. An artifact lives on one daemon,
// so the account has nothing to say about it.
func pagesHostDismissals(set []pageDismissal) []pageDismissal {
	out := make([]pageDismissal, 0, len(set))
	for _, each := range set {
		if strings.HasPrefix(each.PageID, "pg_") {
			out = append(out, each)
		}
	}
	return out
}

// dismissals sends this daemon's pages host decisions and returns the merged account set.
func (p *pagesClient) dismissals(ctx context.Context, mine []pageDismissal) ([]pageDismissal, error) {
	body, err := json.Marshal(map[string]any{"dismissals": mine})
	if err != nil {
		return nil, err
	}
	var reply struct {
		Dismissals []pageDismissal `json:"dismissals"`
	}
	if err := p.do(ctx, http.MethodPost, "/v1/dismissals", "application/json", bytes.NewReader(body), &reply); err != nil {
		return nil, err
	}
	return reply.Dismissals, nil
}

// kickDismissals asks the sync loop to run now. A daemon with no pages host has no loop,
// and a kick already waiting covers this one.
func (d *daemon) kickDismissals() {
	select {
	case d.dismissKick <- struct{}{}:
	default:
	}
}

// syncDismissals folds the account's set into this daemon's and tells clients what moved.
// A host without the route, or an outage, leaves the local set as it was and is retried.
func (d *daemon) syncDismissals(ctx context.Context) {
	if d.pages == nil {
		return
	}
	theirs, err := d.pages.dismissals(ctx, pagesHostDismissals(d.dismissals.snapshot()))
	if err != nil {
		if !d.dismissSyncDown {
			d.logf("dismissed pages are not syncing with the pages host: %v", err)
		}
		d.dismissSyncDown = true
		return
	}
	d.dismissSyncDown = false
	set, moved, err := d.dismissals.apply(merge(pagesHostDismissals(theirs), time.Now().UTC()))
	if err != nil {
		d.logf("the account's dismissed pages were not kept: %v", err)
		return
	}
	if moved {
		d.broadcast(frame{Type: "page_dismissals", Dismissals: &set})
	}
}

// watchDismissals syncs at start, on every kick, and every interval until done closes.
func (d *daemon) watchDismissals(done <-chan struct{}, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		d.syncDismissals(ctx)
		cancel()
		select {
		case <-done:
			return
		case <-ticker.C:
		case <-d.dismissKick:
		}
	}
}
