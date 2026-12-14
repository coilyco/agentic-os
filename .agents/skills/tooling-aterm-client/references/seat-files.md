# Seat files

A client lists and reads a few text files of a seat's repos, so Kai can read an `AGENTS.md` from her phone (COI-5021, the daemon half of COI-4979). Feature `seat-files`.

## The whole access

COI-4979 asks that anything wider be named and decided first, because this puts host files on a remote client.

* **Files** - `AGENTS.md` and `README.md` at a repo's root, and `docs/*.md` one level down. No dotfile.
* **Repos** - the checkouts the seat owns: every one in its session shadow, else the one it works inside.
* **A shadow** - known by its default path, else on Linux by the seat process's `AOS_NATIVE_SESSION_PROJECTS`, the only variable read. A Mac with a moved shadow root lists only a repo the seat works inside.
* **Read only** - no frame writes.
* **A client names, never points** - a `repo` as the listing gave it, and one of those paths. No filesystem path is taken or returned.
* **No symlinks** - refused at `docs` and at the file, and the opened file must be the one checked.
* **Text** - UTF-8, 256 KiB at most. A file holding a private key is refused.
* **Tokens** - one known by its own prefix (`ghp_`, `sk-ant-`, `AKIA`, a JWT and the like) is blanked, and the reply says `redacted`. Other secrets written into a doc are not found.
* **Who** - a remote device needs its passkey, as for a [transcript](transcript.md).

## Frames

```
> {"type":"seat_files","id":"1","session":"eng-platform-reader"}
< {"type":"seat_files","id":"1","session":"eng-platform-reader","repos":[
    {"repo":"acme/widgets","branch":"main","files":[{"path":"AGENTS.md","size":9,"updated_at":"2026-12-14T22:00:00Z"}]}]}

> {"type":"seat_file","id":"2","session":"eng-platform-reader","repo":"acme/widgets","path":"AGENTS.md"}
< {"type":"seat_file","id":"2","session":"eng-platform-reader","repo":"acme/widgets","branch":"main",
    "path":"AGENTS.md","text":"# Agents\n","size":9,"updated_at":"2026-12-14T22:00:00Z"}
```

* **Which host** - the connection the frame went over.
* **Current** - read at each ask. The daemon keeps no copy.
* **Empty** - a repo with none of the files is left out, and `repos` is absent when none is left. `branch` is absent on a detached HEAD.
* **Refusals** - `session_unknown`, `no_file`, `too_large`, `not_text`, `secret` and `passkey_required`, as `reason`.
* **Seam** - `aterm/seat_files.go`.

## In the client

A **Docs** tab in the side panel (COI-4979), on a host listing `seat-files`.

* **One checkout** - its `AGENTS.md` opens at once. Several are listed, and nothing is read until one is picked.
* **What it names** - the file, then `<host> // <repo> // <branch>`. The host is the name of the connection.
* **Current** - every open asks again, and **Read it again** repeats the ask. The client keeps no copy.
* **Front matter** - drawn as a code block, so its indentation stays.
* **Refusals** - said in place, with **Try again**. A locked phone's file opens itself once unlocked.
* **Seams** - `src/lib/seat-files.ts`, `src/components/SeatDocs.svelte`.

## Not covered

A repo no live seat has checked out cannot be opened.
