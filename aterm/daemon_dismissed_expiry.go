package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// A dismissed page expires (COI-6270). The window is the daemon's setting and the client
// reads none of it. See references/page-dismissals.md.
const (
	// dismissedExpiryEnv sets how long a dismissed page is kept, 0 for never.
	dismissedExpiryEnv     = "ATERM_DISMISSED_EXPIRY"
	defaultDismissedExpiry = 48 * time.Hour
	// dismissedExpirySweep is how often the daemon looks, so a page goes at most this
	// long after its window ends.
	dismissedExpirySweep = 10 * time.Minute
)

// expired lists the pages whose newest decision is a dismissal at least window old. A
// restore is a newer decision, so a restored page is never listed.
func (p *dismissalStore) expired(now time.Time, window time.Duration) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var ids []string
	for _, each := range sorted(p.set) {
		if each.Dismissed && !each.At.After(now.Add(-window)) {
			ids = append(ids, each.PageID)
		}
	}
	return ids
}

// expireDismissed removes pages dismissed past dismissedExpiry. Decisions stay, so none
// returns, and a restore landing mid-sweep loses the page.
func (d *daemon) expireDismissed(ctx context.Context, now time.Time) {
	if d.dismissedExpiry <= 0 {
		return
	}
	ids := d.dismissals.expired(now, d.dismissedExpiry)
	if len(ids) == 0 {
		return
	}
	for _, id := range ids {
		d.expireHeld(id, now)
	}
	d.expireOnPagesHost(ctx, ids)
}

// expireHeld drops one page this daemon keeps, and tells the seat that was waiting on it.
func (d *daemon) expireHeld(id string, now time.Time) {
	var told *ptySession
	var line string
	d.apps.mu.Lock()
	entry := d.apps.artifacts[id]
	if entry == nil || len(d.dismissals.expired(now, d.dismissedExpiry)) == 0 {
		d.apps.mu.Unlock()
		return
	}
	if entry.Waiting && !entry.SeatEnded {
		for _, s := range d.liveSeats() {
			if entry.ownedBy(s) {
				told = s
				line = fmt.Sprintf("Your page %q (%s) was dismissed more than %s ago, so it expired and is removed with its answers. Post it again if it still needs the operator.",
					oneLine(entry.Title, 160), id, window(d.dismissedExpiry))
			}
		}
	}
	d.logf("dismissed page %s %q expired after %s", id, entry.Title, window(d.dismissedExpiry))
	d.dropArtifactLocked(entry)
	d.apps.mu.Unlock()
	if told != nil {
		d.answerLater(seatRef(told), "expired-"+id, line)
	}
}

// expireOnPagesHost removes the listed pages the host still holds, except a pinned one.
// One listing serves the sweep, so old decisions cost no call per page.
func (d *daemon) expireOnPagesHost(ctx context.Context, ids []string) {
	if d.pages == nil {
		return
	}
	wanted := map[string]bool{}
	for _, id := range ids {
		if hostedPageID.MatchString(id) {
			wanted[id] = true
		}
	}
	if len(wanted) == 0 {
		return
	}
	held, err := d.pages.list(ctx)
	if err != nil {
		d.logf("dismissed pages past %s were not removed from the pages host: %v", window(d.dismissedExpiry), err)
		return
	}
	for _, item := range held {
		if !wanted[item.Page] || item.Pinned {
			continue
		}
		err := d.pages.remove(ctx, item.Page)
		if err != nil && !errors.Is(err, errPageMissing) {
			d.logf("dismissed page %s was not removed from the pages host: %v", item.Page, err)
			continue
		}
		d.forgetPublished(item.Page)
		d.forgetViews(item.Page)
		d.logf("dismissed page %s %q expired on the pages host", item.Page, item.Title)
	}
}

// watchDismissedExpiry sweeps at start and every interval until done closes.
func (d *daemon) watchDismissedExpiry(done <-chan struct{}, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		d.expireDismissed(ctx, time.Now().UTC())
		cancel()
		select {
		case <-done:
			return
		case <-ticker.C:
		}
	}
}

// window words a duration the way a person set it: whole hours as hours.
func window(span time.Duration) string {
	if span%time.Hour == 0 {
		return fmt.Sprintf("%dh", span/time.Hour)
	}
	return span.String()
}
