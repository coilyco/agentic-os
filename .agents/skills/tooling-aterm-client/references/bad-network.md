# The bad-network lane

Treehouse is built for agentic dev on spotty outdoor links (COI-3962). `just aterm-client-badnet` measures what a person feels there: the real client against a real daemon, with the link between them made bad on purpose. A seat runs it again after any fix to see whether it held (COI-5890, which restored the COI-3963 baseline without a browser).

## Run it

* `just aterm-client-badnet` - every condition. It builds the daemon from `aterm/`, then runs vitest's `badnet` project, which `pnpm test` never starts.
* `just aterm-client-badnet --conditions clean,loss-5` - a subset. `--budget S` is how long a journey waits for its screen (30), `--cap S` how long a drop may take to recover with no touch before the lane reloads by hand (150), `--aterm BIN` reuses a built daemon.
* Results land in `aterm-client/badnet-out/`: `results-latest.json` (one row per condition and journey) and each run's daemon log. The command exits non-zero only when the clean link fails a journey.
* Run it behind the host's CPU gate on a shared box. A loaded host swells every timing, so read `load_1m` beside a clean run's seconds.

## What runs

* **A throwaway daemon** - the `treehouse` built from `aterm/`, on its own socket under `/tmp/badnet-*`, its own state directory and home, a loopback port, `--tailnet-port ""`. Nothing reaches the default socket or any seat, and it ends every session when it stops (`src/badnet/rig.ts`).
* **Three fixture seats** - Alpha and Beta run `src/badnet/seat.py`, which stands in for claude: bracketed paste on, a claude-shaped transcript, a received log the lane counts. Cards runs `treehouse ask` in a loop and logs each pick.
* **The link** - `src/badnet/link.ts`, a loopback relay between the app and the daemon. It works on writes, not packets, and models what TCP shows an app: latency and jitter each way in order, loss as the retransmit timer it costs (one lost segment waits at least 200 ms, a lost retransmit doubles it), an outage that holds data to the sender's next retransmit after the link returns, and a switch that leaves every open connection silent for good (`switch-reset` resets them). `link.test.ts` tests it on real sockets.
* **The client** - the real app, mounted by `startBedAt(url)` in `src/journeys/bed.ts`, the same bed the mock-daemon journeys use. Its websocket reaches only the link.

## Conditions and journeys

* Shaped: `clean`, `loss-1`, `loss-5`, `loss-15`, `latency-300`, `latency-1000`. Each runs open-seat, read-transcript, send-text, answer-card and page-to-beta and back.
* Drops: `outage-10`, `outage-30`, `outage-60`, `switch`, `switch-reset`. Each runs open-seat, read-transcript, then a send tried during the drop, the recovery with no touch, and recover-transcript.
* Per row: seconds to usable, input lost or duplicated, the false states a sent message showed, bytes and connections on the link, and whether recovery needed a hand reload.

## Known to be out

* **Unlock resume** - the daemon treats loopback as local and never locks it, so a throwaway daemon cannot lock the client. It needs a daemon-side seam (COI-5913).
* **Not a radio** - the link works on TCP writes. Real loss reorders segments, and Android may freeze a backgrounded page.
* **No touch, no layout** - a returning person fires focus events that skip the client's backoff, and jsdom measures nothing. See [app-tests.md](app-tests.md).
* **Fixture seats** - not a captured claude screen, and no image sends.

## Show the lane sees a regression

An older checkout cannot mount under the bed, which postdates the COI-3987 fix and imports files since removed. Mutate the current client instead. In a throwaway worktree make `markDropped` and `markLost` in `src/lib/pending-sends.svelte.ts` return at once, then run `just aterm-client-badnet --conditions outage-10,switch`. The send made during the drop shows `silently_lost: true`, no notice, and a false `unsent` state (COI-5890). With the code as shipped it shows the notice and `silently_lost: false`.
