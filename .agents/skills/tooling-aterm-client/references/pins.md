# Pins held by the daemon

Pinned seats used to live in each client's own storage (`aterm.pins.v1`, COI-3346), so a pin set on the phone never reached the desktop. Since COI-3917 the daemon holds them, and every client attached to it reads and writes one set.

**Welcome feature `pins`.** A client that sees it uses the frames below instead of its local storage. A client of an older daemon keeps its local pins.

## Frames (`aterm.daemon.v1`)

* **`pins {pins: {pinned, unpinned}}`** is the whole set: seat names a person pinned, and seat names a person unpinned against their role's `pinned_by_default`. It is replayed on `subscribe` to `sessions`, right after the `sessions` frame, and broadcast to every `sessions` subscriber whenever the set changes.
* **`pin {id, session, pinned}`** flips one seat to `pinned: true` or `false`, and answers with the new `pins`. It is one seat at a time, so two devices changing different seats never overwrite each other.
* **`pins_merge {id, pins}`** moves a device's local `aterm.pins.v1` over once, and answers `pins`. A seat the daemon already has a choice for keeps it, and the device's choice fills in the rest. The client then stops reading its local copy for that daemon.
* **Who may write.** Both writes are judged as typing is: a locked brokered device gets `passkey_required`, and a process inside a seat gets `session_descendant`. Reading needs no unlock. Jev chose this gate over leaving pins ungated at low confidence (0.46 against 0.36 and 0.18), and loosening it later is a one-line change.

## The client

`togglePinned` shows the flip at once and sends `pin`, and the daemon's `pins` answer replaces it on every client. A refused write puts back the daemon's last set and says why. On a daemon's first `pins` the client sends its local set as `pins_merge`, once, and notes that daemon in `aterm.pins-merged.v1`. A host without the feature keeps `aterm.pins.v1`. Journey: `shared-pins`, two clients on one mock daemon.

## On disk

`pins.json` sits beside `host.json` in the daemon's state directory (`~/.local/state/aterm`), as `{format: "aterm.pins.v1", pinned, unpinned}`, at 0600, written to a temp file and renamed. A missing file is an empty set. A file in another format starts empty and is logged. Each list keeps its newest 512 names. A seat name is retired for a day after its seat ends, so a pin on a long-gone name is inert.
