# A seat's artifact in the client

**Seats publish no claude.ai artifacts or Claude Docs (COI-5467).** A page for the human goes on a Treehouse page ([hosted](page-store.md) or `publish_page`), and a large reference doc goes to Notion. This page describes the client path for artifacts that already exist.

A seat can put a claude.ai artifact in front of Kai without her leaving aterm. claude.ai refuses to be framed (`frame-ancestors 'self'`, measured in COI-3325), so the [host daemon](../../../../docs/aterm-daemon.md) pushes the seat's own source file and the client draws that, with a link out to the page. This page is the daemon half (COI-3329) and the client's reader (COI-3330).

**`treehouse artifact add --url <page> --title <name> --source <file> [--waiting] [--standing] [--focus]` registers a page.** `treehouse artifact waiting <url|id> [--off]`, `treehouse artifact focus <url|id>` and `treehouse artifact remove <url|id>` change it. The MCP tools are `add_artifact` (with `focus`), `set_artifact_waiting`, `focus_artifact` and `remove_artifact`. The seat is named by its `ATERM_SESSION_TOKEN`, as `send` is.

**The daemon reads the file, not the verb.** The request carries an absolute path, so the check cannot be skipped by a client that sends bytes.
* The address must be exactly `https://claude.ai/artifact/<id>` (`bad_url`). The id becomes the page's own.
* The path must resolve, symlinks followed, to a regular file under the seat's spawn working directory, its session shadow root, its `TMPDIR`, or `claude-<uid>` under `/tmp` (`bad_path`). A root of `/` admits nothing. `claude-<uid>` is the harness scratchpad and is shared by every claude seat of this user, since the daemon cannot name one seat's. A shadow made after the spawn counts through its native lease, `projects` and `tmp` only, when the lease's process runs under the seat. A seat adopted after a daemon restart keeps that, its working directory and that scratchpad.
* At most 2 MiB (`too_large`), checked on the stat and again on the read. It must be UTF-8 (`not_text`). The title is 1 to 200 bytes with no control character.
* At most 16 pages per seat and 16 standing in all (`too_many`).

## Frames

Welcome feature `artifacts`. They ride the `views` channel, replayed on `subscribe` and pushed live.
* `artifact` `{session, artifact: {id, origin, url, title, waiting, standing, html, seat_ended?}}` is a whole page. `origin` is `claude.ai` here, and a durable host's own page is `treehouse` with no `url` ([page-store.md](page-store.md)). A second add of the same address pushes it again and the client replaces by `id`.
* `artifact_update` `{session, artifact_id, waiting?, seat_ended?}` carries only what changed. A new title or source is a whole `artifact`.
* `artifact_closed` `{session, artifact_id}`.
* `artifact_focus` `{session, artifact_id}` asks the client to bring the page forward, as when the seat is asking Kai about it (COI-3939, feature `artifact-focus`). It is live only, never replayed on `subscribe`, so a reconnect never pulls the panel. `session` is the page's owner, as on `artifact`.
* The requests are `artifact_add` `{token, url, title, path, waiting?, standing?, focus?}` answering `artifact_added` `{artifact_id, delivered}`, and `artifact_waiting`, `artifact_focus` and `artifact_remove` `{token, artifact_id}`. `artifact_id` takes the address or the id, and a hosted page's id. An add with `focus` pushes `artifact` then `artifact_focus`. `artifact_focus` answers `artifact_focused` `{session, artifact_id, delivered}`, `delivered` 0 when no client watches `views`. A focus, on its own or on an add, spends the seat's `media_show` window, so too many in a minute is `too_many`. Refusals carry `reason`: `bad_url`, `bad_path`, `too_large`, `not_text`, `too_many`, `artifact_owned`, `no_artifact`.
* **The daemon sends no `csp` and no `live`.** The sandbox policy is the client's.

## When the seat ends

* `session` is the posting seat's name and stays so as provenance. Pool names recur, so a client must not read it as a live seat once `seat_ended` is true.
* A claude.ai page that is not `standing` gets `artifact_closed`. A standing page, and every [hosted page](page-store.md), gets `artifact_update {seat_ended: true}`, no close, and keeps its waiting state.
* **Ownership.** Only the seat instance that posted a page, named by its name and start time, changes or focuses it. Once the owner of a standing or hosted page has ended, any seat may change or remove it, and a later add of the same address takes it over as a whole `artifact` with the new seat's name.
* **A restart keeps standing and hosted pages.** Pages are written to `artifacts/` beside the ledger (`~/.local/state/aterm/artifacts`, 0700 directory, 0600 files). After a restart a page whose seat was adopted comes back as posted, a standing or hosted page whose seat is gone comes back with `seat_ended`, and any other page is dropped. A file the daemon did not write is left alone.

**The source and the path are never logged.** The daemon logs the seat and how many clients took the page.

## The reader (COI-3330)

