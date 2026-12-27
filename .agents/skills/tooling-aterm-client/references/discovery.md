# Host discovery

A served client lists the other tailnet nodes running a treehouse daemon, with no typed name (COI-2494). The `hosts` frame is part of [the daemon's wire contract](../../../../docs/aterm-daemon.md).

## What the daemon answers

**`hosts` lists a peer only if a browser on this node's page could attach to it.** The daemon reads its own `tailscale status --json`, keeps the online macOS and Linux peers, dials each on the tailnet port, or on the port `--peer-port name=port` (env `ATERM_DAEMON_PEER_PORTS`, short or full name) gives that peer, with the websocket this node's served page opens, `Origin` included, and reads the `welcome`. Each answer carries `name`, `host`, `port`, `version` and the peer's [`host_kind`](host-kind.md). Absent, never an error frame: a peer with no daemon, one that refuses this node by `tailscale whois`, one that refuses this node's page, and a different service.

**Discovery grants nothing.** The client dials each listed host itself, so that peer's whois and origin check judge the browser again. A peer admits this node's page when `tailscale whois` admits this node by the rule devices meet, so two nodes of one owner list each other with no per-host setting (COI-2537, [tailnet-access.md](tailnet-access.md)).

**Cost is bounded.** An answer is reused 30 seconds, at most 8 dials run at once, and each gives up after 4 seconds. An empty `--tailnet-port` turns discovery off, and an unreadable tailnet answers `error`, which leaves the connection open. The `Origin` always names this node's own tailnet port, so a peer on another port still allows it by the same entry. The [daemon mesh](mesh.md) sweeps the same peers. The code is `aterm/daemon_hosts.go`.

## What the client does

A seat started with no host picked chooses among these hosts by [placement](placement.md).

`src/lib/discovery.ts` asks every online daemon host it lists, when one answers its probe and again every minute while the page is visible (not the attached host while it is not answering, COI-3842), and `newFoundHosts` merges the reply. A found host has id `found:<address>`, shows `found on tailnet` in the sidebar, and is not stored on the device until saved. A host already listed by address, whether local, saved or found, is not listed twice. The client probes each found host like any other, so one this browser cannot reach shows as not answering.

**One row per daemon (COI-4788).** Routes whose welcome or broker listing names the same daemon id show as one Hosts row, and the folded routes are named on that host's page (`src/lib/machine-rows.ts`). Two answering routes are never joined by name or address: a daemon that sends no `daemon_id` keeps a row per route. **A dead route folds (COI-4933).** One that does not answer never gave an id, so when exactly one identified machine shares its short name it sits on that row as a note with a **Fix** button, which opens its connection check. IP and loopback addresses name nothing.

**Pruning.** A found host is dropped when a refresh got at least one reply, no reply lists it, and its daemon never answered this browser. One that answered once stays, and a refresh where every ask failed drops nothing. **Saving.** The host panel's save button, or typing the found host's name, turns it into a `saved:` host through `storeSavedHosts`. A daemon that predates the frame answers `error`, and the client adds nothing from it.

**Seats on other hosts (COI-4933).** The sidebar and the phone's Seats page list every answering machine's seats under its name (`src/lib/machine-seats.ts`). A direct host's rows are the ones its count probe receives. A machine reached only through the broker is listed on one ticket per machine every half minute, one machine at a time. A brokered channel starts locked and a locked one is refused every read (COI-5387), so each ticket is unlocked with the session first (never a passkey ceremony on the clock). A refusal shows `Locked, so its seats are hidden.` with an Unlock button (Sign in to unlock on a kept sign-in), where any other failure keeps the generic line (COI-5700). Two daemons on one machine share one notice. Such rows carry no asks: a seat at a prompt says `waiting on a prompt`, and opening it attaches that host.

**Running counts.** The attached host's row counts its live session list. Every other online daemon host's row is its last probe, so the client probes each one again every 15 seconds while the page is visible and on every return to the page, and the host being left keeps the count it last showed live (COI-4112). A host that stops answering a count probe goes through the usual check. `src/journeys/two-hosts.dom.test.ts` holds two mock daemons and checks both rows whichever is selected.
