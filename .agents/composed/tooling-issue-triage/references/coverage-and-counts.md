# Coverage and counts

The gate on every triage pass. A classification over half a backlog is not a
partial answer, it is a wrong one, because the half you missed is invisible in
the output.

## Get the authoritative count first

The tracker is Linear (team `COI`), and `list_issues` returns no total. A count is the number of rows collected after following `cursor` until `hasNextPage` is false, so the first page is never the count.

- **The mandate covers every enumeration**, including a quick ad-hoc scan of your own work. A page request that fails reads as the end of the collection, and nothing declares what the total should have been.
- **Filter server-side** by label, state or project, then page the filtered set to its end.
- **Verify a bulk write** by re-reading the filtered count, not by re-running the scan that produced the worklist.

## The count mandate

When you fan discovery out one worker per repository, the workers reliably
**under-paginate**. They treat the first page or two as representative, stop at
roughly half, and report done. In the 2026-05-29 burn-down the first pass saw
800 of 1104 open issues (agentic-os-kai 235/373, infrastructure 88/140, coily
56/107), which would have left about 300 issues silently un-triaged.

"Page until empty" is not a forcing function. Agents stop early regardless. The
fix that worked is handing each worker its **exact expected open count** as a
hard coverage gate, baked into the prompt verbatim:

> Your repo `{owner}/{repo}` has exactly **N** open issues. Retrieve all N before you classify anything. Page (`page=1,2,3...`) until your accumulated set size equals N. If retrieved != N you have failed - keep paging or report the shortfall. Never triage a partial set.

## Spawn pattern

- **Count in the parent, first.** Page each pool to its end once. Never delegate counting to the same agent that might under-fetch, because the mandate has to come from outside the agent being held to it.
- **One worker per repository, each carrying its own N.** Never a shared "go triage everything" prompt. A global mandate gives no per-repo check, which is exactly how the first pass drifted.
- **Real page size.** Require paging until the accumulated count hits N, not until a page looks short.

## Verification gate

The pass is done only when `retrieved == N` for **every** repository. The parent
re-checks after the fan-out returns and does not trust a worker's self-report.
Any repo where retrieved < N is re-dispatched rather than waved through. In the
burn-down, the second pass with the count mandate matched the authoritative
count in every repo.

## Writes are classifier-gated, so drive mutations from the parent

Discovery fans out fine. **The write half** - applying labels, closing or
commenting on issues the agent did not author - reads to the auto-mode
classifier as a mass External System Write and hard-blocks regardless of
in-conversation authorization. The 2026-06-17 all-org cascade denied 4 of 14
label-writing workers even though the go-ahead had been given for all 40 repos.

Authorization does not propagate into a worker. Each is judged fresh, and an
earlier "dry-run first" answer in the parent's context reads as a standing wall
the worker inherits. Foreground parent writes pass when the go-ahead is
in-context.

So fan out the read and classify, then **drive mutations from the parent**, as a
loop in one Bash call or a scratchpad script, keeping label, close, and comment
calls out of worker prompts. The writes are reversible, so the gate is on the
form rather than the risk.

### The parent is not enough on its own: batch size counts too

Measured on the 2026-09-01 fleet audit. A parent-driven loop of **18** label
writes passed. A parent-driven loop of **130**, in the same session with the
same authorization and the same verb, was refused as a mass external-system
write. Nothing about the caller changed, only the count.

So "drive mutations from the parent" is necessary and not sufficient. Plan a
bulk relabel as **tens of writes, not hundreds**, scoped to a bucket you can
name in one sentence, and expect the refusal anyway on a fleet-sized pass.

**When it is refused, the reading is the thing worth saving.** Do not re-shape
the same loop to slip past the gate: that works around the intent rather than
the mechanism. File the classification as a tracker issue carrying one row per
issue with its evidence, so the pass is durable and someone with the right
surface can apply it. A refused write costs an hour. A lost reading of 188
issues costs the whole pass.

## See also

- [global-fleet-scope](global-fleet-scope.md) - the fleet inventory, distribution accounting, and completion rules for a whole-fleet pass.
