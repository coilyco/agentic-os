---
name: tooling-scout-capability
description: Inbound half of the scout pair. Capability gap analysis for skills and MCP servers - what to ADD. Sweeps repos, searches the SkillsMP and Glama catalogs over the web, audits silver/gold tiers, and installs one-issue-one-commit. Paired with tooling-scout-displacement (what to SHED).
---

# scout-capability

The **inbound** half of the scout pair. This skill answers "what capability is
missing that I should acquire?" - external catalog in, matched to your repos.

## Triggers

capability scout, scout capability, find me skills, find me mcps, gap analysis, missing capabilities.

Six-phase routine. Each phase runs independently and checkpoints to a
task-scoped scratch directory, so the human can run "scout-capability phase 3"
from the train and resume without re-running phase 1.

**Why six phases:** the full pipeline is too large for one model run, and
each phase has a different cost/risk profile. Phase 1 is open-ended
ideation, phase 4 is a security gate, phase 6 mutates the human's personal-OS repo. Mixing
them into one invocation either blows context or makes the security gate
easier to skip. Splitting forces an explicit checkpoint between
"speculate" and "install."

**Outputs go to the notes/scratch location, not the personal-OS repo.** Speculative discovery
incidentally surfaces private repo intent and personal context. Only the
final per-install commits land in the personal-OS repo. Inbox path:
`<notes-dir>/YYYY-MM-DD-scout-capability-{phase}.md` (parameterize to the human's scratch/notes location).

## Phases

- [Phase 2 - Hydration](references/phase-2-hydration.md) - search the SkillsMP and Glama catalogs over the web first, verify against first-party and curated backstops, dedup against installs.

## PM handoff wall

PM owns phases 1 through 3 and phase 5. PM hands phase 4 to engineer or ops
for supply-chain verification, then hands approved phase 6 work to engineer
for placement, implementation, validation, and landing. PM records the returned
verdicts and outcomes without impersonating either execution role.


## See also

