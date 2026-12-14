# Label taxonomy: three axes

Every triage record carries a priority, an autonomy ceiling and the roles that receive it.
The tracker is Linear (Forgejo retired on 2026-11-01, COI-2931). Read the team's labels for
the current set, since this page describes them and does not define them.

* **Priority** - Linear's own field, not a label. `P0` `P1` `P2` `P3` are 1 (Urgent) to
  4 (Low), one per issue.
* **Autonomy** - a label in the `autonomy` group, one per issue: `headless`, `live-collab`
  or `async-consult`. See [automation-mode-axis](automation-mode-axis.md).
* **Role** - a flat `role:<slug>` label per receiving seat, such as `role:eng-platform`.

## Why roles exist, and why there can be several

`async-consult` says a human is needed. It does not say whose queue the issue is in, so a
director's decisions and an operator's actions would arrive as one pile. The role label
splits them without another autonomy value.

It is not exclusive, because one issue can need two seats. A decision with a landing carries
both, the seat that rules and the seat that applies the result.

There is no `role:human` label. Work that only a person can do is `async-consult` or
`live-collab`.

## Epics

An epic is not an autonomy value. It is a Linear project, and an issue in a second epic also
carries `epic:<n>`. Nothing dispatches an epic as one task: dispatch its issues, which carry
their own ceilings.

## There is no `P4`

`P4` was the icebox, the sink for parked work that should stay open. It was deleted on
2026-09-01, Kai's call, because it staged closes and parked nothing. Fleet-wide that day it
held 21 open and 1,196 closed, with a median life of 14 days. Nothing replaced it. `P3` is
the default and the floor, and the prune is closing, which reopen reverses. See
[pruning-and-api](pruning-and-api.md).

## Renaming a label is a breaking change

Anything that matches on a label **string** breaks silently on a rename: every issue stops
matching, everything falls to the fail-closed default, and the burndown queue empties while
looking healthy. Change the labels, the matchers and these docs in one batch.
