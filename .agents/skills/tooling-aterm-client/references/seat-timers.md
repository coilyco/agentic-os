# Seat timers

A timer a harness holds itself dies with its process, so a reload, a relaunch or a crash drops it without a word. `treehouse timer` puts it in the daemon instead (COI-4886). Use it for anything time-bound that a ship or another seat depends on.

## The verb

* `treehouse timer add <when> <prompt...>` arms one on your own seat. A prompt of `-` reads stdin.
* `treehouse timer list` shows every pending timer on this host, `--json` for machines.
* `treehouse timer cancel <id>` drops one.

`<when>` is a delay (`15m`, `1h30m`), a UTC time of day (`17:31Z`) or a full time (`2026-12-14T17:31:00Z`). A time of day that passed in the last 12 hours is refused, since reading it as tomorrow would miss a window by a day. Older than that, it means tomorrow.

The session token arms a timer, so a seat arms only its own. A seat cancels its own, and the operator or a role that may `drop` a message cancels any. A seat holds at most 50, each prompt at most 4 KiB, due within 30 days.

`treehouse agents` shows each seat's count and next due time, so read it before a reload. `agents --json` and the daemon's `list` carry each timer's `id`, `due` and first line.

## In the client

The seat sidebar's More menu lists the seat's pending timers, soonest first, with how far off each is, its clock time and its first line (COI-4970). Cancel asks once, then sends `timer_cancel`, behind the same unlock as typing on a brokered device. A read-only connection lists them with no Cancel. A host without the `seat-timers` feature shows no section.

## What the seat reads

The daemon types it like any message, so it waits behind a card or an unsent draft:

```
[from treehouse timer-1a2b3c4d, sent 17:31Z, <1m ago] Your own timer, armed 2026-12-14T12:00:00Z, due 2026-12-14T17:31:00Z.
merge eco-ops#165 if CI is green
```

It is your own note coming back, not Kai and not a peer. Its [age](message-text.md#send-time-and-age) counts from when it was due. More than a minute late, the body says so too, so check the window has not passed before acting.

## What it survives

* **Reload, reopen, relaunch** - the timer follows the harness conversation. Claude names one at launch. A harness that names none is matched by role, identity and harness.
* **Daemon restart** - timers are in `timers.json` beside the ledger, written before `add` answers. An unreadable file is kept as `timers.json.unreadable`.
* **Host sleep** - due times are wall-clock, checked each second, so a missed one fires on the first tick after wake.
* **A failed or cut-off delivery** - a timer is forgotten only once delivered, so it is sent again after 30 seconds. A prompt can arrive twice, so make the step safe to repeat.

`treehouse drop` on the seat cancels a queued timer with its other messages. `treehouse close` leaves an armed one for the conversation, so a reopen takes it, and its reply names each one left with `treehouse timer cancel <id>` (COI-5370). A closed seat's timer with no seat shows `no live seat` in `treehouse timer list`. A pending timer keeps an idle daemon running.

## When it is missed

A timer 5 minutes past due and not delivered sends Kai one notification, naming the seat and the due time and none of the prompt (COI-4360). One no seat takes is dropped 7 days past due, with a line in the daemon log.

**Nothing fires while the host is asleep or the daemon is down**, and the notification goes out on wake. A step that cannot wait for wake belongs on a host that does not sleep.
