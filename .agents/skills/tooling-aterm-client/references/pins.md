# Pins held by the daemon

Pinned seats used to live in each client's own storage (`aterm.pins.v1`, COI-3346), so a pin set on the phone never reached the desktop. Since COI-3917 the daemon holds them, and every client attached to it reads and writes one set.

**Welcome feature `pins`.** A client that sees it uses the frames below instead of its local storage. A client of an older daemon keeps its local pins.

## Frames (`aterm.daemon.v1`)

* **`pins {pins: {pinned, unpinned}}`** is the whole set: seat names a person pinned, and seat names a person unpinned against their role's `pinned_by_default`. It is replayed on `subscribe` to `sessions`, right after the `sessions` frame, and broadcast to every `sessions` subscriber whenever the set changes.
* **`pin {id, session, pinned}`** flips one seat to `pinned: true` or `false`, and answers with the new `pins`. It is one seat at a time, so two devices changing different seats never overwrite each other.
* **`pins_merge {id, pins}`** moves a device's local `aterm.pins.v1` over once, and answers `pins`. A seat the daemon already has a choice for keeps it, and the device's choice fills in the rest. The client then stops reading its local copy for that daemon.
* **Who may write.** Both writes are judged as typing is: a locked brokered device gets `passkey_required`, and a process inside a seat gets `session_descendant`. Reading needs no unlock. Jev chose this gate over leaving pins ungated at low confidence (0.46 against 0.36 and 0.18), and loosening it later is a one-line change.

## A seat changes the pins (COI-6524)

Kai's ask lifted the `session_descendant` refusal for one path. Feature `seat-pins`, three MCP tools in the treehouse server, no `treectl` verb:

* **`list_seat_pins`** reads the set. **`pin_seat`** and **`unpin_seat`** take `session`, a seat name from `list_agents`. On the wire they are `seat_pins` and `seat_pin {session, pinned}` with the seat's token, and each answers with the new `pins` frame, which the daemon also broadcasts, so Kai's client shows the change at once.
* **Coordinator only.** The sender's role must be marked `pinned_by_default` in the roster, the rule `notify_kai` uses, and any other seat gets `not_coordinator`. An unreadable roster refuses with `roster_unavailable`. Jev chose this (0.61 yes).
* **Each change is kept.** A `seat_pin` leaves a quiet notice on her Notifications page, `<identity> pinned <seat>.`, and never pushes. Jev chose keeping it (0.83 yes). A read leaves none.
* **The person's own writes are unchanged.** `pin` and `pins_merge` still refuse a process inside a seat.

## A canonical seat per role (COI-6524)

Seat names change on every relaunch, so a pin by name goes stale. A host names the roles whose one canonical seat it keeps pinned, with `treectl daemon --canonical-pin-roles prod-director` or `ATERM_DAEMON_CANONICAL_PIN_ROLES` (a comma list). Each host decides for itself, so one on ser8 only, or one on ser8 and one on kai-server, is set per host and not in code. With no role named, the daemon does nothing here.

* **Exactly one live seat of each named role is pinned**, and every other live seat of it is unpinned.
* **The canonical seat** is the one of the role pinned last by name, else the newest. A new seat takes the pin when none of its role is live, and pinning another seat of the role, by a person or by `pin_seat`, moves it.
* **It runs** on each seat start and end, after the daemon adopts seats on a restart, and after every pin change. An ended seat's name is dropped from both lists.
* **Unpinning the canonical seat does not stick** while it is the only live seat of its role, since one is always pinned. Pin another seat instead.

## One pin budget across hosts (COI-6559)

Each host's canonical seat is a pin Kai sees, so three hosts showed three. The budget is **one pinned seat while she types at the anchor host, else one per other host**. Config names the anchor, never code: `treectl daemon --pin-anchor` or `ATERM_DAEMON_PIN_ANCHOR=1` on the host she sits at. The anchor and every host that keeps a pin also name their roles with `--canonical-pin-roles`.

* **Present** is a person's typing or focus at the anchor, from a client that is not over the tailnet and not a process inside a seat, within the last five minutes. One burst is judged once every two seconds, since the judgement walks the process table.
* **The anchor holds** its canonical pin while she is present and none when she is away, so the unpinned canonical seat stays listed.
* **Every other host holds** its canonical pin unless a linked anchor says she is present. The anchor sends `mesh_pin_presence` with a lease every 15 seconds while she is present and a lease-less one when she leaves, to each link that lists feature `pin-budget`. A lease lasts 45 seconds, so an anchor that sleeps or loses its link gives the pins back with no word.
* **It switches on its own**, at once when she arrives or leaves and on each tick, with no seat acting. A host with no canonical roles, or a mesh with no anchor, behaves as before.

**A `list` reply marks each seat `pinned`**, the pin this daemon holds (its set, else its role's default). A client attached to one machine lists the other machines' seats from `list`, and reads that mark, because only the attached daemon's own `pins` frame reaches it. An older daemon sends none, and the client falls back to the role's default.

## The client

`togglePinned` shows the flip at once and sends `pin`, and the daemon's `pins` answer replaces it on every client. A refused write puts back the daemon's last set and says why. On a daemon's first `pins` the client sends its local set as `pins_merge`, once, and notes that daemon in `aterm.pins-merged.v1`. A host without the feature keeps `aterm.pins.v1`. Journey: `shared-pins`, two clients on one mock daemon.

## On disk

`pins.json` sits beside `host.json` in the daemon's state directory (`~/.local/state/aterm`), as `{format: "aterm.pins.v1", pinned, unpinned}`, at 0600, written to a temp file and renamed. A missing file is an empty set. A file in another format starts empty and is logged. Each list keeps its newest 512 names. A seat name is retired for a day after its seat ends, so a pin on a long-gone name is inert.

## The sidebar fold (COI-5263)

The sidebar lists, per machine, the seats a person pinned and the seat on screen. Every other seat waits behind one row, `N more`, that opens and shuts that machine's accordion. Closed is the rest state, and an open machine is remembered per device in `aterm.seat-folds.v1` (`lib/seat-fold.ts`, `SeatFold.svelte`).

* **A director is a role the roster marks `pinned_by_default`**, the same attribute the daemon reads for a director's notify. No role name is in the client. This machine's seats use `pinnedNow`. Another machine's seats use their role's default alone, since only the attached daemon's own pins reach the client.
* **A waiting seat stays counted.** The row says `N waiting` and wears the amber outline of a waiting seat while it is shut, so shutting it hides no ask.
* **Not folded.** The overview, which folds whole machines itself, the phone's chip row of seats, and failed launches.
