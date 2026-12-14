# Features

Major shipped capabilities, not files.

## Inventory

- [Shell and secrets](install.md) - shared shells, SSM, and GPG.
- [Branded agent terminal](aterm.md) - `treehouse` opens a seat in kitty, a `.app` per [role bundle](aterm-bundles.md) and a [creature](aterm-creature.md). [`treehouse pane`/`stage`](aterm-pane.md) sit beside. [Host daemons](aterm-daemon.md) outlive restarts, [hold timers](../.agents/skills/tooling-aterm-client/references/seat-timers.md), [resolve refs](../.agents/skills/tooling-aterm-client/references/link-resolve.md), [take files](../.agents/skills/tooling-aterm-client/references/file-upload.md), [flag stuck mail](../.agents/skills/tooling-aterm-client/references/seat-state.md#mail-queued-behind-a-card-coi-4917) and [send/read/close across hosts](../.agents/skills/tooling-aterm-client/references/mesh.md). A [web and Android client](../aterm-android/README.md) starts a seat on [any host](../.agents/skills/tooling-aterm-client/references/placement.md) and attaches with [MCP Apps](../.agents/skills/tooling-aterm-client/references/mcp-apps-gateway.md), a browser, [Web Push](../.agents/skills/tooling-aterm-client/references/web-push.md) and FCM. Mac, Linux.
- [Android emulator for Frontend seats](../.agents/skills/tooling-aterm-client/references/android-emulator.md) - `just aterm-android-emulator`, plus a [CI lane](../.agents/skills/tooling-aterm-client/references/android-emulator-lane.md).
- [Treehouse voice](../.agents/skills/tooling-aterm-client/references/android-speak.md) - read a reply aloud, on Android.
- [Signed macOS treehouse](aos-cli.md#signed-macos-aterm) - privacy grants survive upgrades.
- [Treehouse for the Mac](../.agents/skills/tooling-aterm-client/references/desktop.md) and [Windows](../.agents/skills/tooling-aterm-client/references/windows.md), in Tauri.
- [A seat shares](../.agents/skills/tooling-aterm-client/references/media-daemon.md) - `treehouse show` hands over a file, `treehouse page` publishes a page, [hosts one with answers](../.agents/skills/tooling-aterm-client/references/page-store.md), or keeps a home-screen [widget](../.agents/skills/tooling-aterm-client/references/widgets.md).
- [Link previews](../.agents/skills/tooling-aterm-client/references/link-preview.md) - a card for a web address you sent.
- [Cloud sign-in](../.agents/skills/tooling-aterm-client/references/operator-logins.md) - `treehouse login` from a phone.
- [treehouse screen feedback](../.agents/skills/tooling-aterm-client/references/feedback.md#the-daemon-half) - keeps a client's screenshot and note for frontend-eng.
- **Karabiner key bindings** - external keyboard and Remote Desktop mappings.
- [Disk guard](install.md) - under 15 GiB free, prunes caches and dead shadows, alerts.
- [Agents and sessions](features-agents.md) - self-name, composition
  status, harness [and model](native-harness-config.md) policy, and
  [settings guardrails](native-claude-credentials.md).
- [Native agent workspaces](native-agent-workspaces.md) - role-scoped worktrees,
  leases, cleanup, the `aos` temp namespace, and standalone launches.
  [Shadow lifecycle](native-shadow.md) verbs reap and [recover](../.agents/skills/tooling-aterm-client/references/dead-seats.md) them.
  A [session size mark](../.agents/skills/tooling-aterm-client/references/seat-limit.md#session-size-mark) warns.
- [Fail-closed launch provenance](native-session-start.md) - native startup
  verifies each policy source against the digest Agent Compose sealed into the
  plan, regenerates once on a mismatch, else stops before any worktree exists.
- [Toolchain update gate](native-session-start.md) - startup blocks daily on a
  stale `aos`, refuses off-TTY, fails open. `AOS_SKIP_UPDATE_GATE=1` bypasses.
- [Agent-compose provider](context-budget.md) - scoped skills,
  personality, and deployed roles of the Agent Compose v3 roster.
- [Agent tool evaluation](../.agents/skills/tooling-agent-tool-evaluation/SKILL.md) - cross-harness tool evals.
- [Role-composed skills](role-composed-skills.md) - v2 Core Roster method slices.
- [AOS launcher](aos-cli.md) - role context with
  [convergence](aos-convergence.md), [connectivity and
  kubeconfig](aos-connectivity.md), and [check-ins](aos-issue-flow.md).
- [aos run](aos-cli.md) - `aos run <verb>` resolves a just verb to its resident repository,
  reports how far that checkout trails upstream, and `--handoff` prints the
  line to run outside a session shadow.
- [aosguard](../.agents/skills/tooling-aosguard/SKILL.md) - guarded CLI with PR merge, plus
  `git`, filesystem, secret and role-gated `ssh`/`kubectl` guards on seats.
- [Guarded helm and kubectl](../.agents/skills/tooling-aosguard/references/guardfile-headers.md) - cluster-pinned, no release destruction, per-context read kubeconfigs.
- [Code review skill](../.agents/composed/tooling-code-review/COMPOSED.md) - Portfolio Director review stance.
- [Code review contract](../CODE-REVIEW.md) - review invariants.
- [Homebrew updates](../.agents/skills/tooling-aosguard/references/guardfile-headers.md) - `aosguard update brew` upgrades this estate's formulae first, failing on anything left behind.
- [Ward record](ward-specs.md) - the archived Ward schema, and no role-derived authority.
- [Cross-repo tooling and release](release.md) - aos-precommit and release operations.
- [Web MCP](web-mcp.md) (search, fetch, browse) and [ComfyUI MCP](web-mcp.md#comfyui-mcp) (images).
- [dev-base image](dev-base-image.md) - parallel cached language payloads into one auto-released image.
- [Pinned WASM toolchain](pinned-wasm-toolchain.md) - wasm-pack, wasm-opt and the wasm-bindgen CLI, baked into the image.
- [CI, dev container and workflow porting](dev-container.md) - hosted CI via `actions/setup-ci` and agent containers via `devcontainer.json`.
- [AGENTS pointer](features-agents.md) - generated sibling-repo workspace pointer.
- [AGENTS git-workflow block](build-file-headers.md) - generated per-lane standing authorization to commit, branch, push, and open a PR. One fleet lane, `pull-request-and-merge`.
- **Brand case** - the brand name is lowercase in prose, or all caps
  (`COILYCO`) as a standalone title. Code, URLs and link targets are exempt, and
  a literal external identifier takes an `allow` entry.
- [Encoded leak guard](pre-commit-hygiene.md) - hex-encoded leak-term detector.
- [Outbound link hygiene](pre-commit-hygiene.md) - offline validator for links
  leaving the repo, driven by a retired-name and retired-path table, plus a
  report-only liveness CLI.
- [Managed line endings](pre-commit-hygiene.md) - generated `.gitattributes`
  block pinning the working tree to LF, with vendored trees and vendor orgs
  left alone.
- [Context measurement](context-budget.md) - harness-neutral role
  capture, multi-provider attribution, and deterministic component diffs.
- [AGENTS inventory](agents-context-inventory.md) - fleet corpus and clipping candidates.
- [Repository residency](repo-layout.md) - Agent Compose native-workspace adapter and status tracking.
- [Catalog caps reference](catalog-caps-reference.md) - generated numeric caps for validators.
- [TLS trust-store fallback](../.agents/skills/tooling-aosguard/references/tls-trust-store.md) -
  operator verbs and repo modules load a system CA bundle when the interpreter
  ships without one.
- [Narrative guides shelf](documentation-bands.md) - `guides/*.md` as a second
  documentation type beside `docs/*.md`, for end-to-end walkthroughs.
- [Centrally ratified documentation exclusions](ratifying-an-exclusion.md) -
  a `documentation-layout` exclusion applies only when the repo's own config and
  agentic-os both name it.
- [Canonical agent-id generator](build-output-is-not-content.md) - short lowercase agent IDs.
- Skill mounts - `aos skills mount`.

## See also

- [README.md](../README.md) - human-facing intro.
- [AGENTS.md](../AGENTS.md) - public-safe agent operating rules.
- [justfile](../justfile) - dev verbs.

Cross-reference convention from [release.md](release.md).
