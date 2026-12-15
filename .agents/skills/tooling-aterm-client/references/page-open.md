# Open a page in the browser, or share it

A person wants longer with a page a seat just made (COI-4965). The page reader's **More** menu has **Open in browser** everywhere, and **Share** on Android, which opens the system share sheet. The menu works by keyboard: arrows, Home and End move, Escape closes the menu and leaves the page up.

**What a person sees, worst first.** A browser that will not open, or a sheet that will not show, leaves a sentence and the address on screen to copy. A link to a machine that is offline, or is not on the account, says which. A signed-out browser says it needs a sign-in to open the page. A page with no address has no menu item, and a menu with nothing in it is not drawn.

## Which address

`src/lib/page-open.ts` holds the rules.

* **A published page** (the pages service) - this client's own address plus `?page=<id>`.
* **A page a machine keeps** (`host_page`) - when that machine is on the signed-in account, the client's address plus `?page=<id>&host=<dmn id>`, where it renders and takes answers. Otherwise the hosting daemon's own `https` address plus `?page=<id>`, which needs no account and reaches only devices that reach the daemon.
* **A claude.ai artifact** - its own address.

The daemon builds the same addresses for the tools (`pageAddress` in `aterm/treehouse_pages.go`, mirroring `atClient` here, with `page` before `host`). `publish_page` returns the client address when the deployment names one. `host_page` returns the account route with `&host=<dmn id>` when it names a client and the daemon has a Treehouse identity, and no address otherwise, since only a client knows which daemon address it dialed.

**Cite a page by that full URL, never a bare `pg_` id** (COI-5135). The client hydrates the URL for the reader, and an id alone sends them hunting. With no URL returned, say so and give the id.

A loopback address is never offered to Share, since no other device reaches it.

## Opening the address

`?page=` is read at launch and dropped from the address bar. It is held for the tab across a sign-in redirect (`page-link.ts`).

* **Signed out on a hosted client** - the client goes straight to accounts, where the person presses one passkey button, and comes back to the page. A card with the same button stays up if they return without signing in.
* **A machine's page** - the client picks that machine, waits for its page list, then opens the reader. After 8 seconds attached with no such page, the card says it may have been removed.
* **A daemon-served client** - there is no account, so the page opens from that daemon with nothing to tap. A remote device reads it and cannot run the passkey unlock there, so it cannot answer.

A deployment may put its own gate in front of the hosted client. That gate has to keep the query string.

## Build setting

`VITE_TREEHOUSE_PAGE_LINK` is the address of the client a link should open. An app build has no address of its own, so `just aterm-client-build` sets it for app builds. Set it empty to opt out. A hosted web build uses the address it is served from.

## Android

`share` is a command on the [Share target plugin](android-sharetarget.md). It takes only an `http` or `https` address, and the [emulator lane](android-emulator-lane.md) proves the sheet opens with `scripts/ci/lane-steps/share-page.json`. An app built before it says the sheet did not open and shows the address.
