# The guarded `ssh`

`ssh`, `scp` and `sftp` on an agent session's PATH are stubs that run [`scripts/fs-shims/ssh_guard.py`](../../../../scripts/fs-shims/ssh_guard.py) before the real tool, placed the same way as the [fs guard](fs-shims.md). It keeps a seat that may not change running systems from reaching one over a shell, where no local guard or cloud credential fence follows it (COI-4819).

A Go build of this guard replaces the Python one on a seat host, shipped and installed as described under [two builds](kube-shim.md#two-builds).

## Config

`~/.config/agentic-os/ssh-guard.txt`, one directive per line. Any other line is ignored.

* `role <slug>` - a seat role that may reach the fleet. Repeatable.
* `host <pattern>` - a shell-style pattern for a fleet host. Repeatable. It is tried against the whole name and, for a name that is not an address, its first label.
* `message <text>` - what a refusal tells the seat to do instead. Optional.

With no file, nothing is refused. A file that is there and cannot be read, such as a link whose target moved, refuses every `ssh`, `scp` and `sftp` call.

## What it refuses

A call that would reach a fleet host from a seat whose `AGENT_GIT_ATTRIBUTION_ROLE` is not a listed role. An unset role is not listed. The guard asks `ssh -G`, which resolves without connecting, so an ssh config alias, an `ssh://` URI, `-o HostName=` and a `-J` jump all answer with the real name. `scp` and `sftp` get their own stubs because they start ssh by absolute path. A tool that finds `ssh` on PATH, such as `rsync`, git or ansible, meets the `ssh` stub.

Every other destination passes, so git over SSH to a forge is untouched.

## What it does not stop

It reads argv and the environment, so it catches a seat using the ordinary tools and not one that sets out to get past it. An absolute path to the real binary and a changed role variable both pass, and a host reached by an address no pattern covers is not recognised. These are the same accepted risks as the fs guard (COI-2730).
