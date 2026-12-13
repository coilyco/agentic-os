# Features

Major shipped capabilities, not files.

## Inventory

- [Shell and secrets](install.md) - shared shells, SSM, and GPG.
- [Branded agent terminal](aterm.md) - `treehouse` opens a seat in kitty, a `.app` per [role bundle](aterm-bundles.md) and a [creature](aterm-creature.md). `treehouse pane` [splits it](aterm-pane.md). [`treehouse stage`](aterm-pane.md#aterm-stage) types beside one. [Host daemons](aterm-daemon.md) keep seats over restarts and [send across hosts](../.agents/skills/tooling-aterm-client/references/mesh.md). A [web and Android client](../aterm-android/README.md) starts a seat on [any host](../.agents/skills/tooling-aterm-client/references/placement.md) and attaches with [MCP Apps](../.agents/skills/tooling-aterm-client/references/mcp-apps-gateway.md), a browser, [Web Push](../.agents/skills/tooling-aterm-client/references/web-push.md) and FCM. Mac, Linux.
- [Android emulator for Frontend seats](../.agents/skills/tooling-aterm-client/references/android-emulator.md) - `just aterm-android-emulator` runs the real app on a locked emulator, plus a [CI lane](../.agents/skills/tooling-aterm-client/references/android-emulator-lane.md).
- [Treehouse voice](../.agents/skills/tooling-aterm-client/references/android-dictation.md) - a mic and [read aloud](../.agents/skills/tooling-aterm-client/references/android-speak.md), on Android.
- [Signed macOS treehouse](aos-cli.md#signed-macos-aterm) - one stable certificate, so privacy grants survive upgrades.
- [Treehouse for the Mac](../.agents/skills/tooling-aterm-client/references/desktop.md) - the client in Tauri, via `just treehouse-mac-*`.
- [A seat shares](../.agents/skills/tooling-aterm-client/references/media-daemon.md) - `treehouse show` hands over a file, `treehouse page` publishes a page, or [hosts one with answers](../.agents/skills/tooling-aterm-client/references/page-store.md) on a durable host.
- [treehouse client app tests](../.agents/skills/tooling-aterm-client/references/app-tests.md) - jsdom journeys on a mock daemon.
- [treehouse screen feedback](../.agents/skills/tooling-aterm-client/references/feedback.md#the-daemon-half) - the daemon keeps a client's screenshot and note for frontend-eng.
- **Karabiner key bindings** - external keyboard and Remote Desktop mappings.
- [Disk guard](install.md) - under 15 GiB free, prunes caches and dead shadows, alerts.
- [Agents and sessions](features-agents.md) - self-name, composition
  status, harness [and model](native-harness-config.md) policy, and
  [settings guardrails](native-claude-credentials.md).
- [Native agent workspaces](native-agent-workspaces.md) - role-scoped worktrees,
  leases, cleanup, the `aos` temp namespace, and standalone launches.
  [Shadow lifecycle](native-shadow.md) verbs reap and [recover](../.agents/skills/tooling-aterm-client/references/dead-seats.md) them.
- [Fail-closed launch provenance](native-session-start.md) - native startup
  fetches each policy source, verifies the digest Agent Compose sealed into the
  repository plan, regenerates once on a mismatch, and stops before any worktree
  exists otherwise.
- [Toolchain update gate](native-session-start.md) - startup blocks daily on a
  stale `aos`, refuses off-TTY, fails open. `AOS_SKIP_UPDATE_GATE=1` bypasses.
- [Agent-compose provider](context-budget.md) - scoped skills,
  personality, and deployed roles of the Agent Compose v3 roster, via the AOS provider contract.
- [Agent tool evaluation](../.agents/skills/tooling-agent-tool-evaluation/SKILL.md) - cross-harness tool evals.
- [Role-composed skills](role-composed-skills.md) - v2 Core Roster method slices.
- [AOS launcher](aos-cli.md) - role context with
  [convergence](aos-convergence.md), [connectivity and
  kubeconfig](aos-connectivity.md), and [check-ins](aos-issue-flow.md).
- [aos run](aos-cli.md) - `aos run <verb>` resolves a just verb to the resident repository
  declaring it, reports how far that checkout trails its upstream, and `--handoff` prints the
  absolute-path line to run outside a session shadow.
- [aosguard](../.agents/skills/tooling-aosguard/references/aosguard.md) - guarded CLI with PR
  merge, a
  [guarded `git`](../.agents/skills/tooling-aosguard/references/git-shim.md) refusing hook-skips
  and force-pushes, and an [fs guard](../.agents/skills/tooling-aosguard/references/fs-shims.md).
- [Guarded helm releases](../.agents/skills/tooling-aosguard/references/guardfile-headers.md) - cluster-pinned upgrade, install, and rollback with release destruction unexposed.
- [Code review skill](../.agents/composed/tooling-code-review/COMPOSED.md) - Portfolio Director gate-decision review stance.
- [Code review contract](../CODE-REVIEW.md) - review invariants.
- [Homebrew updates](../.agents/skills/tooling-aosguard/references/guardfile-headers.md) - `aosguard update brew` upgrades this estate's formulae first, failing on anything left behind.
- [Ward record](ward-specs.md) - the archived Ward schema, and no role-derived authority.
- [Cross-repo tooling and release](release.md) - aos-precommit and release operations.
- [Web research MCP](web-mcp.md) - self-hosted search, fetch, and browse.
- [dev-base image](dev-base-image.md) - parallel cached language payloads feeding one automatically released full development surface.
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
  report-only liveness CLI for a scheduled job.
- [Managed line endings](pre-commit-hygiene.md) - generated `.gitattributes`
  block pinning the working tree to LF, with vendored trees and vendor orgs
  left alone.
- [Context measurement](context-budget.md) - reusable harness-neutral role
  capture, multi-provider attribution, and deterministic component diffs.
- [AGENTS inventory](agents-context-inventory.md) - fleet corpus and clipping candidates.
- [Repository residency](repo-layout.md) - Agent Compose native-workspace adapter and status tracking.
- [Catalog caps reference](catalog-caps-reference.md) - generated numeric caps for validators.
- [TLS trust-store fallback](../.agents/skills/tooling-aosguard/references/tls-trust-store.md) -
  operator verbs and repo modules load a system CA bundle when the interpreter
  ships without one.
  Verification is never weakened.
- [Narrative guides shelf](documentation-bands.md) - `guides/*.md` as a second
  structural documentation type beside `docs/*.md`, with its own roomier size
  caps and no count cap, for end-to-end walkthroughs.
- [Centrally ratified documentation exclusions](ratifying-an-exclusion.md) -
  a `documentation-layout` exclusion applies only when the repo's own config and
  agentic-os both name it, so adding one costs two pull requests, a release and
  a pin bump, while removing one costs one. An unratified pattern fails the hook by name.
- [Canonical agent-id generator](build-output-is-not-content.md) - short lowercase agent IDs.
- Skill mounts - `aos skills mount`.

## See also

- [README.md](../README.md) - human-facing intro.
- [AGENTS.md](../AGENTS.md) - public-safe agent operating rules.
- [justfile](../justfile) - dev verbs.

Cross-reference convention from [release.md](release.md).
