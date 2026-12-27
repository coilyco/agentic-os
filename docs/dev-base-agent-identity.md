# In-container agent identity

Who a dev-base agent is to git and to itself.

## Agent git identity

An in-container aos session keeps its self-name on the session banner. Git identity is separate: the committer NAME and EMAIL resolve to the
deployment bot, the coilyco-ops account, instead of an example fallback.

## What runs

The Dockerfile owns `AOS_GIT_NAME` and `AOS_GIT_EMAIL` once. Every language
target writes them into Git's system config through
[`install-common.sh`](../docker/dev-base/install-common.sh), so every user
inherits the deployment identity without a runtime write. The
[`shell-entrypoint.sh`](../docker/dev-base/shell-entrypoint.sh) refuses to
start a container that lost those image-owned values. The baked
[`git-identity.sh`](../docker/dev-base/git-identity.sh)
is the fallback for older or custom images, and the
policy-tier [`managed-settings.json`](../docker/dev-base/claude-managed-settings.json)
wires it as a second `SessionStart` hook, right after the self-name banner.

## Why SessionStart remains

SessionStart is the earliest the self-name banner and bot identity hook can run
with the full agent environment in place. The distinguishing `<tag>` is derived
from the `session_id`, which the entrypoint cannot know before the agent starts.
The identity hook backfills only when the system config is absent, so it
respects the Dockerfile-owned config instead of overwriting it.

## Why the bot identity is explicit

The committer identity must not drift back to an example bot default. The
image-level `AOS_GIT_NAME` and `AOS_GIT_EMAIL` config owns the deployment
identity.

## Scope and limits

- **Best-effort.** A git failure is swallowed so it never breaks session start.
- **All harnesses.** The system git config carries the image-owned identity
  before any harness starts. Claude's SessionStart hook remains a fallback.
- **Dockerfile owns the baseline.** The runtime hook is fallback only.

## In-container agent self-name

A host session self-names through a Claude Code SessionStart hook
the claude-hooks ansible role wires into `~/.claude/settings.json`. That role
never runs inside a container, so an explorer / headless agent in the
[dev-base image](dev-base-image.md) would otherwise stay nameless.
The image bakes the same slice in directly.

## Agent Compose owns the name

The name comes from `acompose whoami`, which prints the composed seat and the
session short id (`Angie [she] uz86`). Nothing derives a name locally.

The hook runs `agent-compose whoami` by its own name, because the `acompose`
install name injects the compose verb. A native launch binds its bundle in
`AGENT_COMPOSE_SESSION_BUNDLE` and `AGENT_COMPOSE_SESSION_LAYOUT`, so the hook
then passes an empty `--target` and the launch binding wins over the walk.

## Bundle fingerprint

After the banner the hook prints one line, the `whoami --json` record
`{"format":"agent-compose.whoami.v1","seat":...,"role":...,"bundle":"sha256:..."}`.
Claude Code stores a SessionStart hook's output in the transcript as an
`attachment` entry with `hookEvent` `SessionStart` and the line in its `stdout`,
so a run joins to the exact bundle that composed it. It is metadata only. An
older binary with no `--json` prints the banner alone.

That is the change worth knowing about. The retired `agent-name.sh` computed a
name from harness, OS, hostname, and a tag sliced out of the raw session UUID.
It could not know the composed seat, so an agent introduced itself as one thing
while its banner said another, and the tag used the full alphabet rather
than the dictatable
one, so it was not reliably speakable.

It also had to exist twice - a host copy and a format-identical container copy -
with a documented drift hazard between them. There is now one script and one
authority.

## What the image bakes

- [`session-name.sh`](../docker/dev-base/session-name.sh) - the SessionStart
  banner, landed world-readable at `/opt/agentic-os/session-name.sh` so it runs
  as any uid. It reads the project directory from the hook payload, calls
  `acompose whoami`, and prints nothing when there is no projection or no
  `acompose` on PATH. The same file is what the host wires, so the two surfaces
  cannot drift.
- [`git-identity.sh`](../docker/dev-base/git-identity.sh) - the git-identity
  stamp above, split out because it never had anything to do with naming
  beyond sharing a hook event.
- [`managed-settings.json`](../docker/dev-base/claude-managed-settings.json) -
  landed at the fixed `/etc/claude-code/managed-settings.json`, adding the
  two `SessionStart` hooks.

## Why policy-tier settings

The image bakes in no user: the launcher owns the run-as-uid, mount set, and
config injection. Policy settings are the one Claude Code surface whose location does
not depend on the run-as-uid, `HOME`, or `CLAUDE_CONFIG_DIR` the launcher picks, so a
fixed `/etc/claude-code/managed-settings.json` reaches the agent regardless. It
adds only those keys, so it layers over whatever the launcher injects into user settings
rather than replacing it.
