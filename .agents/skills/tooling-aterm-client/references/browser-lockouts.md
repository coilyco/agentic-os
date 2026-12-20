# Browser lockouts

A role's Playwright profile admits one process at a time, so a second seat of the
role gets `Browser is already in use`. Whether that happens often enough to be
worth fixing is a measurement (COI-1007), and
[`scripts/seat_browser_lockout.py`](../../../../scripts/seat_browser_lockout.py)
takes it.

## What the seat sees

Who holds the profile, under the error. `treehouse browser holders` says since when
and whether that seat is idle. Ask the holder to run `browser_close`, and do not
retry before then.

`playwright_seat_profile.py` writes this into the refused result, so every harness
reads it. goose ignores what a `PostToolUseFailure` hook prints
([goose hooks](https://goose-docs.ai/docs/guides/context-engineering/hooks)). Claude
Code's hook adds it only for a server launched without the wrapper.

## What it records

One line per lockout in `~/.local/state/agentic-os/browser-lockouts.jsonl`, under
the account's home: when, the role, the refused seat, the holder, and how long
the holder kept the profile afterwards. A retry against the same holder is not a
second lockout. A background watch records the end, and gives up after a day.

`just browser-lockouts` prints the last seven days. It says `NOT WIRED` on a host
where the hook is not registered, since an empty log there means nothing.

## Rollout

`apply-base-claude-settings.py` registers it as a `PostToolUseFailure` hook on
`mcp__playwright.*` in `~/.claude/settings.json`, so it arrives with the same
converge as the other seat hooks. A seat already running picks it up at its next
launch. The same script writes the goose plugin `~/.agents/plugins/agentic-os-guards`.

goose's hook carries no error text, so `playwright_seat_profile.py` leaves the
refusal for it under `~/.local/state/agentic-os/browser-refusals`. A goose seat is
counted only for a server launched through that wrapper.

## What it does not count

* Codex seats, which run neither set of hooks.
* The treehouse streamed browser. It takes a temporary profile instead of failing.
* Windows, where Chromium writes no `SingletonLock` symlink.
