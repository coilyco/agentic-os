# Pruning and running it over an API

## Pruning - demote, merge, or close

**There is no soft-prune tier. Keep it or close it.** `priority/P4` existed to be the icebox and was deleted on 2026-09-01 because it never behaved like one (see [label-taxonomy](label-taxonomy.md)). Nothing replaced it, deliberately.

- **Keep** anything concrete, a bug, infra/security/ops, committed-direction, OR anything uncertain - at its earned tier. Keep is the safe default, and `priority/P3` is where unsure lands.
- **Merge** near-duplicates into the lowest-numbered canonical (comment "merged into #N", then close the losers).
- **Close** the genuinely dead - superseded, abandoned, or one-line stubs with no value.

**Closing is the prune, and it is not a hard one.** Close has reopen as its exact inverse, so a wrong close is no wall. That is what makes a missing icebox affordable: the reason to park rather than close was reversibility, and closing already is reversible. Say why in a comment, the way a merge says it is green, and the record survives in the closed issue rather than in a label.

## Running it over an API - lessons

- **Give fan-out triage agents a hard coverage mandate.** Workers reliably under-paginate and stop at roughly half a pool. Hand each one its exact open count and require it to retrieve all N or fail ([coverage-and-counts](coverage-and-counts.md)).
- **Read a write back before reporting it.** `save_issue` with `labels` replaces the whole label set, so add and remove with `addLabels` and `removeLabels`.
