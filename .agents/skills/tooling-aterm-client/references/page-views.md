# Page views

A daemon counts how many times a person opened each page it hosts or published (COI-5679). It is a plain counter on the daemon, with no third-party analytics and no per-viewer record.

**Welcome feature `page-views`**, on every daemon. A client of an older daemon sends neither frame below and shows no marks.

## What counts

* **Only the owner's client.** `page_view` is judged as a client outside every seat: a process inside a seat is refused `session_descendant` (or `peer_unread` when the daemon cannot tell which process it is), so a seat opening its own page never raises a count. A brokered device needs no unlock, since opening a page types nothing into a seat.
* **One count per minute per page.** A `page_view` inside a minute of the last counted one answers `counted: false` and moves neither the count nor the time. A reload that signs a new URL is not sent at all.
* **Only a page this daemon tracks**, which is one it hosts or one a seat here published. Any other id is refused `no_page`, and the client ignores that. A page published from another host is that host's to count, so the attached daemon's list shows no count for it (follow-up in the record).

## Frames (`aterm.daemon.v1`)

* **`page_view {id, page_id}`** answers `page_viewed {id, page_id, views, last_viewed, counted}`. `last_viewed` is RFC3339 UTC.
* **`page_views_get {id}`** answers `page_views {id, page_views: {<page>: {views, last_viewed?}}}`, one entry for every page the daemon tracks, a never-opened one with `views: 0` and no time. The client's list marks `views: 0` as unopened.

## What a seat reads

`list_pages` and `treehouse page list` add `views` and `last_viewed` to a page the daemon tracks, after the title: `<id>  <updated>  <title>  views=<n> last_viewed=<time|never>`. The list now also carries the pages this host hosts, marked `hosted`, so a durable host with no pages host still lists them. A page the daemon does not track shows no count rather than a false 0.

## The client

`openPage` of a hosted page and `openHostedPage` of a published one call `pageViews.opened`, and "Pages for you" reads `pageViews.counts` when it mounts and every 30 seconds. A row with `views: 0` shows an **Unopened** chip in place of Open.

## On disk

`artifacts/views/<page>.json` in the daemon's state directory, `{views, last_viewed}`, 0600, written to a temp file and renamed. It goes when its page is removed. A file the daemon did not write is left alone.
