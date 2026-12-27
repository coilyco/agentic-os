---
name: tooling-aos-authoring-contracts
description: The authoring contracts for agentic-os and the repos that consume it - validator authoring versus fleet rollout, config placement, shipping for any user, skill directory layout, FEATURES.md, size caps, and code comments. Load before authoring a hook validator, config, skill, or shipped product code. Triggers - pre-commit hook authoring, rollout, config placement, hardcoded operator value, FEATURES.md, size cap, code comment, SKILL.md, COMPOSED.md.
---

# Authoring contracts

Extracted from the always-loaded base so these rules load when a change authors a
validator, config, skill, or shipped code, and stop sitting on every session floor.

## Authoring vs rollout

Anything that fits as a pre-commit validation is **authored** here (the `agentic_os/check_*.py` validator plus its `.pre-commit-hooks.yaml` entry); its **fleet rollout** lives in infrastructure/ansible, never here. Same split for any fleet-wide mutation: the tool is authored in its home repo, ansible rolls it out. Install-time mass mutation never belongs in a tool's setup verb or a brew post-install - homebrew installs the binary and stops, ansible converges the fleet.

The **trigger** for a rollout is a push, not a hand-run publish, keeping it in agent scope. A dev-base graph rebuild (a Dockerfile, entrypoint, or pinned-`ARG` edit): author it, push to main, and CI publishes as a consequence of the landed commit. So "needs the image republished" is **in** scope (author, push, let CI publish), not a NO-GO wall - that's reserved for a deliverable that cannot reduce to a push. Mechanics: [docs/dev-base-image.md](../../../docs/dev-base-image.md).

## Config placement

**Config lives at the lowest layer that fully determines it**, is consumed only by that layer or higher, and is **never fetched downward**. A shipped product never reaches up into a reference/docs repo for its own runtime config.

**Corollary** - a reference-implementation repo authors zero config a shipped tool consumes at runtime. Fleet config belongs in the tool's build-time authoring layer, compiled and embedded; the reference repo may hold a clearly-marked reference copy as documentation, never a thing the tool fetches.

**Deployment boundary (aos#778).** AOS owns agent-compose inputs, harness selection, deployment identity, and standalone AOSguard policy. AOS ships no role-policy or KDL bundle. Full reasoning and the schema kept as a record: [docs/ward-specs.md](../../../docs/ward-specs.md).

The layer gradient, lowest first: umbra, then aos, then infra.

Config splits on three axes, each a distinct owner: **permission/surface** (AOSguard specs), **deployment tuning** (identity, model, endpoint, attribution, roster defaults - AOS and agent-compose launch inputs), and **operator-local preference** (per-host, hand-edited, not embedded, parsed from a local source). One parser may serve two sources, and the axes stay distinct owners regardless.

## Ship for any user, not the operator

**Product code ships to every person who installs it, so the operator who asked for a feature is one user among many, never the default.** Their name, handles, pronouns, hosts, home paths, org and repo names, role roster, personas, colors, and preferred choices reach shipped code only through that user's configuration or a first-run choice, never as a literal or a default value. This binds hardest when the request is personal ("make it do what I do"): build the general setting, and put the operator's value in their own operator-local config. Provenance comments and the product's own brand and service addresses are exempt. A seat that finds one already shipped adds it to the hardcode inventory (COI-3745) and keeps going.

## Skills

`.agents/skills/` ships generalizable, public-safe ordinary skills, and `.agents/composed/` ships public-safe role-scoped sources that agent-compose promotes only after role selection. Both directories are canonical and harness-specific setup owns installation and discovery, so edit `SKILL.md` or `COMPOSED.md` here rather than an installed copy.

## Keep FEATURES.md current

When a change adds, removes, or materially reshapes a feature, update that repo's `docs/FEATURES.md` in the same commit. It is a coarse inventory of major shipped capabilities, not a changelog - an entry only for a new or removed significant capability (subsystem, command family, deploy target, major integration, broad human-facing behavior) or a materially changed public boundary. Bugfixes, CI/build fixes, dependency bumps, refactors, docs-only changes, and small behavior changes never earn one. Pair a substantial feature with its own `docs/<feature>.md` walkthrough, linked from the entry.

## A cap is the budget, not the obstacle

Every size, count and comment cap is deliberate - a repo sitting close to its cap is the ordinary state, not a defect. Adapt: cut retold justification, merge pages, displace the weakest entry, or drop it. **Never raise a cap or ask for one to be raised** - reconsidering a repo's band is Kai's call on her own schedule. Report a change that will not fit as not fitting, naming what it would have displaced.

## Comment the surprise, not the diff

Explanation goes to docs only when an agent will read it, and nobody writes for Kai outside AGENTS.md and the pages addressed to her. What survives inline is what code cannot say: a non-obvious constraint, a rejected alternative, a reason the shape looks wrong. A comment never narrates the change that introduced it; a one-line edit takes zero or one line of comment; match the surrounding comment density rather than raising it. Binds every repo touched, hooked or not - the `code-comments` hook enforces shape but cannot see change size.

## Release trains

Each release train advances only on a promoted diff touching its own inputs: the standalone AOS CLI on a shipped binary or package input, `aos-precommit-v*` on an installed hook input, dev-base publication on an image tier. Manual workflow dispatch is the explicit retry and override path. Major versions are hand-driven only (`scripts/release.py --bump major` for aos-precommit, workflow dispatch for other trains), never inferred from commit messages. A bare `<owner>/<repo>#<n>` ref is an archived Forgejo ref kept in the COI-3075 dump (`s3://kai-game-backups/backups/coi3075-forgejo-final/`). The retired spellings are `coily ops`, `ward ops` and `aosguard ops forgejo` (retired with Forgejo on 2026-11-01).

## Tests

No new Playwright tests (COI-4053): a new check runs without a browser, as a pure-function or jsdom test. **Tests never encode or reinterpret configuration.** A tunable lives in one owning source, so no test restates a guardfile, KDL file, manifest, or other config. The owning loader tests its behavior against fixtures, and real config validates through its own schema, lint, render, or doctor surface. Consumer repos invoke that surface rather than building a second parser or contract test, and CI derives inventories from the owning loader or a wildcard, not a duplicate list.
