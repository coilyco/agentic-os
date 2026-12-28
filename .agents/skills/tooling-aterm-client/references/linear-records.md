# The Linear records

**The daemon lists the records waiting on the user, reads one whole, comments on it and moves its status, with the user's own connector sign-in, so no token or connector address reaches a client** (COI-5988, the daemon half of COI-5984). Code: `aterm/linear_records.go`. It shares the `link_resolve` connector machinery ([link-resolve.md](link-resolve.md)), including the rate-limit pause.

## The frames

* **Features** - `linear-records` in `welcome`, only when the host has a usable connector. `linear-write` as well, only when the user's file says `"write": true`. A client hides the tab without the first and the reply and status controls without the second.
* **Requests** - `{type: "linear_list", id, list: "waiting"}`, `{type: "linear_record", id, key}`, `{type: "linear_comment", id, key, body}`, `{type: "linear_status", id, key, to}`. `to` is a status name from the record's `next_statuses`.
* **Replies** - the same `type` and `id`, with everything under one `linear` object, as `link_preview` nests under `preview`: `{state, records?, record?, comment?, status?, more?, more_comments?}`. Replies can pass each other, so match on `id`.
* **state** - `ok`, `not_found`, `no_access` or `unavailable`, as in `link_resolve`. A read or write that did not happen says so here and carries no data.
* **Gate** - the same as `transcript`: a remote device needs its passkey. A write also takes the typing guard, so a process inside a seat's session is refused with `session_descendant`. A write frame is sent only from a client gesture, and the daemon never replays one after an unlock.
* **Refusals** - an `error` frame with the request `id` and a `reason`: `passkey_required`, `session_descendant`, `not_configured`, `read_only` (a write where `write` is not set) or `unknown_status` (a `to` the record's team lacks).

## The data

* **records** - at most 50, newest activity first, each `{key, title, url, status: {name, type}, assignee?, updated}`. `more` says there were more than it holds.
* **record** - a row plus `description`, `parent?: {key, title}`, `children: [{key, title, status}]`, `comments: [{id, author, created, body}]` (the first 30, oldest first) and `next_statuses: [{name, type}]`. `more` says the description or children were cut, `more_comments` says comments were. The client links the record's `url` for the rest.
* **next_statuses** - the record's own team's statuses in workflow order, less the one it is in and the duplicate type. The client hard-codes none.
* **Text** - someone else's words, cut to length with control characters removed, and an `<issue/>` tag shown as the ref it names. Drawn as text or sanitised markdown.
* **comment** - `{id, created, body}` as posted. **status** - the `{name, type}` the record moved to.

## What the daemon keeps

* **Held reads** - a list or record is answered from memory for 15 seconds. Every write drops them all, and drops `link_resolve`'s held answer for its record, so the next read is fresh.
* **A rate limit, or a connector that will not open** - pauses every call as `link_resolve` does, and answers `unavailable` until it ends.
* **Identity** - every write posts as the one key's Linear user, which is also the user seats post as. `comment_suffix` ends each comment the daemon posts, so a person's can be told from a seat's. It is off unless set.

## Turning it on

Write `~/.config/aterm/linear.json` and restart the daemon. `--linear-config` or `ATERM_LINEAR_CONFIG` names another file, and `off` reads none.

```json
{
  "url": "https://linear-gateway.example/mcp",
  "authorization_command": ["sh", "-c", "printf 'Bearer %s' \"$(cat ~/.linear-key)\""],
  "write": true,
  "waiting_filter": {"labels": {"$any": ["needs-me"]}},
  "comment_suffix": "-- from Treehouse"
}
```

* **Sign-in** - the same forms as `links.json`: `authorization_command`, `headers`, or a stdio `command`. The connector serves `ListIssues`, `RetrieveEntities`, `PostComment` and `UpdateIssue`.
* **waiting_filter** - the connector's own issue filter, so which records wait on the user is the user's word. Absent, it is assigned to the sign-in's user, which on a key every seat shares is wide. A finished record is never waiting, whatever the filter says.
* **write** - set only when the sign-in may comment and change status.
* **Reply shape** - the gateway sends YAML-like prose in `content[0]` and the JSON only in `structuredContent`, so the daemon reads `structuredContent` first and the text block only when a connector has none (COI-6168).
* **Failure** - a file that does not parse turns the feature off and says why in the daemon log.

## The client

The Linear screen is `aterm-client/src/panels/LinearPanel.svelte` (COI-5984), reached from the **Linear** button on the seat overview. The button shows only when `welcome.features` lists `linear-records`, so a host with no file shows no tab.

* **List** - the `waiting` records as rows (key, status, title, age). Empty is "Nothing is waiting on you", because which records wait is the user's `waiting_filter`, and no client code names a label or a team.
* **Record** - description, parent, children and comments (oldest first, as sent), drawn as sanitised markdown. A `more` or `more_comments` line links the record's `url`.
* **Reply and status** - only with `linear-write`. A comment box and one button per `next_statuses` name, each sent from a tap. The client keeps no status list.
* **Failures** - each refusal reason has its own sentence (`lib/linear.ts`). A refused comment keeps its text in the box, and drafts survive Back.
* **Checks** - `lib/linear.test.ts` (decoders and words) and `journeys/linear.dom.test.ts` against the mock daemon's `linear` option (`testing/mock-linear.ts`). No live daemon has a `linear.json` yet (COI-6126).
