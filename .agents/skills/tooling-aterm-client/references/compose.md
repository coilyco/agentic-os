# Compose

A `compose` frame is one composer send, taken in one step (COI-4411). It replaces the client's timed `input` frames (the paste, then Enter 300ms later), which stranded the words unsent when a phone suspended or its link redialed in between. Feature `compose`.

* **Request** - `session`, `body`, `send_id` (8 to 64 of `A-Za-z0-9_-`, chosen by the client for this send) and optional `paths`, images or [files](file-upload.md) already uploaded to that seat. A path from anywhere else is refused, since it is typed on the client's word.
* **Receipt** - `composed` echoes `id` and `send_id`, with the send's `message` state: `queued`, `held` behind a card, `delivered` or `failed`. `message.id` is the `send_id`. Nothing waits for delivery, so the receipt means the daemon holds it.
* **Settled** - a send not final at the receipt owes that connection one `compose_state` frame when it is. No `message` event and no inbox entry, since it is not peer traffic.
* **Retry** - the same `send_id` and the same content answers `composed` with `duplicate: true` and the current state, and types nothing. Other content under the id is refused. This is how a redialed client asks where its send stands.
* **Typing** - the daemon owns it as it does `treehouse send`: paste, beat, Enter, each path pasted alone first. The text is unstamped, and the seat's `Kai is typing` hold does not apply, because the send is Kai's own typing. A card holds it, and so do an unsent draft (COI-4618) and a box in shell mode.
* **Guard** - the same as `input`: a process inside a session is refused, a remote device needs its unlock. It needs no `attach`, so a retry may arrive before the redial reattaches.
* **Restart** - an unsent compose rides the mail file like any queued message. The ids of settled ones are kept in it for an hour, so a retry after a restart is still recognised, and each send's [time](message-text.md#composer-sends) stays with it.
* **Seam** - `compose` and the id index are in `aterm/daemon_compose.go`, delivery in `typeSend`, and `sendHold` skips the typing hold for `pendingSend.human`.
* **Client** - the composer sends one `compose` when the welcome lists it (COI-4414). No `composed` receipt before the link died is Not confirmed, and Retry repeats the `send_id`. The share sheet and an older host keep `input`.
