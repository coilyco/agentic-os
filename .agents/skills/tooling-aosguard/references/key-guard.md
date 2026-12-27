# The seat key guard

A seat's shadow home links the operator's real `.ssh` and `.aws`, and the seat runs as the
operator's own user. On ser8 a seat read `~/.ssh/github_ed25519.tmp` and got its size back
(COI-5834). [`scripts/seat_key_guard.py`](../../../../scripts/seat_key_guard.py) is a Claude
hook on `Bash`, `Read` and `Grep` that names the read before it runs.

## What it decides

* **Refused** - a path under `.ssh` other than the public names (`*.pub`, `known_hosts*`,
  `config`, `authorized_keys*`), the whole `.ssh` or `.aws` directory, `.aws/credentials*`,
  `.aws/sso` and `.aws/cli` caches, a glob that can match those, and any file whose first
  line is `-----BEGIN ... PRIVATE KEY-----` under any name. `Read` and `Grep` resolve the path
  through symlinks, so the shadow-home link reaches the real directory.
* **Reads through** `sh -c`, `eval`, `$(...)`, `env`, `sudo`, `timeout` and the word of any
  other command, so `python3 -c "open('.../.ssh/id')"` is refused too.
* **Passes** - `ls`, `stat`, `test`, `[`, `readlink`, `realpath`, `dirname` and `basename`
  (names and metadata), `ssh`, `scp` and `sftp` when the key is the value of `-i` or
  `IdentityFile`, and message text of `git -m`, `gh --body` and `treehouse send`.
* **Never named** - `aosguard`, the converger and `git push` name no key path, so they run.

Refusal is exit 2 with the path class named. A broken guard passes the call.

## What it does not stop

* **A hook is a refusal, not a boundary.** The keys stay readable at their absolute path by
  any process the seat starts that the hook never sees: a script file's contents, a program
  building the path at run time, an MCP read tool. Only a mount the seat cannot see stops
  that, and the shadow home links alone do not (COI-5834).
* **`Glob`, other harnesses.** Codex, opencode and goose have no hook for this.
