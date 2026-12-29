# A hosted page and its answer store

A seat on a durable host can host a page on its own daemon, with a small store the owner writes answers into from the page itself. Seats of its role read the answers back. This is the daemon half (COI-3759), and the client's reader with the `window.treehouse` bridge is COI-3760. The design is the COI-3756 comment "Design pass: Treehouse Artifacts".

**Only a durable host does this (COI-3767).** A `personal` or `ephemeral` daemon refuses every request below with `not_durable`, and `publish_page` sends a page to the shared pages host there instead, with no store. The welcome feature `page-store` is sent only by a durable daemon, and a client sends no store frame without it. `pages` is the shared-host publish feature and is a different thing.

## The seat side

* **`host_page`** `{title, source | html, page?, waiting?, standing?}`, or `treehouse page host --title --source [--page] [--waiting] [--standing]`. `html` is the page itself, for a seat that cannot write a file (COI-5174). It answers `page_hosted` `{page_id, delivered, url?}`, the url being the [address that opens it](page-open.md).
  * The source follows the [artifact](artifacts.md) rules: one file under the seat's roots, at most 2 MiB of UTF-8.
  * The daemon mints the id, `pg_` plus 20 base32 characters. Passing `page` replaces that page in place and keeps its store and its role.
  * A source holding any live `ATERM_SESSION_TOKEN` is refused with `secret_in_page`.
  * The same per-seat and standing limits apply as for artifacts.
