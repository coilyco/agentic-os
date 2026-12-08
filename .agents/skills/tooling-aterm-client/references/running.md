# Running the treehouse client

The window onto treehouse agent sessions, for the web, Android, and the Mac. Sessions run on a host under the treehouse daemon in [`aterm/`](../../../../aterm), beside `aterm-client/`. This client attaches to them.

## What it does

* Hosts, running sessions, and roles to start sit as tabs in a sidebar. Every session is its own tab with its harness named, so instances of one role on different harnesses sit as peers.
* Each session's terminal renders in xterm.js, with messages from other seats marked in the sender's colour.
* A messages panel lists what each seat sent and received, and whether it was typed in, queued, held, or bounced.

It talks `aterm.daemon.v1` to the treehouse daemon's loopback websocket, so "this Mac" is the real thing. MCP Apps views and the shared browser are designed but not built yet. See [features.md](features.md).

## Alt-tab use

Made for tabbing out of a game to answer seats. The window title says who is waiting and a waiting seat gets a "?" or dot and a faint tint in the sidebar, but tabbing in leaves you on the seat you were on. Open a waiting seat with a click, and a number key answers its card.

From another machine on the tailnet, such as a gaming PC: open `https://<mac tailnet name>:7419/` and install it as an app for its own alt-tab entry and taskbar badge. The daemon serves it over HTTPS and admits only your own devices, by `tailscale whois`.

## Running it

```sh
just aterm-client-install
just aterm-client-dev    # http://localhost:5173
just aterm-client-gate   # check, test, build
just aterm-client-drive  # headless browser against the dev Mock host, 1280px and 320px
just aterm-client-drive-hops  # a mock daemon that breaks each hop, and the connection check
just aterm-client-badnet  # the built client and a throwaway daemon on a bad link
just aterm-client-embed  # stage the build for the treehouse binary
```

In dev, "this Mac" needs `treehouse daemon` running (any `treehouse` launch starts it), and `VITE_ATERM_DAEMON_WS` points the client at another port. A build dials the origin that served it, so a daemon serving `dist/` needs no configuration, and the host tab names that machine. In dev only, the Mock host is scripted and needs nothing. A build has no Mock host. See [architecture.md](architecture.md).

## License

MIT.

## See also

* [SKILL.md](../SKILL.md) - the rules for changing the client.
* [features.md](features.md) - what ships today.

`just aterm-test` runs the Go side, and fails if a test reaches into a real home folder
([go-test-homes.md](go-test-homes.md)). A slow test is read against
[go-test-waits.md](go-test-waits.md).
