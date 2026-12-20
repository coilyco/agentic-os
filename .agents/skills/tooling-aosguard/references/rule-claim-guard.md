# The rule-claim guard

A seat says "from now on" and the rule it names is written nowhere, so the next
session never loads it (COI-5144). A scan of one Mac's transcripts found 146 distinct
rule claims in 30 days and 19 that cited a written home.

[`scripts/seat_rule_claim_guard.py`](../../../../scripts/seat_rule_claim_guard.py) is a
Stop hook that reads the final assistant message the harness hands it as
`last_assistant_message`. The transcript lags the turn, so it is never read. Regexes
and no model: [`scripts/rule_claims.py`](../../../../scripts/rule_claims.py).

## What it decides

* **Blocked once** - a message with a rule phrase (`from now on`, `going forward`,
  `the rule now`, `as the rule`, `standing rule`, `I'll make it the rule`) and no
  commit sha, pull request ref or repo path anywhere in it. The reason asks the seat
  to write the rule into the owning AGENTS.md or skill and cite it, or to reword the
  claim as not a rule.
* **Passes** - a message that cites one of those, a phrase inside code or a `>`
  quote, a continuation the guard itself caused, and a payload with no
  `last_assistant_message`.
* **Not a written home** - a tracker ref such as `COI-4931`. A comment on a record is
  where these rules have been dying.
* **Fails open** on input it cannot read, so a broken guard stops no seat.

## Rollout

`apply-base-claude-settings.py` registers the hook under `Stop` in
`~/.claude/settings.json`, beside any other Stop hook and repointing a copy wired from
another checkout. Hosts converge through the same infrastructure runs as the other
guards.

The same run writes the goose plugin `~/.agents/plugins/agentic-os-guards`, whose
`Stop` hook runs this script
([goose hooks](https://goose-docs.ai/docs/guides/context-engineering/hooks)). goose
sends no `stop_hook_active`, so a block leaves a marker in the session home, and
the next stop or the next prompt clears it.

## The audit

`just rule-claims` prints one JSON line per distinct claim on this host: its date, the
matched sentence, and `cited`, true when its turn named a written home. Nothing else
from a transcript leaves it. It reads each real directory among `~/.claude/projects`,
`~/.claude-seats/projects` and every native session home once, `--root` replaces them,
and `--days` sets the window (30). A citation counts anywhere in the turn, which is
looser than the hook's last-message read, so its uncited count is a floor.

## What it does not stop

A rule stated without one of the phrases, a rule cited but never actually written
there, and a harness that sends no `last_assistant_message`.
