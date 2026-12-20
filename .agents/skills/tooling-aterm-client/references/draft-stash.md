# Draft stash: an unsent draft moved out of a seat's box

A draft holds every queued message and blocks the daemon's update ([kai-draft.md](kai-draft.md)). Stashing keeps the text on the host and empties the box, so both proceed. Nothing is deleted until the person discards it (COI-5489).

**Welcome feature `draft-stash`.**

## Who may stash

* **The daemon**, a draft untouched for `--draft-stash-after` (`ATERM_DRAFT_STASH_AFTER`), 24h unless set, `0` for never.
* **Any seat**, a draft at least that old (24h when the setting is `0`). `treehouse draft stash <target>`, or the MCP tool `stash_draft {to}`.
* **A coordinator or director seat**, and **the operator**, at any age.
* **Across hosts**, `name@host` for the director and the operator, checked again by the far daemon (`mesh_stash`). The text stays on the seat's host.

Nobody stashes a shell, a seat on a prompt, or one typed in during the last 30s (`closeTypingHold`). A seat is answered with the draft's size, age and id, **never its words**.

## What happens, in order

1. **Redraw and read again.** A box holding only what a damaged screen left (spinner text, seen 2026-12-20) is released and nothing is stashed.
2. **Capture the whole draft, or refuse.** See below.
3. **Write the stash.** A failed write leaves the box alone.
4. **Clear** with Ctrl+K then Ctrl+U until the box is read empty, and one Backspace to leave shell mode. Ctrl+C is never used: during a turn it interrupts the turn and leaves the draft. A person typing stops the clear, and the stash keeps its whole copy.

## What the text is

* **claude** - the box as read from the screen. Where the typed keys match it they are used, which keeps the real line breaks. A folded `[Pasted text #N +M lines]` or image mark is put back from the pastes the daemon saw typed, and **a mark it cannot put back refuses the stash**.
* **codex, goose, opencode** - the typed keys, since their boxes are not read for text. **A record that may be short of the box refuses**: a recalled line, a popup completion, no record, or a daemon that took over with text already there. After a moved cursor the text can be out of order.
* **`typed`** holds the raw keys when they differ from `text`.

A draft's age, keys and pastes go in the seat's mail file, so a daemon restart does not make it new again, and its count holds messages as before. A terminal's keys never go there.

## The store

`drafts.json` beside `notes.json` in the daemon's state directory, `{format: "aterm.drafts.v1", drafts}` oldest first, 0600. It keeps the newest 64. An unreadable file is renamed `.unread`, never written over.

## Frames (`aterm.daemon.v1`)

* **`draft_stash {id, token, target}`** answers **`draft_stashed {session, draft_id, text}`**, `text` a summary. No `draft_id` means nothing was there.
* **`drafts {id}`** answers **`drafts {drafts: [{id, session, ref, started, role, identity, seat, host, typed_at, stashed_at, by, text, typed, seen}]}`**, newest first. `by` is a seat's name, `auto` or `operator`.
* **`draft_restore`, `draft_discard`, `draft_seen {id, draft_id}`** answer `drafts`.
* **`drafts_changed`** is broadcast and carries nothing, so the client asks again.

The last two bullets' asks are judged as typing is: a process inside a seat, or a locked device, is refused.

**Restore** types the text into the same seat's empty box as a paste, with no Enter and no control characters but newline and tab. The entry goes only once the box holds it. An ended seat has no box, so its text is copied by hand.

## The client

One quiet line in the notice stack for a stash the person neither made nor dismissed, with Show (`StashCard.svelte`). The seat's composer offers its own stashed drafts, and those of ended seats, as one folded row (`SeatDrafts.svelte`). No push and no alert. `?drafts` on the dev Mock host seeds two.
