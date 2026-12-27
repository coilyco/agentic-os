# The link preview

**A web address you sent gets a card with its OpenGraph title, description and picture, read by the daemon so the client never fetches a third-party page** (COI-4809, the other half of COI-4509). Code: `aterm/link_preview.go`. The client's half: `aterm-client/src/lib/link-preview.ts`.

## Which addresses

* **Every message previews with no tap, a seat's included** (Kai, 2026-12-15, COI-5135). Every address outside a code span gets a card, a bare one as well as a labelled one. Kai had to tap each card open and called it obnoxious, so she overruled the earlier rule that held a seat's address until a tap (agentic-os#948). **Do not put the tap back.** The exposure, accepted: the daemon fetches an address a seat wrote, so whatever the seat put in it reaches that host with no tap. Seats already have their own network access, so this adds little. A page with nothing to show draws no card, and the daemon's own bounds below still hold.
* **`https` only**, with no user name or password in it, the first 12 in a message (the bound was 3, and 12 still guards the daemon's fetches). An address a `link_resolve` pattern matches already has a ref row, so it keeps no card.
* **A phone gets a compact card** (width up to 720px, or a phone on its side, COI-5413). It keeps the title, the real host and a 40px picture, and drops the site name and the description. The desktop card is unchanged. `cardWords` in `link-preview.ts` decides the words.
* **A site's stock card draws nothing** (COI-5466). Every claude.ai artifact address answers with the same `Claude Artifact` title and blurb, which says nothing about the doc, so `isStockCard` in `link-preview.ts` drops it and the link in the message stays. An artifact with a title of its own still draws. Add a site there only after reading its real tags.
* **A Treehouse page address is a local card, never a fetch.** Any `http(s)` address whose path ends `p/<id>` (with an optional slug), or with the older `?page=<id>` and `&host=<daemon>`, draws a card in anyone's message, a seat's included. It reads this device's own connection only (`page-card.ts`): the title, the hosting seat and machine, and **Waiting for your answer**, **Answered, rev N** (the store's rev above 0, from the `artifact` frame's `store_rev` and later `page_store_changed`), **Open, not waiting** or **Its seat has ended**. A page this device has not read says **Not read yet. Open it to connect.** A tap opens the page in place through the same route as a launch address ([page-open.md](page-open.md)), so the address's own origin never decides anything. The rev counts a seat's writes as well, so a seat that wrote to its own store reads as answered.

## The frame

* **Feature** - `link-preview` in `welcome`.
* **Request** - `{type: "link_preview", id, url}`, one address each, so a reply stays bounded.
* **Reply** - `{type: "link_preview", id, preview: {url, state, title?, description?, site?, image?: {type, data}}}`. `url` is echoed exactly.
* **state** - `ok` (there is at least a title), `none` (a page with nothing to show), `refused` (an address the daemon will not fetch) or `unavailable` (no answer). Only `ok` draws.
* **image** - `type` is `image/png`, `image/jpeg`, `image/gif` or `image/webp`, told from the bytes, never SVG. `data` is base64 of at most 400,000 bytes. A larger or odd picture is left out and the rest still answers.
* **Words** - someone else's: control characters removed, title cut to 200, description to 300, site to 80. Drawn as text.
* **Order** - replies can pass each other, so match on `id`.
* **Gate** - the same as `transcript`: a remote device needs its passkey.
* **Refusals** - an `error` frame with the request `id` and a `reason`: `passkey_required`, `not_configured`, or `session_descendant` / `peer_unread` for a caller inside a session or one the daemon cannot name, so a seat cannot pick what the host fetches.

## What the daemon must hold to

* **Public addresses only.** Refuse a name that resolves to loopback, private, link-local, `100.64.0.0/10` (the tailnet), unique local, multicast or unspecified, and also reserved ranges, IPv6 ranges that embed IPv4, and this host's own interface networks. A name with any such answer is refused whole. Check the address actually dialed, on the first request, every redirect and the picture, so a second DNS answer cannot swap it.
* **No identity.** No cookies, no `Authorization`, no `Referer`, and a generic `User-Agent`. Port 443 only, no proxy from the environment.
* **Bounded.** 3 redirects, each `https`. 10 seconds in all. HTML only, read to `</head>` or 512 KB.
* **Reuse** - an `ok` or `none` answer for 10 minutes, `refused` for 1, in a capped cache. Logs name no address.
* **Backoff** - `unavailable` is held for 1 minute, then twice as long for each failure in a row, up to 15.
* **A way off** - `--link-previews=false` (`ATERM_LINK_PREVIEWS`) stops the fetching and drops the feature. `--link-preview-skip` (`ATERM_LINK_PREVIEW_SKIP`) names a domain never fetched, its subdomains too, which answers `refused`. Previews are on by default.
* **A page that does not answer 2xx** is `unavailable`.
