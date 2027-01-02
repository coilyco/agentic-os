# Dismissed pages held by the daemon

A dismissed page stayed on one device. Since COI-4804 the daemon holds the dismissed set, and every client attached to it reads and writes it.

**Welcome feature `page-dismissals`.** A client that sees it uses the frames below. A client of an older daemon keeps its own set.

## Frames (`aterm.daemon.v1`)

* **`page_dismissals {dismissals: [{page_id, at, dismissed}]}`** is the whole set, oldest first. It is replayed on `subscribe` to `sessions`, after `pins`, and broadcast to every `sessions` subscriber when it changes. `page_id` is an artifact id or a pages host's `pg_` id.
* **`page_dismiss {id, page_id, dismissed?}`** dismisses one page, or restores it with `dismissed: false`, and answers `page_dismissals`. The daemon stamps `at`.
* **`page_dismissals_merge {id, dismissals}`** takes a device's own decisions and answers `page_dismissals`. The later `at` wins a page, a tie keeps the daemon's, and a time ahead of the daemon's clock reads as now. A client sends it on every attach, which carries decisions from one host to another.
* **Who may write.** Both writes are judged as typing is: a locked brokered device gets `passkey_required`, and a process inside a seat gets `session_descendant`. Reading needs no unlock.

A restore stays in the set, so a device still holding the older dismissal cannot bring it back. When a dismissed page goes from not waiting to waiting, the daemon writes its restore.

## Page times

An `artifact` view carries `updated_at`, when the page was added or last replaced, and `ended_at`, when its seat ended, omitted until then. An `artifact_update` with `seat_ended` carries `ended_at` too. Times are RFC3339 UTC and may carry fractional seconds, so parse them rather than compare the strings. A client hides a page while its dismissal's `at` is not before the page's `updated_at`.

## Scope

The set is one daemon's. An artifact exists only on its daemon, so that is exact for artifacts. A pages host page shows on every host, so a daemon with a pages host also syncs its `pg_` decisions with the account's set there (COI-4822): at start, every 2 minutes, and right after a local change. The merge is the one above, and `aterm.daemon.v1` frames are unchanged. A host without `/v1/dismissals` leaves the daemon's own set as it was, and a device carrying decisions over still works. Host side: `treehouse-servers` `docs/pages-dismissals.md`.

## Expiry

A dismissed page is removed 48 hours after its dismissal (COI-6270). `--dismissed-expiry` (`ATERM_DISMISSED_EXPIRY`) sets the window, 48h unless set, `0` for never. The client reads no window, so a page simply stops being listed.

* **When.** The daemon looks at start and every 10 minutes, so a page goes at most that long after its window ends. A daemon restarted onto this version removes every page already dismissed past the window on its first look.
* **What goes.** A page this daemon holds, with its answers, and for a daemon with a pages host the published `pg_` pages the host still lists. A pinned page on the host stays, since pinning is the person's word to keep it.
* **Restore.** A restore is a newer decision, so a page restored before the window ends never expires. The decisions stay in the set after the page is gone, so another device holding the page cannot bring it back.
* **A waiting page** follows the same rule. Its seat, if still live, is typed a line naming the page and the window, on the delivery a settled question uses.
* **Scope.** Each daemon removes the pages it holds. A daemon with no pages host sees only its own artifacts' decisions, so a `pg_` page published elsewhere goes when a daemon with that host runs its sweep.

## The client

`page-dismissals.svelte.ts` keeps one set on the device, merged from every daemon it attaches to, restores included. The later `at` wins a page, except that the answer to this device's own `page_dismiss` stands, since the daemon's clock is the one `updated_at` is on. The set goes over once per attach, and after an unlock when the attach was read only. A refused write says nothing and goes over at the next unlock. A published page put away on any device also leaves the new-page card.

## On disk

`page-dismissals.json` sits beside `pins.json` in the daemon's state directory, as `{format: "aterm.page-dismissals.v1", dismissals}`, at 0600, written to a temp file and renamed. A missing file is an empty set. A file in another format starts empty and is logged. The set keeps its newest 1024 decisions.
