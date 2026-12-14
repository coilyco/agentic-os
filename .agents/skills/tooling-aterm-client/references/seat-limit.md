# Seat limit

A host can cap how many seats it runs at once (COI-4110). More seats than a host can carry cost memory, disk and usage limits, and they fail together when the host does.

## Setting it

`ATERM_SEAT_LIMIT` in the daemon's environment or in `daemon.env` sets it, and `treehouse daemon --seat-limit` takes the same number. It is operator-local: unset, or 0, means no limit, and no number ships in the code. A change takes effect when the daemon restarts.

## What it does

* **The daemon refuses at the limit.** A seat `spawn`, a `launch` and a `reopen` all refuse with exit code 9 and a message naming the limit and the live count. The check and the start hold one lock, so two launches at once cannot both slip under it.
* **It never makes room.** No seat is ended to let another in. Closing a seat is how the next launch gets through.
* **The launcher checks first.** `treehouse <role>` and `treehouse resume` ask the daemon before a window opens, so they exit 9 rather than opening a window that only shows the refusal. No daemon answering means no limit to hold.
* **Seats count, terminals do not.** Headless seats count. The plain terminals beside seats live in their own map and never count.
* **A peer's launch reports back.** `treehouse send --launch` from a director gets the refusal as its own error.

## Where it shows

* `treehouse doctor` prints a `seats` line: `2 of 8`, or a warning at the limit, or `3 live, no limit set`.
* The `welcome` frame and the `list` reply carry `seat_limit`, absent with no limit.
* The client's host row reads `2 of 2 running` when the host has a limit, and the count alone when it has none.

## Role list

`ATERM_SEAT_ROLES`, or `treehouse daemon --seat-roles`, names the only roles a host runs
seats of, comma-separated (COI-4764). Unset means any role, and no role ships in the code.

* **Every seat start refuses an unlisted role** with exit code 3 and a message naming the list.
* **A send with no host skips this one** for a role it does not run. A peer's refusal moves on.
* **The web client's own host pick does not read the list yet,** so it can pick a host that refuses.
* **It is a launch filter, not a security boundary.** A seat on the host can edit `daemon.env`.
