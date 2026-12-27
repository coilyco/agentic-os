# Native session shadow

The per-session checkout a native launch runs in, and the home beside it.

A native AOS launch runs the agent inside a per-session shadow instead of the canonical checkout. Workspace projection itself is in [native agent workspaces](native-agent-workspaces.md).

## Session markers

`AOS_NATIVE_SESSION` carries the session id and `AOS_NATIVE_SESSION_PROJECTS` carries the session `projects` root. Both are exported only by a launch that links at least one worktree. A launch linking none leaves both unset, because it stays in the canonical checkout and no isolation claim would be true there. An agent reads the pair as the authoritative answer to whether it is isolated, rather than pattern-matching its own working directory against a path. `AOS_NATIVE_SESSION_ROOT` and the `AOS_NATIVE_CANONICAL_*` pair travel with them, for [nested launches](aterm.md).

`AOS_REPO_ROOT` names the canonical checkout and is unrelated. It is set by the shell base and the container entrypoint, so it stays populated inside a shadow and points away from it.

## Durability asymmetry

Session worktrees are linked from the canonical repository, so they share its Git object store. A commit is durable the moment it is written, because the objects land in the canonical repository rather than in the session directory. Branch refs likewise outlive the session.

The working tree has no such protection. It lives under the platform temporary root, which the operating system purges on its own schedule. macOS empties `DARWIN_USER_TEMP_DIR` through `com.apple.bsd.dirhelper`, deleting files by access time and leaving the directory skeleton behind.

Committed work survives a purged shadow. Uncommitted work survives only as of its last [snapshot](../.agents/skills/tooling-aterm-client/references/dead-seats.md#a-restart-keeps-uncommitted-work), behind the remote-checkpoint rule.

## Lifecycle verbs

`aos _native-shadow` reads and reclaims as well as launching.

* `--list [--json]` - every lease, whether its process is live, whether the worktree is still on disk, how many commits sit on no remote, and one line saying what holds a session that cannot be released. Contract `agentic-os.native-shadows.v1`.
* `--release [<id>]` - a session declaring itself finished. It marks the lease, never tears down a running process, and the worktree goes on the next sweep. Defaults to `$AOS_NATIVE_SESSION`.
* `--snapshot`, `--recovery <id>` - save live shadows' edits, report a lost one's.
* `--session-id <code>` - the code a launcher named the shadow with, from `aos _session-id`, used unless taken. The treehouse session name no longer carries it.
* `--finished <pid>` - the treehouse daemon's call when a session ends: release and collect that lease now. `--reap --release-dead` does every dead lease. Dirty or unpushed worktrees stay. A live session's shadow is never swept (COI-3427).
* `--reap [--dry-run]` - runs the sweep an operator would otherwise have to trigger by launching another session. The dry run reports the verdict the sweep enforces, grace included.

A dead lease waits out a 24-hour grace, since a crash and a clean exit look alike. `--release` says which it was, and a released lease skips the grace once its process is gone.

## What holds a worktree, and what has landed

The dry run and the cleaner share one rule and print each hold (COI-4967). Uncommitted changes hold, as does any branch the worktree had checked out with commits neither pushed nor landed (COI-5567). A clone or worktree under the session root holds it the same way, if it has a network remote and a remote-tracking ref.

A squash leaves a branch "unpushed", and `git cherry` cannot see through it. A branch has landed when merging it into origin/main changes nothing, when its upstream is pruned and its paths match origin/main, or when its tip is origin's `refs/pull/N/head` and main has the `(#N)` commit. Main holding a branch whole releases it, pushed or not (agentic-os#8277). Warnings only silence a line, so they ask wider: a `merge-tree -X ours` that changes nothing, dropping only hunks main resolved itself (git 2.43, agentic-os#7687), and the dead-session one also a merge into an earlier main commit, for a file since deleted (COI-4620).

Session branches are also the ID ledger `reserveNativeSession` reads, so one is reaped only when no lease and no worktree still names it. Recycling a live session's ID is the hazard, and the lease tells them apart.

## Hand-made worktrees

An agent working without a shadow still needs isolation from a checkout holding foreign work. Those worktrees belong under the platform cache at `agentic-os/agent-worktrees`, not in the temporary directory. A hand-made worktree carries no session lease, so nothing sweeps or recreates it, and a purge there destroys the only copy of anything uncommitted.

A shadow stays on its session branch either way. Why, and the guards that enforce it: [default branch ownership](native-session-start.md).

## Native shadow home

An assigned-role launch stages a shadow `HOME` under the session root. Every host entry becomes a symlink back to the real home, so credentials, caches, and tool config keep working.

## Staged config directories

`.agent-compose`, `.agents`, `.claude`, `.codex`, and `.config` (plus its `goose` and `opencode` children) are staged rather than linked whole: each becomes a real directory whose entries are symlinks. Agent-compose projects the composed role into this home at the harness global load points, and a projection resolves symlinks, so a directory linked whole would write the host's copy instead of the session's.

Inside those directories the projected load points are reserved, which means no host copy is linked over them: `.claude/CLAUDE.md`, `.codex/AGENTS.md`, `.config/goose/.goosehints`, `.config/opencode/AGENTS.md`, and the `skills` directories. Projection refuses foreign files, so a leftover host link there would fail the launch rather than be replaced. `.agent-compose` leaves out `projection.json` and `skill-mounts.json`, since a shared record let one seat refuse or prune another's launch. Reserving them is also what makes role scoping real: the host instructions file carries every role, and leaving it in place put all of them in context beside the one selected role.

Staging changes where new writes land. An entry that already exists still resolves to the host through its symlink, but a file the session creates under a staged directory stays in the session. `~/.config` is the one worth knowing, since tools write there without being asked.

## The projects hole

`$PROJECTS_ROOT` is the one host entry the shadow home leaves out.

The session already owns writable worktrees under `<session>/projects`, one per resident checkout, each on its own `aos/<harness>/<id>` branch. Linking the host projects root into the shadow home would give the canonical checkouts a second name inside the session. That name resolves past the worktrees to the shared trees on `main`.

An agent that reaches for `~/projects/<owner>/<repo>` out of habit lands in the shared checkout, edits it, and commits there. Two sessions doing that at once collide over one index, and each can absorb the other's in-flight files into its commit.

Leaving the entry absent turns that into an immediate "no such file or directory" instead of a silent wrong answer.

## Working in a session

Use the launch directory and relative paths. `pwd` at startup is the session tree, and `git rev-parse --git-dir` resolves to a `worktrees/` entry under the canonical repository, which is how a session checkout is recognized.

The canonical tree stays reachable by its absolute path.

## Scope

The rule binds `stageNativeRoleHome`, which serves assigned-role and workspace -root launches. `stageStandaloneRoleHome` copies a narrow allowlist instead of mirroring the home, so it never had the entry. A `PROJECTS_ROOT` override is matched by inode identity, not by the literal name `projects`.
