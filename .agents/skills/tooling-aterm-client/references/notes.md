# Notes: a sticky short message from a seat to the person

A note is plain text a seat leaves for the person (COI-5213). The daemon keeps it until a person dismisses it, shows it on every client attached to that daemon, and sends it as a push. It exists because `notify_kai` reached 0 clients when none was attached, and a note does not depend on one.

**Welcome feature `notes`.** A client that sees it uses the frames below.

## The cap: 1024 UTF-16 units

`maxNoteUnits` is 1024, counted in UTF-16 code units, which is what Android counts. `Notification.MAX_CHARSEQUENCE_LENGTH` is 1024 in `frameworks/base` `core/java/android/app/Notification.java` (the same value in android-12 through android-16 and main), and `Notification.safeCharSequence` cuts the title, the text and `BigTextStyle.bigText` to it. FCM takes 4096 bytes of data and the broker holds it under 4000 (`FCMDataMax`), cutting the body first. A 140-character body was this path's own limit before notes.

* **Not verified on a device.** SystemUI draws an expanded notification at most 358dp tall (`notification_max_height`), so a note near the cap can clip in the shade. The tap opens the app, and the stack shows the whole note.
* **Counting.** 512 emoji are 1024 units and pass, 513 do not. A Go rune count or a UTF-8 byte count gives other answers, so use `noteUnits` in the daemon and `text.length` in a JS client.

## MCP tool

`send_note {text}` from any seat. The daemon cleans the text (line breaks and tabs stay, other control and format characters go), refuses an empty one, and refuses one past the cap with the cap in the error (`bad_text`). One per ten seconds per seat (`too_soon`). It answers `{id, session, delivered, cap}`. `delivered` is how many clients show it now, and 0 is not a loss. A page is the answer for anything longer.

## Frames (`aterm.daemon.v1`)

* **`send_note {id, token, text}`** from a seat answers **`noted {note_id, session, delivered}`**. The token names the seat, as `notify` does.
* **`notes {notes: [{id, session, role, identity, text, at}]}`** is the whole set, **newest first**, `at` RFC3339 UTC. It is replayed on `subscribe` to `sessions` after `page_dismissals`, and broadcast to every `sessions` subscriber when the set changes.
* **`note_dismiss {id, note_id}`** removes one note and answers `notes`. It is judged as typing is: a locked brokered device gets `passkey_required`, and a process inside a seat gets `session_descendant`, so a seat cannot clear another seat's note. A note already gone is not an error.

A dismissed note is deleted, with no restore. The set keeps its newest 64.

## Push

* **Web Push** - `pushPayload{kind: "note", session, role, identity, title: "<identity> sent a note", body: <text>, tag: "treehouse-note-<id>"}`. A body that would overflow one record (a `<` is six bytes once JSON escapes it) is shortened by `fitPush` to fit 3600 bytes.
* **Android** - the broker event `treehouse.reg.event.v1` with `kind: "note"` and a body of up to 1024, then FCM. A broker whose ready lacks `note-event` gets a `notify` with the body cut to 140 (`noteForBroker`), so the phone still rings and the tap opens the app. A phone with the app on screen shows nothing, since the stack already does.

## One set per daemon, and its peers

A note is an entry of the `notes` [replica set](replica.md), key the note id. Every linked daemon holds a copy, so a client attached to any host reads the note and dismisses it, with the host that took it stopped. A dismissal is a tombstone, so a peer that was away drops the note when its link returns. Only the daemon that took `send_note` sends the push, so a copy raises no second one. The cap of 64 holds across the union, each replica dismissing the oldest. Peers reconcile on link-up, so a note a seat sent while a link was down reaches the peer then.

## On disk

`replica-notes.json` sits beside `page-dismissals.json` in the daemon's state directory ([format](replica.md#on-disk)). A daemon that has only the older `notes.json` (`{format: "aterm.notes.v1", notes}`) takes its notes into the set once, and leaves that file as it was. A file in another format starts empty and is logged.

## The client

The notification area is one stack of mixed items **under the text entry**, newest first, each dismissible (`NoticeStack.svelte`, ordered by `notice-stack.ts`). Pages and notes are the first two kinds, and a new kind is one more member of `StackItem`. Nothing sits above the text entry, so the new-page card and the opened-page card moved into the stack too.

* **Where.** One stack, always atop the view and never in or below a text entry (COI-5263, reversing COI-5213's "under the entry"). On a seat above phone width it fills the seat header's band, between the vines and clear of the right rail, scrolls inside it, and moves nothing below. The pages card is one row there. Elsewhere (the overview, settings, a host, a phone) it heads the main column in the flow. The soft keyboard folds it (`app.keyboardUp`) so the seat keeps its output.
* **A note** shows its whole text with its line breaks, wrapped, never cut, with who left it (identity, then role as the roster names it) and when. Dismiss sends `note_dismiss` and the `notes` answer takes it off, on every device. A refusal (a locked device) is said in the stack in the lock's own words, and the note stays. Focus moves to the next Dismiss.
* **The attached host's set, which holds its peers' notes too** ([replica sets](replica.md), COI-5810). `app.notes` is keyed by host, and the stack shows the attached host's. A daemon without the `notes` feature drops its set.
* **Web Push.** The worker shows `kind: "note"` with the whole text as the body and `requireInteraction`, so it stays until tapped. A focused window gets it silent and closed, since the stack has it. The tap carries no seat: it focuses the window, or opens the app at its start.
* **The Android app.** `parseTap` reads a `note` tap as a machine tap (`session` null), so it opens that machine and no seat, as `reachable` does. The Kotlin side is another seat's.
* **Ordering across clocks.** A note's time is the daemon's, an opened page's is this device's. They are compared as they stand.
