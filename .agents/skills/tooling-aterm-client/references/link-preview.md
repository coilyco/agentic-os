# The link preview

**A web address you sent gets a card with its OpenGraph title, description and picture, read by the daemon so the client never fetches a third-party page** (COI-4809, the other half of COI-4509). Code: `aterm/link_preview.go`. The client's half: `aterm-client/src/lib/link-preview.ts`.

## Which addresses

* **Only your own messages.** A reply or a peer message is never previewed. A seat that has read hostile text could write an address carrying a secret, and a host that fetches it has sent it, with no tap.
* **`https` only**, with no user name or password in it, the first 3 in a message. An address a `link_resolve` pattern matches already has a ref row, so it gets no card.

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
