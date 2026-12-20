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
