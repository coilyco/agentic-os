# Open a page in the browser, or share it

A person wants longer with a page a seat just made (COI-4965). The page reader's **More** menu has **Open in browser** everywhere, **Copy link** under it (the page's own address, not a public link, with "Link copied" shown for 2 seconds and the address shown to copy by hand when the clipboard refuses, COI-5793), and **Share** on Android, which opens the system share sheet. The menu works by keyboard: arrows, Home and End move, Escape closes the menu and leaves the page up.

**What a person sees, worst first.** A browser that will not open, or a sheet that will not show, leaves a sentence and the address on screen to copy. A link to a machine that is offline, or is not on the account, says which. A signed-out browser says it needs a sign-in to open the page. A page with no address has no menu item, and a menu with nothing in it is not drawn.

## Which address

`src/lib/page-open.ts` holds the rules. A page's address is **its own path, `p/<id>`** (COI-5509), under the client's address, and names no machine.

* **A published page** (the pages service) - this client's address plus `p/<id>`.
* **A page a machine keeps** (`host_page`) - when that machine is on the signed-in account, the client's address plus `p/<id>`, where it renders and takes answers. Otherwise the hosting daemon's own `https` address plus `p/<id>`, which needs no account and reaches only devices that reach the daemon.
* **A claude.ai artifact** - its own address.

The daemon builds the same addresses for the tools (`pageAddress` in `aterm/treehouse_pages.go`, mirroring `atClient` here). `publish_page` returns the client address when the deployment names one. `host_page` returns the same form when it names a client and the daemon has a Treehouse identity, and no address otherwise, since only a client knows which daemon address it dialed.

**Cite a page by that full URL, never a bare `pg_` id** (COI-5135). The client hydrates the URL for the reader, and an id alone sends them hunting. With no URL returned, say so and give the id.

A loopback address is never offered to Share, since no other device reaches it.

## Opening the address

A launch at `p/<id>` keeps that address while the page is up, and the tab and `og:title` take the page's title. An optional slug after the id is read and ignored. The older `?page=<id>[&host=<dmn id>]` form still opens, and the address moves to `p/<id>`. The page is held for the tab across a sign-in redirect (`page-link.ts`).

**Finding the machine** (`seekPage` in `push.svelte.ts`). A page the account's published list holds opens from the pages service. Otherwise each online machine is asked `page_find {page_id}`, which answers `page_found {held, gone?}` even to a locked device, since it is two bits about an id the caller already holds. `gone`, or the pages service's 410, puts "This page was removed." on the card whoever else is silent. The first that holds it is attached, and it unlocks as usual. A machine that cannot say, offline or older than `page_find`, is named on the card, and the search runs again when the machines online change.

**Serving `p/<id>`** takes a rewrite to the shell. The daemon does it in `serveClient`. A hosted client's edge has to as well (`coilyco/infrastructure`, `terraform/aws-gated-sites`), else the path is a 404.

**Link previews.** A preview fetcher that is not signed in gets the hosted client's sign-in, not the page, so only a signed-in browser's share sheet sees the page's title.

* **Signed out on a hosted client** (COI-5136) - the load starts sign-in itself, once, and so does a page named by a notification tap or the service worker's open-page message in a window that is already open. A build that signs in through accounts' own page redirects there, the person presses one passkey button, and they come back to the page. A build that signs in with a passkey on this page asks for the prompt at once. A card with the same button stays up if they return without signing in, close the prompt, or the browser refuses it, and it shows the reason. Nothing asks twice, since the address is dropped at load and a tap is one ask. The app keeps its button, since it restores a stored sign-in first.
* **Which browsers allow the prompt with no tap** - Chrome and Firefox do. Safari from iOS 17.4 does, with a rate limit. Safari 16 to 17.3 allows one per page load, and this is it. Safari 14 and 15 refuse, so they land on the card and its button, which is a tap. WebKit's source on main has no gesture check on a get (`AuthenticatorCoordinator.cpp`, 2026-12-15), and the history is Corbado's write-up. The Android app never takes this path, since an app build signs in through the system browser.
* **A page address in a message** - drawn as a card from this device's own connection, with a tap that opens the page in place by this same route ([link-preview.md](link-preview.md)).
* **A machine's page** - the client picks that machine, waits for its page list, then opens the reader. After 8 seconds attached with no such page, the card says it was removed.
* **A daemon-served client** - there is no account, so the page opens from that daemon with nothing to tap. A remote device reads it and cannot run the passkey unlock there, so it cannot answer.

**The worker answers a launch from the browser's own request** (COI-5226). A gate that redirects only a navigation to sign-in (the hosted edge refuses any other `Sec-Fetch-Mode` with a 401 text) saw the worker's own `fetch(request)` as another mode in Firefox, and showed "Sign in on this site first." as the page. `pwa/sw.js` turns navigation preload on and answers from `event.preloadResponse`, falling back to its own fetch where a browser has none.

A deployment may put its own gate in front of the hosted client. That gate has to keep the query string.

## Build setting

`VITE_TREEHOUSE_PAGE_LINK` is the address of the client a link should open. An app build has no address of its own, so `just aterm-client-build` sets it for app builds. Set it empty to opt out. A hosted web build uses the address it is served from.

## Android

`share` is a command on the [Share target plugin](android-sharetarget.md). It takes only an `http` or `https` address, and the [emulator lane](android-emulator-lane.md) proves the sheet opens with `scripts/ci/lane-steps/share-page.json`. An app built before it says the sheet did not open and shows the address.

## Reopening where the app was left (COI-6279)

The Android app saves its place on every view change under `aterm.spot.v1` (`lib/spot.ts`, `lib/spot.svelte.ts`): the open page with its machine and the frame's scroll, else the open seat with its sidebar tab and sheet. After the system discards the app, a cold start reopens it through the same wait a page link uses, once the machine and sign-in are back. A launch address wins, a place older than 7 days is ignored, and a page that is gone leaves the app home without a word. A page frame reports its scroll through the [bridge](page-store.md) script, so a published page, which has no bridge, returns to its page but not its scroll. A seat's own scroll is not kept. Browsers restore nothing, since an address already names a page.
