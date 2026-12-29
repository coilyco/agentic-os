# The link resolve

**The daemon resolves a ref such as `ABC-123` in a transcript to its live title and status, with the user's own connector sign-in, so no token or connector address reaches a client** (COI-4760, the daemon half of COI-4509). Linear is the one source so far. Code: `aterm/link_resolve.go`. The client's half: `aterm-client/src/lib/link-refs.ts`. Whole records, comments and status changes are [linear-records.md](linear-records.md).

## The frame

* **Feature** - `link-resolve` in `welcome`, only when the host has a usable connector.
* **Patterns** - `welcome.link_patterns: [{source, pattern}]`. The client finds refs with these and nothing else.
* **Request** - `{type: "link_resolve", id, refs: [string]}`, 20 refs at most.
* **Reply** - `{type: "link_resolve", id, links: [{ref, source, key?, state, url?, title?, status?: {name, type}, assignee?}]}`, one per requested ref, in order, `ref` echoed exactly.
* **Order** - replies can pass each other, so match on `id`. A ref the connector has not answered in 10 s is `unavailable`.
* **Gate** - the same as `transcript`: a remote device needs its passkey.
* **Refusals** - an `error` frame with the request `id` and a `reason`: `passkey_required`, `too_many_refs` (refused, never cut) or `not_configured`.

## A link

* **source** - `""` for a ref no pattern matches whole. That one is `not_found`, with no `key`.
* **key** - the issue the ref names, on every state when `source` is set. A bare ref and its URL share a key, so a client draws one row for both.
* **state** - `ok`, `not_found`, `no_access` or `unavailable`. One bad ref never fails the batch. `no_access` is a refused sign-in, or a refusal the connector words as one. An issue the sign-in cannot see may read as `not_found`.
* **url** - `https` only, on any state where one can be built: the connector's own, else the ref when it is a URL, else `issue_url`.
* **title**, **status**, **assignee** - on `ok`. They are someone else's words, cut to length with control characters removed, and drawn as text. `status.type` is an open string.
* **Freshness** - an `ok` answer may be stale by the time it arrives, see below.

## What the daemon keeps

Every request to a connector is charged against its limit, so the daemon asks as rarely as it can (COI-4871).

* **One ask per issue, and one call for the issues asked together** - however many clients ask. Refs due a call within 25 ms share one `RetrieveEntities`, 20 at most, since a gateway such as mcp-beaver meters calls and not refs (COI-6364). A call refused as a whole is asked again one ref at a time, as is a moved issue the counts cannot tell from a missing one. The 1000 most recently asked issues are held.
* **Stale while revalidate** - an answer is fresh for 10 minutes. After that it is still given at once, and asked for again behind the reply. Past 24 hours it is not shown.
* **A failed ref** - waits 30 s, doubling to 15 minutes. A good answer already held stays.
* **A rate limit, or a connector that will not open** - pauses every call to that source. After a 429 that is its `Retry-After`, **capped at 5 minutes**, since Linear asks for an hour while its budget refills all along (COI-4892). Then **one** call probes, and each further refusal doubles the pause up to 15 minutes. The log names each probe's outcome.
* **Across a restart** - `links-cache.json` beside the daemon's pins (mode `0600`, it holds titles and assignees) restores answers and any pause. A changed source config drops its entries.
* **Measuring it** - the daemon log says, at most every 10 minutes, how many refs were asked, how many calls went out, and how many were turned away for volume.

## In a page

**A bare ref in a seat's page is drawn as a link to its record with the title and status beside it** (COI-6369), with no change to the author's HTML. Code: `aterm-client/src/lib/page-refs.ts` and `PageRefs.svelte`.

* **Render time, not publish time.** A status moves, so one baked in at publish is wrong an hour later. A published page can also become a public link, and a rewrite at publish would put a private record's title in a file anyone with the link reads. The client never frames a public link, so nothing hydrates there. The page has no network, so it asks its parent, as it does for a link click.
* **The frame** - a script in `pageDocument()` and in the pages server's nginx (treehouse-servers `pages/nginx`, a copy, so change both) finds words shaped like a ref (`ABC-123`) in text nodes, skipping `a`, `code`, `pre`, `script`, `style`, `textarea` and a word that sits inside an address. It posts `{treehouse: "refs", refs}` once per word, 100 at most, and sweeps again for what the page's own scripts write later.
* **The client** - `PageRefs.svelte` takes the post only from that frame's window, keeps the words that `welcome.link_patterns` read whole, and sends them through `link_resolve` in batches of 20. The patterns stay the one authority on what a ref is.
* **The answer** - `{treehouse: "refs-resolved", links: [{ref, url, title, status?}]}`, only for state `ok` and an `https` address. The frame takes it only from its parent, wraps each ref in an `<a href>` and adds ` Title (Status)` after it, set as text. A click goes through the link reporter, so the record opens outside the frame.
* **When it does not hydrate** - a locked device, a host with no connector, a ref the connector did not answer, or a refused call leaves the page's text as written. A host that connects or unlocks late answers what the frame already asked.
* **What a page can do** - a page can post any word shaped like a ref and read the title and status of a record the signed-in connector can see. It has no network to send them on, and the same connector already reads every transcript.
* **Not yet** - `owner/repo#n` pull requests. No source resolves them, so the daemon has no pattern to read them by.

## Turning it on

Write `~/.config/aterm/links.json` and restart the daemon. `--links-config` or `ATERM_LINKS_CONFIG` names another file, and `off` reads none.

```json
{"sources": [{
  "source": "linear",
  "url": "https://mcp.linear.app/mcp/readonly",
  "authorization_command": ["sh", "-c", "printf 'Bearer %s' \"$(cat ~/.linear-key)\""],
  "patterns": [
    "https://linear\\.app/acme/issue/ABC-[0-9]+(/[a-z0-9-]*)?",
    "\\bABC-[0-9]+\\b"
  ],
  "issue_url": "https://linear.app/acme/issue/{key}"
}]}
```

* **Sign-in, one of** - `authorization_command`, which prints the whole `Authorization` value, so no file holds the key. `headers`, where `${NAME}` reads the daemon's environment. Or `command`, `args`, `env` and `cwd` for a stdio bridge that signs in itself.
* **patterns** - the whole match is the ref. Go and JavaScript must read one the same way, so no inline flags, named groups, POSIX classes or escapes past `\b \d \w \s`. The daemon logs and leaves out any other.
* **Failure** - a file that does not parse turns the feature off and says why in the daemon log.
