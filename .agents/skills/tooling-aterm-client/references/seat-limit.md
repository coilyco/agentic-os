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
* **A send with no host skips a host** whose list leaves the role out, this one and a linked one, since the `welcome` and the mesh list carry `seat_roles` (COI-6103). A peer that does not say refuses by itself, and the send moves on.
* **The web client's own host pick does not read the list yet,** so it can pick a host that refuses.
* **It is a launch filter, not a security boundary.** A seat on the host can edit `daemon.env`.

## Kept seats

`ATERM_KEEP_SEATS`, or `treehouse daemon --keep-seats`, names the roles a host keeps one live
seat of, comma-separated (COI-5052). Unset keeps none, and no role ships in the code.

* **A kept role with no live seat gets a headless one** in the default harness. Closing it
  opens another. To stop, take the role off the list and restart the daemon.
* **A seat on the same machine counts,** asked of a [linked daemon](mesh.md#one-machine-one-host).
  Two daemons that both keep a role can each start one, so list it on one of them.
* **It backs off.** A failed launch, or a seat ending within 10 minutes, waits 30 seconds and
  doubles to 30 minutes. A longer life resets the wait.
* **It waits a minute** after the daemon starts, and after a neighbor's seat goes missing.
* **The role list and the seat limit still hold,** and a reload or a send already opening the
  role is left to finish.
* **A daemon that keeps seats never idle-exits.** It is not a service: something else still has
  to start the daemon at boot.

`treehouse host keep` prints each kept role with its seat, or why it has none.

## Subagent cap

Every seat the daemon starts carries `CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS` (COI-6304). Claude
Code 2.1.349 raised its default from 20 to 64, and seats share one memory boundary (COI-5932).

* **The cap is one per 8 GiB of memory, from 2 to 8.** Memory is the smaller of the host's
  and every cgroup `memory.max` above the daemon, so a 3 GiB pod gets 2 and a 60 GB host gets 7.
* **`ATERM_SUBAGENT_CAP` sets a number for a host** in the daemon's environment or `daemon.env`.
* **A launcher's own value wins,** and an unreadable memory size gives 2.
* **A seat launched before the daemon upgraded keeps its old value.** Check with
  `printenv CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS` in a seat launched after the restart.

## Session size mark

A seat whose session root (shadow, temp and scratch) passes the mark is told, and so is a
director, on a linked host when this one has none (COI-4808). **Nothing is deleted or blocked.**

`ATERM_SESSION_WARN_GB` in the daemon's environment or in `daemon.env`, or `treehouse daemon
--session-warn-gb`, sets it in GiB. Unset is 5, and 0 never warns. It is the daemon's setting
because a seat's environment is its launcher's.

* **The measuring** is the [build trim helper's](../../../../docs/native-agent-workspaces.md#live-build-targets),
  every five minutes: allocated blocks, links not followed, a hardlinked file once.
* **The warning** names up to three directories that hold the size.
* **Once per crossing.** It repeats only after the root falls under the mark and passes it again.
* **Not covered:** a seat outside treehouse, and files a harness keeps outside the session root.
* **After an upgrade,** the daemon must restart, and only seats launched since then report.
