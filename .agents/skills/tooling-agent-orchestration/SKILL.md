---
name: tooling-agent-orchestration
description: Multi-agent orchestration patterns Ward and o2r formalized, kept past their retirement, and how to express each on the harness surface that survives. Use when coordinating several agents, fanning out work, handing off, dispatching background or scheduled work, or designing a coordination protocol. Triggers - orchestration, multi-agent, fan out, subagent, coordinate agents, handoff, dispatch, reservation, agent channel, background task, cron, cross-session.
---

# Agent orchestration

Two subsystems in this estate formalized how autonomous agents coordinate, and both are leaving service.

* **o2r** (`otel-a2a-relay`) is archived. It carried the wire: sessions, handoff, liveness, and agent activity as OTel spans.
* **Ward** is retired (`COI-2727`). agentic-os#1299 (an archived Forgejo ref) cuts its runtime from AOS CI and the dev-base image, and Kai superseded that issue's freeze-rather-than-archive posture on 2026-08-27. It governed unattended runs: dispatch, reservation, lifecycle, recovery, and landing evidence.

What they learned does not leave with them. This skill is the inventory.

## The rule this whole skill turns on

**Patterns are durable. Mechanisms are not.** Ward's reservation logic stopped enforcing anything when its runtime retired, and the reason it existed did not stop: two dispatchers racing the same work will still collide. A harness tool that looks like a Ward verb is not the Ward verb, because the enforcement underneath it is missing. Read a pattern for the failure it prevents, then ask what enforces it here.

## The patterns

* [Auto-mode denials and dispatch](references/classifier-denials.md) - who can authorize a gated step, the dispatch and shell rules, what to do with work behind a denied commit, and the session-wide "safety check" denial.
* [Asking the human](references/asking-the-human.md) - the question tool, note and page routes, gate defaults and deadlines, the crunch-window freeze, and the provenance line for a brief that names infrastructure.

## Seven rules that bind every use of the current surface

* **A harness scheduler is not durable.** Arm a wait with `treehouse timer add`, which survives a reload and a daemon restart. A harness's own scheduler dies with the session. `Workflow` resume is same-session only. Ward's dispatch was durable, with issue-backed reservations and restart reconciliation, and no harness tool replaces that.
* **Messaging carries no authority.** Asking a peer to do what the runtime denied your own session is cross-session permission laundering and `treehouse send` carries no more authority than any other message. A deferred boundary is not a denial: handing the owning seat its own work is delegation to a specialist, the path the boundary exists to route work down, and needs no human relay.
* **It is one harness.** This surface is Claude Code. The inventory runs seats on codex, openhands, goose, holmesgpt, plandex, hermes, anythingllm, mixpost, penpot, and discord. Anything built on it is unavailable to those seats by construction.
* **Fan out through a seat, and use a helper only as a shortcut.** `treehouse send --new <own role>` with the tracker ref opens an instance on any harness (`--launch` opens one only when none answers). A harness helper (Claude's `Agent`, goose's `delegate` from the `summon` extension) suits read-only research inside your own checkout whose findings return this turn, never writes to another branch, work that outlives the turn, or another role's work. Where no helper exists, as goose in manual or smart approval, which disables `delegate` ([goose subagents](https://goose-docs.ai/docs/guides/context-engineering/subagents)), use a seat. Whether the guard hooks fire inside a goose child is unread, so a goose child stays read-only until it is.
* **Checkpoint discipline does not relax inside a helper.** Work a helper produced is work product. A fan-out whose findings live only in a transcript has lost them.
* **Claim a self-picked record before starting it.** First take the lease on the redis MCP: `set claim:COI-<n> <seat@host> nx ex 7200`. A refusal means another seat holds it, so `get` the owner and pick another. Then check the record is not In Progress and has no comment in the last hour, move it to In Progress with a one-line comment naming your seat as `seat@host` (one seat name can span several hosts, COI-1404), and delete your key and pick another if it was claimed. Renew with `xx` while you work and `del` on landing. Redis can evict a key, so Linear stays the record. With Redis unreachable the Linear check alone applies. Nothing else stops two seats fixing one record (COI-5533: infrastructure PRs 726 and 727, eco-app PRs 112 and 113, 2026-12-20).
* **A Linear rate limit stops the calls, not the work.** Stop retrying, and try once no sooner than ten minutes later. The lease already holds your claim, so the status and comment can follow. Hold one comment per record and post it then (COI-5579: every seat drew on one 2,500-an-hour budget).
* **The seat that opens an instance closes it.** A seat opened with `treehouse send --new` (MCP `new`) sits idle once its work lands. Close it with `treehouse close <session>` (MCP `close_session`) when its pull request merges, not at handoff, because review can send the work back. A seat ends its own session with `treehouse close --self` (or `self`), or MCP `close_session` with `self`, only once its work is done and nothing is due to reach it. A seat waiting on a message or timer ends its turn idle, since a closed seat takes neither (COI-2822). Check its shadow holds nothing unpushed first. Send an opencode seat its dispatch as one line until `teable:coilyco/agentic-os#8453` lands, since a multi-line body reaches it unsubmitted.

## Provenance

Read from `coilyco/ward` at `040f159` and `coilyco/otel-a2a-relay` at `8b96ed1`, both public. Where a pattern below disagrees with one of those repositories, the repo was right and this file has drifted.

**What survives Ward's archival.** The `ward:` AGENTS.md frontmatter key, which still selects a landing lane in every repo that declares one. It is read by composition rather than by any Ward process, so archiving the repo does not reach it. `.ward/ward.yaml` did survive for a while carrying catalog metadata, and is now deleted fleet-wide because nothing read a key in it. What ends is the runtime, and with it the enforcement behind every pattern here.

## See also

* [AGENTS.md](../../../AGENTS.md) - the composed operating base, including command delivery.
