# Launching another role from a seat

A seat running unattended opens a seat of its own role freely. It opens another role only when it is a `prod-director`, or when the latest input it took was Kai's own (COI-1123, COI-6487). A seat a person sits at is never refused.

* **Kai's own input** - a person's submitted line at a client, a composer send, and the owner's page reply (`[from the owner, on page ...]`). A stamped peer message, a timer, the daemon's notices and an auto-resume never count, and the latest input wins, so one peer message after Kai's line ends the turn's standing.
* **How the daemon knows** - it types every input into a seat itself and stamps all but a person's keys, so `ptySession.turnDirect` is set at the moment of typing. A `direct` pending send is built only by the composer and by the daemon's own owner-reply path, never from a token.
* **Where it decides** - `send --new` and a `--launch` that would open a seat (including one relayed to a linked host) refuse with exit 10 before anything queues. A `launch_check` frame (feature `launch-gate`) answers a seat about to run `treehouse <role>` itself, and the client then sets `AOS_LAUNCH_AUTHORIZED=<role>` so `aos _launch-agent` stands down. A director needs neither.
* **Limit** - this names who steered the turn. It cannot tell whether Kai asked for that launch. `AOS_LAUNCH_AUTHORIZED` is an ordinary environment variable, so the direct path is a guard against accident, as `aos _launch-agent` always was.
* **Code** - `aterm/daemon_launch_gate.go`, and `refuseUnattendedCrossRoleLaunch` in `aos-cli/harness_launch_profile.go`.
