# Dispatch acknowledgement and the orphan sweep (COI-5985)

A handoff that stalls with nothing noticing costs days, so a dispatch carries a clock. It is `treehouse send --ack 5m` (or `--dispatch`, which is `--ack 5m`), the `send_message` fields `ack` and `dispatch`, and daemon feature `ack`.

* **What clears it.** Any message from the target back to the sender, on this host or over the mesh. A reply such as "taking it" is the acknowledgement, so no new verb exists.
* **What happens at the deadline.** The sender gets one daemon-stamped line, `message <id> to <target> was not acknowledged within <ack> (<state>)`, where the state is the message's own, such as `held: prompt card up`. A sender that has ended leaves the line to the first live `prod-director` seat by name, ending `and its sender <name> has ended`.
* **Held back by design.** The clock lives in daemon memory, so a restart forgets open ones. A target addressed by role or identity on another host is matched by that name. `--ack` reaches 24 hours at most.
* **Test.** `ack_test.go` holds a seat at a prompt card, sends with a 1s ack, and reads the notice in the sender. A reply clears it, and an ended sender reaches a director.

## The sweep

`treehouse sweep --records <file|->` reads open tracker records as `[{"id","title","state","url","texts":[...]}]`, texts oldest first, and lists the In Progress or In Review ones whose owner seat is gone. The owner is the first seat named in the record's newest text that names one, written as `role-identity` or as `role Identity`. A name counts as a seat when this host's ledger holds it (30 days) or it reads as a role slug, adjective and animal, and it is gone when no live session on any linked host answers to it. A seat this host's ledger never held is listed as unverified with the hosts checked, since a host that is down could still run it, and never as gone. `--post <target>` sends the list, and `--json` prints it.

* **Feed every comment, oldest first.** The newest seat-naming text decides the owner, so the feed carries each record's whole comment list sorted by `createdAt`, as a first-four read names a stale owner.
* **The feed is the caller's.** The daemon holds no tracker key, so a director seat reads the records from the tracker and pipes them in. A daily run is that seat's own timer: `treehouse timer add 24h "read the open records, pipe them to treehouse sweep --post <director>"`, re-armed each day.
* **Not covered.** A name written some other way is not found.
