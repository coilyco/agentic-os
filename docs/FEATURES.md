# Features

Major shipped capabilities, not files.

## Inventory

- [Shell and secrets](install.md) - shared shells, SSM, and GPG.
- [Branded agent terminal](aterm.md) - `treectl` opens a seat in kitty, a `.app` per [role bundle](aterm-bundles.md), a [creature](aterm-creature.md). [Host daemons](aterm-daemon.md) outlive restarts, [set effort](../.agents/skills/tooling-aterm-client/references/seat-effort.md), [hold timers, watches](../.agents/skills/tooling-aterm-client/references/seat-timers.md), [resolve refs and Linear records](../.agents/skills/tooling-aterm-client/references/linear-records.md), [take](../.agents/skills/tooling-aterm-client/references/file-upload.md) and [show files](../.agents/skills/tooling-aterm-client/references/seat-files.md), [preview links](../.agents/skills/tooling-aterm-client/references/link-preview.md), [flag stuck mail](../.agents/skills/tooling-aterm-client/references/seat-state.md) and [send/read/close across hosts](../.agents/skills/tooling-aterm-client/references/mesh.md). It [keeps roles up](../.agents/skills/tooling-aterm-client/references/seat-limit.md). [Web and Android client](../aterm-android/README.md) starts seats on [any host](../.agents/skills/tooling-aterm-client/references/placement.md), attaching via [MCP Apps](../.agents/skills/tooling-aterm-client/references/mcp-apps-gateway.md), a browser, [Web Push](../.agents/skills/tooling-aterm-client/references/web-push.md), FCM. Mac, Linux.
- [Android emulator for Frontend seats](../.agents/skills/tooling-aterm-client/references/android-emulator.md) - `just aterm-android-emulator`, plus a [CI lane](../.agents/skills/tooling-aterm-client/references/android-emulator-lane.md).
- [Treehouse voice](../.agents/skills/tooling-aterm-client/references/android-speak.md) - speak and listen, on Android.
- [Treehouse for the Mac](../.agents/skills/tooling-aterm-client/references/desktop.md) and [Windows](../.agents/skills/tooling-aterm-client/references/windows.md).
- [A seat shares](../.agents/skills/tooling-aterm-client/references/media-daemon.md) - `treectl show` sends a file, `page` publishes one, [hosts answers](../.agents/skills/tooling-aterm-client/references/page-store.md), asks [questions](../.agents/skills/tooling-aterm-client/references/page-ask.md), [typed ones](../.agents/skills/tooling-aterm-client/references/page-typed.md), keeps a [widget](../.agents/skills/tooling-aterm-client/references/widgets.md), or [note](../.agents/skills/tooling-aterm-client/references/notes.md). Drafts [stash](../.agents/skills/tooling-aterm-client/references/draft-stash.md).
- [Claude usage tile](../.agents/skills/tooling-aterm-client/references/widgets.md#claude-plan-usage) - no model turn.
- [Cloud sign-in](../.agents/skills/tooling-aterm-client/references/operator-logins.md) - `treectl login` from a phone.
- [screen feedback](../.agents/skills/tooling-aterm-client/references/feedback.md#the-daemon-half) - keeps a client's screenshot and note.
- **Karabiner key bindings** - external keyboard and Remote Desktop mappings.
- [Disk guard](install.md) - under 15 GiB free, prunes and alerts.
- [Agents and sessions](features-agents.md) - self-name, composition
  status, harness [and model](native-harness-config.md) policy, and
  [settings guardrails](native-claude-credentials.md).
- [Native agent workspaces](native-agent-workspaces.md) - role-scoped worktrees,
  leases, cleanup, the `aos` temp namespace, and standalone launches.
  [Shadow lifecycle](native-shadow.md) verbs reap and recover them, and a daemon start reopens lost seats ([how](../.agents/skills/tooling-aterm-client/references/dead-seats.md)).
  A [session size mark](../.agents/skills/tooling-aterm-client/references/seat-limit.md#session-size-mark) warns.
- [Fail-closed launch provenance](native-session-start.md) - native startup
  verifies each policy source against the digest Agent Compose sealed into the
  plan, regenerates once on a mismatch, else stops before any worktree exists.
- [Toolchain update gate](native-session-start.md) - startup blocks daily on a
  stale `aos`, refuses off-TTY, fails open. `AOS_SKIP_UPDATE_GATE=1` bypasses.
- [Agent-compose provider](context-budget.md) - scoped skills,
  personality, and deployed roles.
- [AOS launcher](aos-cli.md) - role context with
  [convergence](aos-convergence.md), [connectivity and
  kubeconfig](aos-connectivity.md), check-ins, [MCP bridge](mcp-bridge.md).
- [aos run](aos-cli.md) - `aos run <verb>` resolves a just verb to its repository,
  reports how far it trails upstream, and `--handoff` prints the line to
  run outside a shadow.
- [aosguard](../.agents/skills/tooling-aosguard/SKILL.md) - guarded CLI with PR merge, plus
  `git`, filesystem, secret, SSM delete and role-gated `ssh`/`kubectl` guards on seats.
  Each refusal is a [Honeycomb span](../.agents/skills/tooling-aosguard/references/refusal-telemetry.md).
- [Guarded helm and kubectl](../.agents/skills/tooling-aosguard/references/guardfile-headers.md) - cluster-pinned, no release destruction, per-context read kubeconfigs.
- [Code review contract](../CODE-REVIEW.md) - review invariants.
- [Homebrew updates](../.agents/skills/tooling-aosguard/references/guardfile-headers.md) - `aosguard update brew` upgrades this estate's formulae, failing on any left behind.
- [Ward record](ward-specs.md) - the archived Ward schema, and no role-derived authority.
- [Cross-repo tooling and release](release.md) - aos-precommit and release operations.
- [Web MCP](web-mcp.md) (search, fetch, browse) and [ComfyUI MCP](web-mcp.md#comfyui-mcp).
- [dev-base image](dev-base-image.md) - parallel cached language payloads, one auto-released image.
- [Pinned WASM toolchain](pinned-wasm-toolchain.md) - wasm-pack, wasm-opt and the wasm-bindgen CLI, in the image.
- [CI, dev container and workflow porting](dev-container.md) - hosted CI via `actions/setup-ci`, containers via `devcontainer.json`.
- [AGENTS pointer](features-agents.md) - generated sibling-repo workspace pointer.
- [AGENTS git-workflow block](build-file-headers.md) - generated standing authorization to commit, branch, push and open a PR, on the one fleet lane.
- **Brand case** - the brand name lowercase in prose, or all caps
  (`COILYCO`) as a title. Code, URLs and `allow` entries are exempt.
- [Kit token drift](../agentic_os/pre_commit/check_kit_tokens.py).
- [Encoded leak guard](pre-commit-hygiene.md) - hex-encoded leak-term detector.
- [Outbound link hygiene](pre-commit-hygiene.md) - offline validator for links
  leaving the repo, driven by a retired-name and retired-path table, plus a
  report-only liveness CLI.
- [Managed line endings](pre-commit-hygiene.md) - generated `.gitattributes`
  block pinning the working tree to LF, with vendored trees and other owners
  left alone.
- [Context measurement](context-budget.md) - harness-neutral role
  capture, multi-provider attribution, and deterministic component diffs.
- AGENTS inventory - fleet corpus and clipping candidates.
- [Repository residency](repo-layout.md) - Agent Compose native-workspace adapter and status tracking.
- [Catalog caps reference](catalog-caps-reference.md) - generated numeric caps for validators.
- [TLS trust-store fallback](../.agents/skills/tooling-aosguard/references/tls-trust-store.md) -
  operator verbs and repo modules load a system CA bundle when the interpreter
  ships without one.
- [Narrative guides shelf](documentation-bands.md) - `guides/*.md` as a second
  documentation type beside `docs/*.md`, for end-to-end walkthroughs.
- Centrally ratified documentation exclusions -
  a `documentation-layout` exclusion applies only when the repo's own config and
  agentic-os both name it.
- Canonical agent-id generator - short lowercase agent IDs.
- Skill mounts - `aos skills mount`.

## See also

- [README.md](../README.md) - human-facing intro.
- [AGENTS.md](../AGENTS.md) - public-safe agent operating rules.
- [justfile](../justfile) - dev verbs.

Cross-reference convention from [release.md](release.md).
