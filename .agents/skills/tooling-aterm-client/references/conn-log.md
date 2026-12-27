# Connection log

Every close of a client's websocket lands in the daemon log, from both sides, so a drop can be named after the fact: which socket, who closed it, the code, and how long it lived (COI-3990). It exists because Kai's same-LAN drops left no record of why (COI-3981).

## The daemon's line

The daemon writes one line per close of a web client's socket, its own closes included. Unix-socket CLI connections are left out.

```
websocket closed: socket=main device=pixel-9 closer=client code=1001 reason="" lived=4m12.3s
```

* **socket** - the client names it in its `hello`: `main`, `probe` or `discovery`. An older client names none and reads `unnamed`.
* **device** - the tailnet device's short name from the `tailscale whois` that admitted it, never an address or tailnet suffix. A browser on the daemon's host reads `this-host`, and a broker channel reads `brokered`.
* **closer** - who ended it:
  * `client` - a close frame arrived, with its `code` and `reason`.
  * `daemon` - the daemon ended it, with its `reason`: a write past the 5s deadline, a failed write, a full outbox (a stalled reader), a bad hello, or the listener stopping.
  * `broker` - the Treehouse broker closed the channel, or its link ended.
  * `network` - the read ended with no close frame. The device, its OS, or something on the path dropped it, and `error` is what the read saw.

## The client's report

A drop is easiest to explain from the device that saw it. `src/lib/conn-log.ts` keeps the last 64 entries in `localStorage`, so a reload keeps them too. Client Sentry stays crashes-only (`crash.ts`), so the report goes here instead.

* **close** - the main socket's every close, and a probe or discovery socket's only when it failed. A probe that answered is routine, and the daemon's line already has it. Each entry carries `closer` (`client` when the page closed it, with the reason, such as `no reply in 8s`, recorded the moment it gives up with `code` 0, since a silent socket's close event may never come), `code`, `clean`, `lived_ms`, and `host` (the first label of the host, or `address` for an IP).
* **state** - what the person saw: `reconnecting, attempt N`, `reconnected`, `resting`, and `closed: <reason>`.
* **shown states** (COI-3996) - recorded when each starts, and again with `, ended` when it stops being on screen: `stale transcript` (the transcript view's "Host not answering" button), `send not in the transcript yet` (a pending send's warning), and `host not answering` or `host refused` (a sidebar host row whose check failed). A transcript state ends when the person leaves the view too. A reload while one is on records no end, and a host reached through the broker reads `offline` and is not recorded.

On a welcome listing `conn-log`, and again just after a shown state starts or ends on a live link, the client sends `conn_log` with the buffer, and the daemon answers `conn_logged` with the same `id`. The client drops exactly what it sent once that reply arrives, so a drop mid-post keeps the entries for the next welcome. The daemon writes one line per entry:

```
client reported: device=pixel-9 at=2026-11-29T04:00:00.000Z event=close socket=main host="kais-macbook-pro" closer=remote code=1006 clean=false lived=1m1.2s
```

`at` is the device's clock. The daemon quotes every client string and writes at most 64 entries a frame and 256 a connection, since a device still locked may post too.

## Reading it

On the Mac, `grep -E 'websocket closed|client reported' ~/Library/Logs/aterm-daemon.log`. A drop on a fixed period shows as `closer` and `lived` repeating, from both sides.
