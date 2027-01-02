# Resume after a usage limit

A seat stopped on its plan's usage limit carries `limit` on its session (`until`, `over`, `card`). Once the reset has passed, the client offers **Resume** in the seat's More menu: one tap sends `continue` through the [compose](compose.md) frame, so a draft in progress and a held screen hold it as they hold any message (COI-4042).

* **Switch** - `auto_resume` takes `session` and `auto_resume: true|false` and answers the same frame. It is off for every seat, per seat, and kept in the seat's mail file (`aterm/mail.go`), so a daemon restart restores it with the seat. A file written before the fields existed restores it off. Sessions report it as `auto_resume`. The `auto-resume` welcome feature says the daemon answers it.
* **Guard** - the same typing guard as `compose`: a process inside a session is refused, a remote device needs its unlock.
* **Firing** - the daemon's blocked watcher sends `continue` through the seat's own queue when the limit is over, no usage-limit menu is still on screen, and the reset is readable. The limit's `until` names the event, so it fires at most once per event and a later limit fires again. The mark (`resumed_for`) is kept beside the switch and written before the send, so a restart does not resume the same event twice.
* **Switch-on** - a limit already over when the switch goes on is not a flip, so it stays the tap's. Switching off clears the mark.
* **Seam** - `resumeDue` is the pure rule and `autoResume` the send, in `aterm/auto_resume.go`. The client half is `ResumeSeat.svelte`.