* **A list, "Pages for you".** At the top of the seat overview and of every seat's Views tab. It holds seats' pages and, signed in, every published one (COI-4790). Order: waiting, live seats', published newest first with their age, then ended seats'. A row is the title, who posted it (`from Imp-Dragonfly, seat ended` once that seat is gone) and a Waiting chip. With no pages at all it shows nothing.
* **Putting rows away.** Each row has a dismiss button, and Clear all ended dismisses every page from an ended seat. An ended seat's page also leaves on its own after 24 hours (Settings, 1 hour to Always) unless it is marked waiting. Dismissed lists what was put away, with Restore. Nothing is deleted. A page published again, or newly waiting, comes back.
* **Kept on this device only.** `page-dismissals.svelte.ts` is the one store, until the daemon keeps it (COI-4804). The daemon also sends no page times, so a seat's page shows no age and the 24 hours start when this device first sees the seat ended.
* **A page opens in a full-screen reader** over whatever is on screen, drawn from the source the seat published it from. The frame is `sandbox="allow-scripts"` and never `allow-same-origin`, so a page runs with no origin and no access to this app's storage. The client pins a policy first that lets only the hosts the Artifact tool allows load (cdnjs, jsDelivr, unpkg, the Tailwind and jQuery CDNs, Google Fonts and its font files), with no network for the page itself. The daemon sends no policy. `artifact-pages.ts` holds the list and a test pins the sandbox word.
* **Open on claude.ai is a secondary text link** in the note above the source (COI-3760). [More](page-open.md) opens it too. claude.ai refuses to be framed, so the real page opens in the device's own browser. Only an address that is exactly a claude.ai artifact is offered.
* **A page with `origin: treehouse` opens live** with `window.treehouse`, and has no link out ([page-store.md](page-store.md#the-client-side)).
* **A page that calls `window.claude`** says "Answer on the page", since a copy here cannot save an answer. A page whose seat ended says so, and a page its seat closes says so and leaves the list. A page with no source says so and still offers the real page.
* **Attention.** A waiting page already counted as needing Kai (COI-3342). Its toast now opens the page, not the seat that left it. Focus moves into the reader and back to its row, Escape closes it, and the page behind is inert while it is open.

## A seat brings a page up (COI-3905)

* **The frame** is `artifact_focus {session, artifact_id}` on the `views` channel, live only, with welcome feature `artifact-focus` (COI-3939). `session` is the page's owner, so the client keys on `artifact_id`. A focus for a page the client does not hold changes nothing.
* **Whose panel.** The owner's seat when it is live, or the seat on screen once the owner has ended. A focus for a live seat Kai is not looking at waits until she opens it.
* **Beside the seat** the Views tab opens with the page docked at its top, under a pinned question (COI-3865), in the reader's sandbox, with Open full and Close. A page kept by its host (`origin: treehouse`) and a page with no source offer Open full only, since the live store is the reader's.
* **Below the split** with no question, the sheet rises on it. With a question up, one row above the card names the page and opens the reader, and Back returns to the question.

## Treehouse pages

A seat can also publish a page that Treehouse hosts, so the owner opens it from any client while this machine sleeps (COI-3770). The host is the shared static host in treehouse-servers `docs/pages.md`.

* **Verbs** - `treehouse page publish --title <name> --path <file|dir> [--page <id>] [--public [--expires 7d|never]]`, `treehouse page list`, `treehouse page remove <id>`, `treehouse page unshare <id>` and `treehouse page pin|unpin <id>`. The MCP tools are `publish_page`, `list_pages`, `remove_page`, `unshare_page`, `pin_page` and `unpin_page`. The pages host expires a page 30 days after its last publish unless pinned (COI-5881), and `list_pages` shows `pinned` or `expires=`.
* **Views** - the daemon counts each time Kai's client opens a page, and `list_pages` shows `views` and `last_viewed` ([page-views.md](page-views.md), COI-5679).
* **Removal** - a visible client reads the published list every 5 seconds, so a removed page leaves it without a reload, its held view URL goes, and an open reader says it was removed (COI-5636).
* **Inline** - `publish_page` also takes the page as `html`, at most 2 MiB, so a seat with no way to write a file can publish (COI-4677). Give `html` or `path`, not both. The token check below covers it.
* **Public link request** - `publish_page` and `page publish` take `public: {expires}` or `--public [--expires]` (COI-5733). The publish stays private and succeeds, and the daemon scans the same bytes (a secret refuses the request, naming rule, file and line) then files a share request on the pages host, where the owner approves on a card. The daemon polls every 30 seconds and types the outcome into the seat, and a restart forgets the watch. `unshare_page` ends the page's links and withdraws its pending requests. A republish asks again.
* **What is sent** - one `.html` file as `index.html`, or a directory holding `index.html` and its assets, read by the daemon from the seat's roots, at most 8 MiB and 64 files. Dot files stay home, a symlink is refused, and a file holding a live session token is refused with `secret_in_page`.
* **Who sends it** - the daemon, with a publish token accounts mints for its certificate and a fresh proof. The seat never holds a token. The daemon needs `--treehouse-pages <https address>` beside the three broker flags, and without it a request answers `no_pages`.
* **Who reads it** - only the account that owns the host, through a signed URL that lasts 15 minutes. The page runs sandboxed with `connect-src 'none'`, so it saves no answers yet (COI-3759).
* **Where the owner opens it** - signed in, "Your pages" on Pick a host lists the account's hosted pages from the pages API, with every machine off (COI-3773). A row opens `HostedPageReader`, an iframe from the signed URL with `sandbox="allow-scripts"` and no referrer. Reload signs a new URL. An app build gets `VITE_TREEHOUSE_PAGES_URL`, and a build without it shows no list.

## A shown page stays in the transcript

A step that published or hosted a page draws an entry with the page's title and **Open** (COI-4957). `lib/page-shown.ts` reads the line the page tools print, so the daemon sends nothing new. Backing out of any page focuses the message box, which shows `re: <title>` with an X. The next send puts that line first. A `!` line or a `/` command goes as typed and keeps the reference for the send after it.
