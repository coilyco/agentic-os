# Program status: a seat's program says what it is doing (OSC 7501)

The daemon reads OSC 7501, the Program Status Protocol v0.4 (https://www.superlogical.com/rex/docs/build/program-status), from each seat's output (COI-6290). A harness that reports no longer has its state guessed from the screen. The welcome feature is `program-status`.

## What the daemon does

* **Answers the probe.** `ESC ] 7501 ; ? ST` is answered on the seat's input with `ESC ] 7501 ; ? : states=idle,working,done,blocked,error : kinds=permission,question,auth ST` (no spaces on the wire). Claude Code sends no report until it is answered. A probe in a holder's replay after a daemon restart is not answered, since its program asked long ago.
* **Keeps records per id.** A report replaces its record whole. `clear` removes the id and everything under `id/`, or every record with no id. At most 256 records, the least recently updated goes first. They live in daemon memory, and a holder's replay rebuilds them after a restart.
* **Discards a whole report** that is over 4096 bytes, holds a malformed id, an unknown `state`, base64 that does not decode, invalid UTF-8 or a control character in `msg` or `title`. A malformed pair is skipped and the rest is read. Unknown keys are ignored.
* **Never writes `msg` or `title` to the log**, and strips invisible formatting (direction overrides) before a client sees them.

## What a client sees

* `reported` on a session view and on `status`: `state`, `kind`, `app`, `title`, `msg`, `progress`, `at`. It is the record that speaks for the seat: a blocked one anywhere, else the root. Absent until the program reports.
* **`state` reads it.** blocked is `prompt`, working is `busy`, idle, done and error are `idle`. A screen that already holds the seat for a person stays `prompt`. A seat that never reports keeps the screen's reading, so goose and opencode are unchanged.
* **A working record is bounded by the output clock.** The protocol has no heartbeat, and a working harness repaints, so a minute of silence gives the state back to the screen. A blocked record waits as long as the person does.

## Not done

* A full reset (`RIS`) does not clear records. The program reports again on its next change.
* A terminal (login shell) is neither answered nor read. A harness that never emits 7501 gets nothing from this and keeps screen inference.
* `done` and `error` have no state of their own in the roster yet. They read `idle` and show in `reported`.
