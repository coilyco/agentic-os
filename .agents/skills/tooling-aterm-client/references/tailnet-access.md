# Tailnet access

How [the treehouse daemon](../../../../docs/aterm-daemon.md) decides which device on the tailnet may attach. `tailscale whois` names the peer, and nothing the request says counts.

## Who is admitted

**An untagged device attaches when its owner login is one the daemon admits**: this node's own owner, and each login in `--allow-owners` (env `ATERM_DAEMON_ALLOW_OWNERS`, comma-separated, case-insensitive). A tagged node has no owner of its own, so with none configured no untagged device attaches. **A device tagged `tag:physical` attaches** (`--allow-tags`), and a tagged device claiming an owner's login does not. The passkey gate still applies to every one of them.

**A websocket opens only from the page the listener served, `https://coilyco.dev`, the two app origins, or a sibling node's page**, and the origin must be https. The apps are `https://tauri.localhost` and `tauri://localhost`, in code on the direct listener and behind Serve alike.

**A sibling node's page is admitted when `tailscale whois` admits that node** by the rule above (COI-2537). The origin's name is looked up in `tailscale status --json`, never resolved by DNS, and the address found is judged like a connecting device. Only 443 and a daemon's own ports count (`--tailnet-port` and each `--peer-port`), so another web app on a peer's other port gets nothing. A bare address, a short name, an unknown peer or an unreadable tailnet is refused. **The passkey gate is unchanged**: an origin is not a login, so a page from a sibling still types only after a passkey. A non-browser client can send any `Origin`, and it already passed whois.

## A Serve front is never loopback

**`tailscale serve --bg http://127.0.0.1:7419` puts HTTPS on the node's name at 443.** Serve proxies to the loopback listener, so the socket the daemon sees is the proxy's. Judged as loopback, every device Serve admits would type with no passkey.

**A request with any proxy header counts as proxied**: `X-Forwarded-*`, `Forwarded`, `X-Real-Ip`, `Tailscale-*`. Serve always sets `X-Forwarded-Host` and replaces a client's `X-Forwarded-For`, and a browser on this host sends neither. A local process that fakes one is held to more, never less.

**A proxied request is judged by whois on the peer `X-Forwarded-For` names**, with the admission above. It is refused when whois fails, the peer is not one non-loopback address, the Host is not this node's name (a port is allowed), `X-Forwarded-Host` differs from the Host, or it is a Funnel request. `Tailscale-User-Login` must equal the login whois names. Serve strips a client's copy and sends none for a tagged peer, so a tagged peer with the header, or an untagged one without it, is refused. A proxied request is a remote device and types only after a passkey.

**Unset `forwardedPolicy`, or a node tailscaled will not describe, refuses every proxied request.**

## The direct listener and a replaced binary

**The tailnet listener completes a TLS handshake against itself every 30 seconds and binds again after two failures.** A daemon whose binary an upgrade removed stops instead, and launchd starts the installed build. macOS drops the flows of a process whose file is gone, so every handshake resets (`socket is not connected`, `EOF`) while the listener looks bound.

**The file checked is the one resolved when the daemon started.** The launch path is a Homebrew symlink an upgrade repoints at the new version, so a stat of it passes while the version the process runs is gone. A daemon older than this check needs one restart onto the installed build.

**Host discovery dials each peer on this port**, so the direct listener stays with a Serve front beside it.

**The client tries the direct listener first** (COI-4031). Same-LAN drops on Kai's phone were cut inside the Serve proxy (COI-3981), so a host saved by its bare name is probed on `wss://<name>:7419/` and on Serve at 443 at the same time. The direct path is dialed when it answers first, or within 400 ms of Serve, so a LAN keeps it and a slow link waits on neither (COI-4033). and the saved address and the device key's label stay the Serve one. Three lost redials in a row on the direct path move that connection to Serve for good, which covers COI-3437's failure mode, where the direct listener stops answering while Serve still does.

A browser on this host is the other local peer. It types after an unlock only when the daemon runs with `--loopback-unlock` ([loopback-typing.md](loopback-typing.md)).
