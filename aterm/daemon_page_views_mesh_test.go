package main

import (
	"os"
	"testing"
	"time"
)

// opened is a person's page_view through h's daemon.
func opened(t *testing.T, h *meshHost, page string) (frame, error) {
	t.Helper()
	return h.client(t).c.request(frame{Type: "page_view", ID: randomID(4), PageID: page})
}

// listedViews is the count h's daemon lists for a page it published.
func listedViews(h *meshHost, page string) pageItem {
	for _, item := range h.d.withViews([]pageItem{{Page: page}}) {
		if item.Page == page {
			return item
		}
	}
	return pageItem{}
}

func TestAViewOfAPagePublishedOnAnotherHostIsCountedWhereItWasPublished(t *testing.T) {
	mac, pod := linkedPair(t)
	mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	pod.seatOn(t, "prod-manager-cozy", "prod-manager", "Cozy")

	for name, way := range map[string]struct {
		from, to *meshHost
		seat     string
	}{
		"to the host that dialed":    {from: pod, to: mac, seat: "prod-director-griffin"},
		"to a host that cannot dial": {from: mac, to: pod, seat: "prod-manager-cozy"},
	} {
		t.Run(name, func(t *testing.T) {
			publishedOn(t, way.to, way.seat, routedPage)
			defer way.to.d.forgetPublished(routedPage)
			defer way.to.d.forgetViews(routedPage)

			if p := listedViews(way.to, routedPage); p.Views == nil || *p.Views != 0 || p.LastViewed != "" {
				t.Fatalf("before the open the publisher lists 0 views and no time: %+v", p)
			}
			before := time.Now().UTC().Add(-time.Second)
			answer, err := opened(t, way.from, routedPage)
			if err != nil || answer.Type != "page_viewed" || answer.PageID != routedPage ||
				answer.Views == nil || *answer.Views != 1 || answer.Counted == nil || !*answer.Counted {
				t.Fatalf("a person's open on the other host = %+v, %v", answer, err)
			}
			p := listedViews(way.to, routedPage)
			seen, parseErr := time.Parse(time.RFC3339Nano, p.LastViewed)
			if p.Views == nil || *p.Views != 1 || parseErr != nil || seen.Before(before) {
				t.Fatalf("the publisher lists 1 view at a time after the open: %+v, %v", p, parseErr)
			}
			if got := way.from.d.viewsOf(routedPage); got.Views != 0 {
				t.Fatalf("the daemon the client is attached to keeps no count: %+v", got)
			}

			again, err := opened(t, way.from, routedPage)
			if err != nil || again.Counted == nil || *again.Counted || again.Views == nil || *again.Views != 1 {
				t.Fatalf("an open inside the minute is the same view = %+v, %v", again, err)
			}
			counts, err := way.from.client(t).c.request(frame{Type: "page_views_get", ID: randomID(4)})
			if err != nil || counts.PageViews[routedPage].Views != 1 || counts.PageViews[routedPage].LastViewed == "" {
				t.Fatalf("the attached client's list carries the publisher's count = %+v, %v", counts, err)
			}
		})
	}
}

func TestAViewOfAPageNoLinkedHostPublishedIsRefusedAsNoPage(t *testing.T) {
	mac, _ := linkedPair(t)
	answer, err := opened(t, mac, "pg_bbbbbbbbbbbbbbbbbbbb")
	if err == nil || answer.Reason != reasonNoPage {
		t.Fatalf("a page nobody published = %+v, %v, want %s", answer, err, reasonNoPage)
	}
}

func TestAProcessInsideASeatCountsNoViewOnAPageOnAnotherHost(t *testing.T) {
	mac, pod := linkedPair(t)
	pod.seatOn(t, "prod-manager-cozy", "prod-manager", "Cozy")
	publishedOn(t, pod, "prod-manager-cozy", routedPage)

	wsSession(t, mac.d, true)
	inside := pipeClient(t, mac.d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, inside, "welcome")
	if answer, err := inside.request(frame{Type: "page_view", ID: randomID(4), PageID: routedPage}); err == nil || answer.Reason != reasonSessionDescendant {
		t.Fatalf("a process inside a seat = %+v, %v, want %s", answer, err, reasonSessionDescendant)
	}
	if got := pod.d.viewsOf(routedPage); got.Views != 0 {
		t.Fatalf("a refused open counts nothing on the publisher: %+v", got)
	}
}

func TestAViewIsRefusedOverALinkThatCouldBeAnotherProcess(t *testing.T) {
	mac, pod := mutualPair(t)
	mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	publishedOn(t, mac, "prod-director-griffin", routedPage)

	// The pod's dialed link is the Mac's accepted one, while the Mac also dials the pod.
	link := pod.d.mesh.link("mac")
	if link == nil || !link.dialed {
		t.Fatal("the pod holds no link to the Mac")
	}
	if _, err := link.call(frame{Type: meshPageView, PageID: routedPage}, 5*time.Second); err == nil {
		t.Fatal("a view over a link the Mac did not dial was counted")
	}
	if _, err := link.call(frame{Type: meshPageViews}, 5*time.Second); err == nil {
		t.Fatal("the counts were served over a link the Mac did not dial")
	}
	if got := mac.d.viewsOf(routedPage); got.Views != 0 {
		t.Fatalf("a refused view counts nothing: %+v", got)
	}
}
