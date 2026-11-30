# The bad-network harness

Kai found Treehouse exhausting on a spotty outdoor link (COI-3962). `just aterm-client-badnet` measures that: it runs her journeys through the real built client and a real daemon, with the link between them made bad on purpose, and records what a person would feel. A seat runs it again after every fix (COI-3963).

## Run it

* `just aterm-client-badnet` - every condition at a desktop width (1280x800) and an Android width (412x915, touch). About 40 minutes, most of it outages waiting out their length.
* `just aterm-client-badnet --conditions clean,loss-5 --viewports android` - a subset. `--cap 150` is how long a drop may take to recover with no touch before the harness reloads by hand.
* Results land in `aterm-client/badnet-out/`: `results-latest.json` (one row per journey, condition and viewport), a screenshot of each run's last screen, and each run's daemon log.
* It exits non-zero only when the clean link fails a journey that is not a reported quirk. A reported quirk (`KNOWN` in the driver, today COI-3964) stays red until its fix lands, and the run prints a line when one goes green.

## What runs

* **A throwaway daemon** - the `treehouse` built from `aterm/`, on its own socket under `/tmp/badnet-*`, its own state directory, home and loopback port, `--tailnet-port ""`, serving `aterm-client/dist`. Nothing reaches the default socket or Kai's seats, and it ends every session when it stops.
* **Three fixture seats** - Alpha and Beta run `badnet_seat.py`, which stands in for claude: bracketed paste on, a pasted image path recorded as `[Image #N]` as claude records it, one prompt and one reply per message in a claude-shaped transcript, and a received log the harness counts. Cards runs `treehouse ask` in a loop and logs each pick. An idle seat draws nothing, as an idle claude does, since output reads as busy to the client.
* **The link** - `badnet_link.py`, a loopback relay between the browser and the daemon. macOS shapes traffic only as root, so it works on writes, not packets, and models what TCP shows an app.
  * **Latency and jitter** each way, in order.
  * **Loss** as the retransmit timer it costs: a write of n segments loses one with probability 1-(1-p)^n, waits a timer (at least 200 ms, more on a slow link), and a lost retransmit doubles it. A quiet interactive flow has no duplicate acks behind a loss, so the timer is the cost.
  * **An outage** holds everything. Held data arrives at the sender's next retransmit after the link returns (0.2 s, doubling), so a long outage costs more than its length. A connection opened during one waits for its SYN retry.
  * **A switch** is a new address: every open connection goes silent for good, with no close, and new ones work after 3 s. `switch-reset` resets the old ones instead.
* **The driver** - `badnet_drive.py`, Playwright Chromium. Bytes are counted at the link and frames by type from Chromium's own view of the websocket.

## Conditions

* `clean`, `loss-1`, `loss-5`, `loss-15` (40 ms each way, 10 ms jitter), `latency-300` (100 ms jitter), `latency-1000` (300 ms jitter).
* `outage-10`, `outage-30`, `outage-60`, `switch`, `switch-reset` - a clean link that drops after the seat is open.

## Journeys and what each records

* **open-seat** - a cold page load to the seat's terminal on screen and the composer usable. Its seconds step by the 0.25s poll and grow with host load, so compare clean links on `first_output_s` (the first terminal output frame) beside `load_1m`. `timeline` lists every request, socket and frame in order.
* **read-transcript** - the seat's transcript showing its seeded reply.
* **send-text, send-image-and-words, send-image-only** - from Send to the seat's received log, then to the pending entry settling. Lost, duplicated, and every false state the entry showed for a message the seat had taken (`queued`, `unsent`).
* **answer-card** - the card on screen, then the pick in the seat's log. Lost or duplicated picks.
* **page-to-beta, page-to-alpha** - the other seat's own words on screen.
* **recover-*** - for a drop: when the client first shows it is broken, a message typed meanwhile (taken, refused with "Not sent", kept as a draft, or silently lost), the time from the link returning to the seat being usable with no touch, and whether a hand reload was needed.

## What it cannot tell you

* **Not a radio.** The link works on TCP writes. Real loss reorders segments, a real switch may surface as an error on the phone rather than silence, and Android may freeze a backgrounded page. Both switch shapes are measured for that reason.
* **No touch.** A person returning to the app fires focus and visibility events that skip the client's backoff. The recover journeys measure the client left alone, which is the worst case.
* **Chromium only**, and Android width is an emulated viewport, not the Treehouse app. The Android emulator lane ([android-emulator-lane.md](android-emulator-lane.md)) is the device-side check.
* **Fixture seats.** The image transcript shape follows Kai's report on COI-3964, not a captured claude file.

## Same LAN, and watching a real phone (COI-3981)

* `lan-stall-3`, `lan-stall-6`, `lan-stall-12` - a Busy seat streams about 100 KB/s while the link stops reading, so backpressure reaches the daemon, whose every write to a client has a 5 s deadline. The run records which side closed each connection.
* `lan-soak` - a clean link left alone for 6 minutes, logging every moment the page reads as not connected.
* `two-hosts-slow`, `two-hosts-lossy`, `two-hosts-dead` - the soak, with a second saved host behind a bad link, as a Mac sees a relayed peer.
* `just aterm-conn-watch --peer <device tailnet name>` - read only, on the host. It waits for that device to reach the daemon, then logs each of its connections' open and close every second for 10 minutes, with the daemon's reconnect lines, into `~/Library/Logs/aterm-conn-watch.log`. Up to 3 captures in 24 hours. Neither the daemon nor the client logs a websocket close yet, so this is the record of a real drop.
