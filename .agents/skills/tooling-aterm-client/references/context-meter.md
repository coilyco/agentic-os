# The context meter

A claude, codex or goose seat shows a context-token count in the Info block of its sidebar, under
the settings. The header carries no token count and no
state chip (COI-4150). The seat list keeps its own state words and the limited
state of COI-4036. Kai named it as an exception to the web
client freeze on 2026-10-04 (agentic-os PR 1818), so the freeze holds for
everything else.

## What it shows

`<count> tokens`, and `// <n>% of <window>` only where the source knows the
model's window. A small count in a large window reads `<1%`, never `0%`. No
reading yet reads "Not read yet", since a bare `0` would claim an empty context.

## Where the daemon reads it

`sessionView.context` carries `tokens`, `window` and `source`, refreshed every
4 seconds, pushed on the `sessions` channel when a reading moves, and advertised
as the `context` welcome feature. `aterm/context.go` owns it.

* **claude** - the latest main-thread assistant line in the transcript the ledger
  finds, summing fresh, cached and newly cached input plus output. A subagent
  line and a synthetic line are skipped. The transcript records no window, so
  `window` is set only when the launch argv has `--model ...[1m]`. A seat launched
  without `--session-id` has no transcript to find and shows no pill.
* **codex** - the latest `token_count` event with an info block in the rollout,
  `last_token_usage.total_tokens` over `model_context_window`.
* **goose** - the session row's `total_tokens`, which is its latest request's. `window` is set only where goose recorded a `context_limit`, and goose 1.63.0 records none for a model LiteLLM serves, so the count shows alone.
* **every other seat** - no source, so it reads "Not read yet". The Agent Proxy
  source went with its retirement (COI-4982).

Only the last 2 MB of a transcript is read, and only when its size or time moved. goose is read by query, when its database or write-ahead log moved.
A failed round keeps the last reading and logs once.

## The seam

`contextSource` in `aterm/context.go` is the next harness's reader. The client
reads `Session.context` and nothing else, so a new source needs no client change.
