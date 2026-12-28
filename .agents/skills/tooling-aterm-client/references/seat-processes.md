# `treehouse procs`

List or stop a seat's own processes, on Linux (ser8 and kserv).

```sh
treehouse procs                 # pid and command, one per line
treehouse procs --stop 123 456  # SIGTERM, only for pids in that list
```

A seat needs this because every seat on a host shares the daemon's cgroup, and
reading another process's environment is refused. It selects:

* everything that descends from this seat's holder process
* anything whose working directory is under this seat's shadow, which catches a
  process orphaned by its shell

It leaves out its own ancestors, which are the seat itself. The harness's MCP
servers are listed, since they are the seat's too, so stop by pid and not by
taking the whole list. A token-shaped argument is printed as `<redacted>`.

**Missed:** a process that was orphaned and also changed directory outside the
shadow.

## Scoped seats

A host sets `TREEHOUSE_SEAT_SLICE` to a systemd user slice, and `TREEHOUSE_SEAT_CPU_WEIGHT`
for each scope's `CPUWeight`. The daemon then starts every holder under
`systemd-run --user --scope` as `treehouse-seat-<name>`, so a seat's processes sit in a
cgroup of their own, and `systemctl --user status` lists them. A seat that was running
before the setting stays in the daemon's cgroup until it is relaunched. Unset, or a host
that cannot start a scope, spawns as before (COI-4388).

## Seat OOM score

A host sets `TREEHOUSE_SEAT_OOM_SCORE_ADJ` to a whole number from -1000 to 1000, and each
holder writes it into its own `oom_score_adj` before it starts the seat. The seat and its
children inherit it, the daemon keeps its own, so a kernel OOM kill in a shared container
ranks seat processes above the daemon. A non-root process can raise a score but not lower
one below the runtime's floor. A value the kernel refuses is logged in the holder log and
the seat starts at the daemon's score. Unset, nothing changes (COI-5932).
