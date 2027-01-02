# Message text

A `message` event is one state change of a peer message, and it carries the body as `text` (COI-3418).

* **Who gets it** - only a subscriber the typing guard would let type: a local client outside every session, or a remote device after its unlock. A session's own process and a locked device get the event with no `text` field, because a body can hold private working context. The check runs per event, so a device that unlocks mid-connection gets the next one.
* **How much** - the first 32 KiB, cut at a rune. `text_cut` is true when more was sent. A send can reach 256 KiB, and the event repeats on every state change, so the whole body could stall a phone's socket and drop it from the roster.
* **What never carries it** - the sender's `sent` reply, the inbox receipt, and `sessions`. A client opened after the send sees no earlier text, since there is no replay on connect.
* **No text, no reason** - an old daemon, a refused client and a body-less event look the same, so the client says only that the host did not send the text.
* **Seam** - `broadcastMessage` in `aterm/daemon.go` builds the per-client frame, and `bodyHead` in `aterm/send_limit.go` owns the cut.
* **One process read** - the typing check walks the process table, and a state change fires on the delivery path under the PTY write lock. `descender` reads the table once per event for all subscribers, so do not call `typingRefusal` per subscriber there.

## Send time and age

A message can wait hours behind a card, and read as current when it lands (COI-4919). So every stamp says when it was sent and how old it is:

```
[from game-dev Resolute Whale@ser8, sent 15:35Z, 4h40m ago, late] the build is green
```

* **When it is written** - as the line is typed, not when it was sent. A held message is redated at each try, and `read_messages` dates it as of the read.
* **`late`** - more than 5 minutes old, `lateAfter` in `aterm/age.go`. Recheck what the message says before acting on it.
* **Form** - UTC to the minute, with the date only when it was sent on another day. Age is `<1m`, `12m`, `4h40m` or `1d4h`.
* **Whose clock** - the receiving daemon's. Across hosts it is the arrival, since a sending daemon does not queue. A timer counts from when it was due, feedback from when the report was kept.
* **Fields** - `sent_at` (RFC3339) on `message` and `sent` frames and on inbox entries. A [transcript](transcript.md) `peer` item carries `sent_at` and `late`, read off the stamp.
* **Not covered** - Claude's own cross-session messages never pass through the daemon.

## Composer sends

Kai's composer sends stay unstamped, since that is how a seat knows they are hers, so the seat never sees their age. The client does: her [transcript](transcript.md) `prompt` rows carry the same `sent_at` and `late` (COI-4922).

* **Kept** - the daemon records each send as it types it, the newest 200 a seat, over a restart. Only a hash of the words is kept.
* **Match** - a row with the same words, image markers aside, recorded within 30 minutes of the typing. It takes the newest such send and keeps it.
* **`late`** - typed more than 5 minutes after it was sent. `sent_at` is when the daemon took it, not when the app's button was pressed.
* **Absent** - means unknown: words typed into a terminal, an `input` send from an older client or the share sheet, or a row that matched nothing.
* **Limit** - the same words typed by hand soon after a send, read before its row was, would borrow its time.

## Paste and ready

**A bracketed-paste program gets one paste, then Enter 300ms later**. codex and goose turn it on at their prompt, so **ready means paste is on**. claude and opencode drop a paste before it, so **ready means `Try "`, `Ask anything` or claude's drawn box**, else 20s on (claude: from paste on). **`delivered` means opencode took Enter and claude's transcript shows the message**. Unseen 90s is `failed`, and a mid-turn seat that took no Enter is [parked](parked.md).
