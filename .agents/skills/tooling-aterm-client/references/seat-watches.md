# Seat watches

A seat that waits on a merge or a CI result wakes late when it polls on a timer, and wakes at once when the event itself calls it. `treehouse watch` registers the event with the daemon, which polls it and types one stamped message into the seat when it fires (COI-5990). A [timer](seat-timers.md) stays the fallback for anything with no watch kind.

## The verb

* `treehouse watch add pr-merged OWNER/REPO#N [note...]` fires when the pull request merges, or closes unmerged.
* `treehouse watch add runs-completed OWNER/REPO@SHA [note...]` fires when every workflow run for that full 40 character commit has completed, and names each run's conclusion. No run yet is not completed, since runs register a moment after a push.
* `treehouse watch list` shows every watch on this host, `--json` for machines, with the last reason a source could not be read.
* `treehouse watch cancel <id>` drops one. A seat cancels its own, and the operator or a role that may `drop` a message cancels any.

The note is the step to take, and it comes back with the wake. A seat holds at most 20 watches, each note at most 1 KiB, and only `coilyco` repositories are read.

## What the seat reads

```
[from treehouse watch-1a2b, sent 11:31Z, <1m ago] Your watch watch-1a2b fired, armed 2026-12-27T11:20:00Z. coilyco/agentic-os#1267 merged at 2026-12-27T11:30:00Z, merge commit 36b48e3c. pin the image
Your note: send the image tag
```

It is your own registration coming back, not Kai and not a peer.

## How it fires

The daemon reads each watch every 20 seconds, so a wake lands within a minute of the event. A poll that changed nothing sends the stored ETag and gets a 304, which costs no API quota. A read uses the registering seat's own login (`GH_TOKEN`, `GITHUB_TOKEN`, else `gh auth token`), which `watch add` sends and the daemon keeps in memory only (COI-6180), else a read token from the [GitHub broker](github-token.md). A daemon restart drops the token, so run the same `watch add` again and it refreshes the watch and adds no second one. A token with under 200 calls left is not read until its reset, and the watch list says so.

A fired watch becomes a due timer the daemon arms for itself, so delivery is the seat timers': kept on disk, following the conversation across a reload and typed once. A watch with no event after 7 days wakes the seat with that fact.

## Where it stops

* **Kinds** - GitHub pull request merges and workflow runs. A tracker record changing state and a deploy rolling an image are the next kinds, and the reader interface in `aterm/daemon_watches.go` is where each lands.
* **A watch with no seat token and no App credentials** lists the read failure and fires nothing. Keep a timer beside a watch the work cannot do without.
