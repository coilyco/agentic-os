# Dead seats, Reopen, and the window a close ends

A seat ended by `treectl close` left its kitty window open, and a seat whose holder died stayed "running when last seen" in `treectl resume --list` with no way back from Treehouse (COI-3799).

## The window closes on a close

* **`exit` and `exited` carry `ended_by`.** `close` for `treectl close`, `close self` and a terminal's close, `reload` for a reload, `lost` for a holder that went without an exit frame. Absent means the harness exited on its own.
* **A window holds only a failure.** The `_session` stage in the kitty window used to hold any non-zero exit on "Press Enter to close". A forced close ends a harness at SIGTERM's 143, or 1 when it traps TERM, as often as at 0, so whether the window went away depended on the exit code. Now `close` and `reload` end the stage whatever the code, and kitty's window goes with it. A crash or a lost holder still holds, so its last screen is readable.
* **Not retroactive.** A window opened by an older `treehouse` runs that binary until it ends, so it still holds. Windows opened after the upgrade close.

## A dead seat is found and marked

* **While the daemon watches.** A holder connection that drops with no exit frame, or a child gone for a second with none, ends the session as `lost`. Its ledger record gets `ended` and `lost: true`.
* **After it was not watching.** On start, after adopting every holder that answers, and every 30 seconds after, the daemon marks dead each record with no `ended` whose name and start time it does not hold. That is a reboot, a holder killed while no daemon ran, or the old "running when last seen" records. A holder that answered but failed adoption stops the sweep, since its seat may still run.
* **`treectl resume --list`** shows such a record as `dead, holder gone, found <time>`.

## The daemon still lists them

* **The `dead` list.** `list`, `subscribe` to `sessions`, and every roster push carry `dead` beside `sessions`: `name`, `ref`, `role`, `identity`, `seat`, `started`, `ended`. Newest first, at most 12, started in the last 7 days, and only seats whose conversation the harness can resume. Absent means none.
* **Leaving the list.** A reopen through the daemon stamps the record `reopened` and keeps it beside the new one. A later launch of the same conversation, such as `treectl resume`, counts as reopened too. A live seat with the same `name@ref` is never listed.
* **Dismissing.** `dismiss` with `target` as `name` or `name@ref` stamps the record `dismissed` and answers `dismissed {session}`, behind the `dismiss` feature and a typing connection like `reopen` (COI-4018). The seat stays off the list across a daemon restart. Its record stays, so `treectl resume` still resumes it and `--list` still shows it. A seat not on the list is an error.
* **The client shows no list** (COI-4473): Kai never used it. The client still parses `dead`, and Reopen stays on the note after a close. `treectl resume` brings a dead seat back.

## Auto-reopen

* **Which.** At start, after adopting holders and the dead sweep, each record marked `lost` in the last 10 minutes (`ATERM_AUTO_REOPEN_WINDOW`) and neither `reopened` nor `dismissed`. A close or reload writes an exit code and no `lost`, so a seat closed on purpose stays gone (COI-6291).
* **How.** The `reopen` path: headless, same role and identity, `--resume`. At most 3 a minute (`ATERM_AUTO_REOPEN_PER_MINUTE`). A failed reopen is logged, left on the dead list, and not retried until the next start. A reopened seat starts a fresh turn.
* **Off.** `ATERM_AUTO_REOPEN=0` in `daemon.env`.

## A restart keeps uncommitted work

A host restart takes every seat's shadow under `/tmp` with it. Commits survive in the canonical object store, and edits used to have no second copy (COI-4261).

* **Snapshots.** While any seat runs, the daemon has `aos _native-shadow --snapshot` run every 5 minutes (`ATERM_SNAPSHOT_EVERY`, `0` off). A dirty checkout in a live shadow becomes a commit under `refs/aos/wip/<session>-<pid>/<owner>/<repo>` in the canonical repository. The worktree, index and branch are left alone. A clean checkout drops its ref, and a dead session's snapshot lasts 30 days.
* **The record.** What each checkout held is `recovery/<session>-<pid>.json` in the native state root, which a restart keeps.
* **A clone inside the shadow** keeps its objects there, so a ref alone would die with it. The pass writes `recovery/<session>-<pid>/<owner>/<repo>/<hash>.bundle` in the state root: local branches with commits origin lacks, every stash, a detached head, and the snapshot of uncommitted work (COI-4267). It is rewritten when its contents change, removed once the clone holds nothing of its own, and expires with its record.
* **What a clone's bundle leans on.** It leaves out history origin's tracking refs hold, so a restore clones origin first, with any password or token stripped from the URL. With no origin outside the shadow the bundle is the clone's whole history. A commit that was only on a remote branch since deleted from origin has to be fetched by hash.
* **Unprotected clones are named.** A pass that cannot save one, such as a clone with no commit yet or a shallow one with no outside origin, makes the resume report say `UNPROTECTED`, or name the earlier bundle that still holds some of it.
* **Not captured.** Anything after the last pass, files git ignores, untracked files over 20 MiB, LFS objects held only in a clone, the scratchpad, and anything outside a checkout. The loss is bounded, not zero.
* **Why snapshots, not shadows off `/tmp`.** Session paths stay short, which the codex socket needs, and nothing that reads a shadow path moves.

## A resumed seat is told first

* **When.** A launch resuming a conversation whose last run ended unasked: a lost holder, a record never closed, or an end from 5 minutes before the host's boot on.
* **What.** One daemon line, queued before the seat is reachable, so it is the seat's first input. It names the restart, says background jobs and wakeups are dead, and carries `aos _native-shadow --recovery <old> --successor <new>`: whether the old shadow survives, each checkout with uncommitted or unpushed work, and the commands that restore it. Nothing is restored unasked.
* **Jobs.** For claude, the lost session's background commands, monitors and agents with no ending, by the description given at launch and never the command. A host going down records running jobs as `killed` before the boot, so from that window on (a minute before a lost holder was found) only a completion ends one. Other harnesses get no list.

## A daemon restart keeps messages

Seats outlive a daemon restart in their holders, and their queues and inboxes did not (COI-4266).

* **On disk.** `<holder socket>.mail` beside each `.sock`, mode 0600 since it holds message bodies. It is rewritten before a sender hears `queued`, on every delivery step and on every inbox read, and removed when the session ends. `launching.mail` keeps messages waiting for a seat still opening. Feedback hand-offs are left out, since the report on disk re-sends itself.
* **Restore.** After adoption each seat gets its inbox and queue back, and its activity line with the original `activity_at` (COI-6514, [seat-state.md](seat-state.md)), and each restored message owes its sender a receipt, since the sender's connection died with the old daemon. A parked message is watched again.
* **Cut mid-typing.** A message the daemon was writing as it stopped is never typed again. Its sender's receipt says `failed` and to read the seat's screen before resending.
* **Not kept.** A host restart ends the holders, so their mail is dropped and the daemon log counts what was undelivered. A pending question ends with its seat, and a daemon restart keeps it ([choices.md](choices.md)).
* **The guard.** `just aterm-restart-guard` holds on a Kai draft, and on a daemon without the `durable-mail` feature on any seat with queued messages. A seat at a prompt prints with its age and does not hold, since the restart keeps its question (COI-3615). `treectl agents` and the guard name who sent what is queued (`pending_from`), so whoever must resend can be told. It cannot see a seat mid-merge. The first restart onto a build with this feature is still the old daemon's, so what its memory holds is still lost there.