* **`read_page_store`** `{page, since_rev?}`, or `treehouse page store <page> [--since N]`, returns `{rev, full, entries}`. [Who reads it](#who-reads-the-answers) is judged by role.
* **`write_page_store`** `{page, key, value, if_rev?}`, or `treehouse page set <page> <key> <json> [--if-rev N]`. The entry is marked `by: "seat"`.
* **The answer notice.** When a person writes, the hosting seat, while it is still live, gets one `read_messages` line per page within 5 seconds: `page <id> "<title>": <keys> changed, rev <n>`. It names keys and never values. Once that seat has ended or reloaded, one live seat of the page's role gets it, else the director (COI-5109). With neither up the answer waits in the store.
* `set_artifact_waiting` and `remove_artifact` take a page id. Removing a page deletes its store, and `remove_page` and `treehouse page remove` reach a hosted page too (COI-5059). One a linked host keeps is removed there, by id or `page@host`, once its hosting seat has ended. A removed page leaves `artifacts/removed/<id>`, which `page_find` reports as `gone` (COI-5636).

A seat that wants answers to questions writes no page at all: [`ask_page`](page-ask.md) renders one from ask_choice's schema.

## Who reads the answers

The daemon that keeps the page decides (COI-5107), so a seat can host a page and exit.

* **The role that first hosted the page**, the hosting seat included, and **`prod-director`**. Every other role is refused `artifact_owned`.
* **A replacement keeps that role.** Once the hosting seat has ended any seat may still replace, write or remove the page, and replacing it gains no read. Removing it deletes answers the remover cannot read.
* **On a linked host** the same call works: the id is looked for on every [linked host](mesh.md), and `page@host` names one. A daemon that keeps no page of its own, such as a `personal` host, reads this way too. The welcome feature is `page-read`.
* **The id is the handle.** `list_pages` lists this host's hosted pages with their view counts ([page-views.md](page-views.md)), so a reader still gets the answers only by role, and the hosting seat puts the id where the next reader finds it.
* **What this does not stop.** Seats run as one user, so a process can still open the store file, or watch `page_store_changed` on `views`. The rule binds the daemon's read verbs.

A page from an older daemon names no role. A restart fills it in from the live seat or the ledger, and without either only the director reads it.

## Frames (`aterm.daemon.v1`)

* **`artifact`** gains `origin`: `treehouse` for a hosted page, with no `url`, or `claude.ai`. A view with no `origin` is from an older daemon and reads as `claude.ai`. `store_rev` is the store's rev when the page was sent.
* **`page_store_get`** `{id, artifact_id, since_rev?}` answers `page_store` `{id, artifact_id, rev, entries, full?}`. Reading needs no unlock, as reading a terminal does not. A process inside a session on this host is refused `session_descendant`.
* **`page_store_put`** `{id, artifact_id, key, value, if_rev?}` answers `page_stored` `{id, artifact_id, rev}`. A null `value` deletes the key.
* **`page_store_changed`** `{artifact_id, rev, entries}` is pushed on `views` with only the entries that changed, so two devices stay in step.
* **An entry** is `{key, value, rev, updated_at, by}`, where `by` is `person` or `seat`. A key matches `^[A-Za-z0-9._:-]{1,128}$`.
* **A deletion is `value: null`.** It is kept as a tombstone, so a read with `since_rev` reports it. A read without `since_rev` leaves tombstones out and sets `full`. Past 256 tombstones the oldest are dropped, and a `since_rev` below the newest one dropped gets the whole store with `full` set.
* **`if_rev` is the key's own rev** that the writer last saw, and 0 means the key must not exist yet.

## The reply box

Every hosted page has a free-text box under it, which the page's author does not add (COI-4786). It is the client's own, outside the frame, so the page needs no form and nothing it runs can type there or send.

* **`page_reply`** `{id, artifact_id, body}` answers `page_replied` `{id, artifact_id, rev, delivered}`, behind the welcome feature `page-reply`. It takes the same unlock as `page_store_put`, and a process inside a session is refused.
* **The seat is typed to** `[from the owner, on page "<title>", <time>] <text>`, queued and [dated](message-text.md#send-time-and-age) like a peer message. These are the owner's own words. No seat can produce that stamp, since a peer's sender has a role slug there and a body's `[from ` is escaped.
* **The reply is kept** in the store as `treehouse.reply.<ms>-<id>`, `by: "person"`, with no second notice. A `page_store_put` under `treehouse.reply.` is refused `bad_key`, so a page script cannot leave words as the owner.
* **The box on a published page is always drawn** (COI-5818). A machine whose welcome lacks `published-reply`, or no machine at all, leaves it turned off with a note saying why, and the draft stays. The client reads what the machine can do after each welcome (`app.welcomes`), since a reader opened before the welcome landed once kept "no box" for good. A reader opened with no machine attached takes an online one itself (`attachForReply`, a durable one first), since the pages host names none, so a link opened in a fresh tab can send (COI-5818). A machine that answers `no_publisher` or `not_published_here` is not the last: `sendPublishedReply` attaches the next online machine, durable first, and sends again before the refusal shows.
* **A closed publisher** is not typed to. The reply goes on to a live seat of the page's role on that host, else a director there or on a linked host, else a seat of the role (the director for a page with no role) opened on that host (COI-5573). That seat is typed `[from the owner, on page "<title>" (<page id>), published by <seat>, which has closed] <text>`. The answer waits until a seat holds it, up to 3 minutes, and `session` names it. If none takes it, a hosted page keeps the reply in its store with `delivered` 0, and a published page answers `no_publisher`.

**Quote a section** (COI-5270). The reader injects a small script after the bridge, which posts the page's selection up (`{treehouse: "selection", text, box}`, after a 200 ms pause so a touch selection settles). The reader takes it only from that frame's own window, checks it (`src/lib/page-quote.ts`), and draws a Quote button by the selection, shown only where the reply box exists. The button adds `> text` lines to the draft under what is written, so several quotes and a line under each go as one reply. The draft is kept per page, and sending never closes the page. A page can post a fake selection, which only offers a button the person must press. The dev Mock host shows one with `localStorage["aterm.mock-page"] = "1"`.

**A published page** (COI-5274) has no bridge, and its frame is cross-origin, so the pages server's nginx adds the same selection script (see treehouse-servers `docs/pages.md`) and `QuoteButton.svelte` takes it the same way. The reply box under it is the same `PageReply`, behind the welcome feature `published-reply`, which a daemon with a pages host or in the mesh offers. It sends `page_reply` with the published page's id.

**A locked device unlocks inside the reader** (COI-6342). A browser is locked until a passkey unlocks it, and the reader covers the host page, so a locked published page draws the same `Unlock` the host page does under its note (the account's button, the passkey button, or the code steps), and the draft stays while it runs. A note pointing at a page behind the reader left a browser with a disabled Send and no way to lift it.

**Any daemon routes it** (COI-5573). Each daemon keeps which seat published each page from it (`artifacts/published/<page>.json`, written on every publish, dropped on `page_remove`). The one the client uses asks every linked host, the latest publish wins, and that daemon delivers as above.

**The receipt says where it went.** `page_replied` carries `delivered`, `session` (`name@host` from a linked host) and `state`, where `queued` means the seat has not read it. A queued reply whose seat ends goes on the same way. Nothing is stored for a published page, so every miss answers the client, which keeps the draft. `no_publisher` names the hosts that were asked and those that could not be, such as one on an older daemon.

**A link in a page** (COI-5431) opens outside the frame. The frame is `sandbox="allow-scripts allow-forms"` with no popups, so a clicked address would load inside it, and a sign-in page refuses to draw there. A small script, in `pageDocument()` and in the pages server's nginx beside the selection reporter, listens for a click after the page's own handlers, and for an `http` or `https` link to another site posts `{treehouse: "open-link", url}` and stops the load. An in-page `#anchor`, another file of the same page, a `mailto:` and a click the page handled are left alone. `PageLinks.svelte` takes it only from that frame's window, checks it (`src/lib/page-links.ts`), and calls `openExternal`, so a browser opens a tab and the apps open the system browser. A refusal shows in the reader's notice with the address to copy. A page can post a fake `open-link`, so at most one request in 800 ms opens.

**A tracker ref in a page** (COI-6369) is drawn as a link with its title and status. The frame carries a hydrator beside the link reporter, the client resolves the words it posts through `link_resolve`, and nothing is rewritten at publish: [link-resolve.md](link-resolve.md#in-a-page).

**A form in a page** (COI-5573). Without `allow-forms` a browser drops a submission before `submit` fires, so a page's own Submit did nothing and said nothing. The frame now has it, and the policy keeps `form-action 'none'`, so a `submit` handler runs and no form can navigate or send. A form left to the browser breaks that policy, which the frame posts up as `{treehouse: "form-blocked"}`, and `PageFormNotice.svelte` says nothing was sent. The pages server's nginx posts the same for any `submit` on a published page, which has nobody to reach.

## Refusals

A refused put is an `error` that echoes `id` and `artifact_id`, so the bridge rejects the right promise.

* `locked` - a brokered device that has not unlocked. A write is input a seat reads, so it takes the same gate as typing.
* `session_descendant` - a process inside a session. Seats write with `write_page_store`.
* `no_artifact`, `bad_key`, `not_durable`, and `artifact_owned` for a read by another role.
* `too_large` - a value over 64 KiB.
* `store_full` - more than 256 keys or 1 MiB a page.
* `store_conflict` - a stale `if_rev`.
* `rate_limited` - more than 10 writes a second to a page. It carries `retry_after` in seconds.

## The client side

The reader (COI-3760) opens a `treehouse` page live in the same `sandbox="allow-scripts allow-forms"` frame, with the policy pinned first and `connect-src 'none'`. `page-bridge.ts` injects a short script right after the policy.

* **`window.treehouse`** - `store.get(key)`, `store.set(key, value)` (null deletes), `store.list()` as `{key: value}`, `store.onChange(cb)`, and `page: {id, title}`. The transport is JSON-RPC 2.0 over `postMessage`. A refusal rejects with `code` set to the daemon's reason, and `retryAfter` when rate limited.
* **The parent answers only its own frame.** A message from any other window is dropped unread. The reader names the page itself and never reads an id from a message. A method other than the three answers `-32601`, and a bad key `-32602`.
* **Reads are deltas.** The bridge keeps what its reads returned and asks with `since_rev`. A push never moves that rev, so a rebuilt bridge reads in full and a missed `page_store_changed` is caught up on the next read.
* **Locked or offline.** A write refused `locked`, or a device whose unlock lapsed, shows the reader's Unlock. An offline machine says so, and a store call rejects with `offline` rather than answering an empty store.
* **Tests** - `page-bridge.test.ts` covers the source check, an ignored id, `-32601` and refusals. The `page-store` journey runs the fixture page in a browser against the mock daemon, and a network route sees no request leave.

## On disk and on the wire

* Stores are `artifacts/stores/<page>.json`, 0600, written to a temp file and then renamed. The subdirectory keeps the restore glob from reading a store as a page.
* A hosted page keeps its store across its seat ending, a reload and a restart, standing or not, and a page that closes takes its store with it. Past 32 ended pages that are not standing, the unanswered and then the oldest close.
* **Frames are encoded with `<`, `>` and `&` unescaped.** Go's default escape turns each into six bytes, so a 2 MiB page could pass the broker's 4 MiB read. A page whose frame would still pass that is refused `too_large` before it is kept.
* **Every listener refuses `Origin: null`**, the origin of a sandboxed page, as defense in depth behind the client's sandbox and policy.
