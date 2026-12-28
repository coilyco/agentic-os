# The daemon mesh

Each host runs its own treehouse daemon, and the daemons link to each other (COI-4540). A seat sends to a seat on another host, gets a reply, and can start a seat there. The director can also clear a stuck one.

## Sending

* `treehouse send name@host`, or `send_message` with the same `to`. `host` is the peer's short or full tailnet name. `name` resolves on that host by the [usual tiers](../../../../docs/aterm-daemon.md).
* A name with no `@host` that no local session answers to is looked for on every linked host, unless `--launch` or `--new` is given, which mean this host. One match sends. Several refuse and list each `name@host`. A seat name or identity that a local seat and a linked host's seat both answer to refuses the same way, since the local seat would otherwise win unseen (COI-5443). `status`, `close`, `drop`, `clear` and `redirect` refuse it too (COI-5521), unless the target carries a host or a ref. A role or harness stays local-first. The check asks each linked host, so a link that does not answer adds up to 3 seconds.
* `host` may be an alias from the operator's own map (COI-6009). `ATERM_HOST_ALIASES`, or `treehouse daemon --host-aliases`, reads comma-separated `alias=host` pairs, such as `lab=rack-1`, so `seat@lab` reaches the daemon `rack-1`, or stays local when `rack-1` is this host. A real host name outranks an alias of the same name, an alias for an unlinked host is refused naming that host, and a malformed pair stops the daemon at start. `treehouse send --dry-run name@host` prints the resolved host and sends nothing.
* `--launch` or `--new` with `name@host` opens the seat on that host. `--seat` (MCP `seat`) picks the harness, for a host that lacks the role's own. A remote launch answers `launching` at once, `--wait` included, and the receipt says where it landed.
* `treehouse agents` and `list_agents` show linked sessions apart, under `remote`, so nothing counts them as this host's.
* Receipts and `notify_idle` notices come back over the link, worded by the sender's own daemon. Those still owed are lost if that daemon restarts, or if no link is up when one is due.

## Reading a screen

`treehouse status name@host`, or `session_status` with the same `to`, reads a linked seat as a local one. **The seat's own daemon redacts token shapes** (Linear keys, Bearer values, JWTs, common vendor keys, named `token=` or `password=` values) to `<REDACTED>` before the screen leaves it. A local status is not redacted. An older daemon on either end has no `mesh-status` and says so.

## Closing and dropping (COI-4917)

`treehouse close name@host`, `treehouse drop name@host`, and `close_session` with the same `to`, reach a linked seat. **Only the operator and the `prod-director` role may**, unlike a local close. The caller's daemon says which asked, and the seat's daemon checks the role again.

* A seat names one it has listed, or gives `name@ref@host`, since names are reused.
* The seat's own daemon applies every close hold: the operator's draft and typing, undelivered messages, and unpushed work unless `--force`. So a stuck seat is `drop`, then `close`.
* An older daemon on the far end has no such frame and refuses it by name.

## Reading a page's answers (COI-5107)

`read_page_store` reaches a page a linked host keeps, by id or `page@host`. The caller's daemon sends the seat's role, and the daemon keeping the page [judges it](page-store.md#who-reads-the-answers). An older daemon on the far end has no `mesh_page_store`, and the refusal names it.

## One machine, one host

Two daemons on one machine show as one host holding both their seats (COI-5053). The case it was built for is a server whose own daemon runs beside another in a k3s pod.

### What says which machine

Each daemon publishes a **node key**: a hash of the kernel's boot id (`/proc/sys/kernel/random/boot_id` on Linux, `kern.bootsessionuuid` on a Mac). A container reads its host's boot id, so a pod and its host match with nothing configured. `/etc/machine-id` was rejected: a plain container often has none, and an image can bake one in, which would join unrelated pods.

**Override it** with `treehouse daemon --node VALUE`, or `ATERM_NODE`. Daemons given the same value group, and a value of its own keeps a daemon apart. Set it on every daemon of the group, since one given a value no longer matches one reading the boot id. It is the way to group what the boot id cannot, such as a container inside a virtual machine and the machine around the VM.

The key is new after a reboot. A daemon that has not answered since shows apart until it does.

The `welcome` carries `node`, and `contained` for a daemon in a container. The mesh handshake carries `node` too.

### What groups

* **One Hosts row**, named for the daemon outside a container, then this device's own, then the shortest name. It counts both daemons' seats and names no seat limit, since a limit is one daemon's.
* **One seat heading** over each daemon's seats. The attached daemon's list comes first, then its neighbor's.
* **Opening** the row opens the attached or picked daemon. The host page opens the other.
* **`list_agents`** and `treehouse agents` mark a linked seat on this machine `same_node`.

### What does not change

The daemons stay two. Each has its own seats, settings, limits and placement weight, and `name@host` still names one of them.

## The stamp

The receiving seat reads `[from <role> <identity>@<host>]`. **The receiving daemon writes it.** `host` is its own name for the peer, from the TLS name it dialed or from `tailscale whois`, never from the message. Role and identity are the sending daemon's word, held to a slug and to characters that cannot close the stamp.

**Messaging grants no authority.** A stamped message is peer input, as a local one is.

## Who links with whom

A daemon with a tailnet port sweeps its online peers every 15 seconds, over the peer list and ports [host discovery](discovery.md) reads. It dials `wss://<peer>:<port>/mesh` for each it trusts:

* a peer it would let attach (an allowed tag, or an untagged device of an allowed owner), and
* a peer named in `--mesh-peers` (env `ATERM_DAEMON_MESH_PEERS`), by short name, full name or `tag:x`.

**One link carries both directions.** A host that can only be dialed, such as a pod behind Tailscale Serve whose tailnet policy lets it open no connection to a laptop, still sends over the link the laptop opened. Name such a tagged peer in the dialer's `--mesh-peers`. The dialed daemon admits the dialer by its own listener rule.

`--mesh off` (env `ATERM_DAEMON_MESH`) neither dials nor accepts.

## What the listener refuses

* a request carrying any `Origin`, so no web page speaks the mesh
* a loopback request that no proxy forwarded
* a process on this host, whether it dials the tailnet address or writes Serve's headers to the loopback port
* a device tailscale cannot name, or one naming this node
* a second link from a device whose first still answers a ping

**The residual.** The mesh admits a device, not a process on it. While a host's daemon holds no link, another process on that admitted device can open one and claim any role and identity under that host's name. It cannot claim another host's. An admitted device can also type a stamped message into a seat, or start one, with no passkey. Claiming to be the director or the operator, it can drop a seat's mail and close it, `--force` included. It can read any seat's visible screen, redacted by shape only, so a secret of another shape, or the tail of one whose start scrolled off, is shown. Claiming a page's role or `prod-director`, it can read that page's answers.

**The owner's stamp is held tighter.** The relaying daemon checks that the owner sent the reply, so the publishing daemon takes `mesh_page_reply` only over a link it dialed. It takes one over an accepted link only from a peer it holds no dialed link to, such as a laptop seen from a pod. There the residual above applies, and a process on that device could type words stamped as the owner's. `mesh_page_director`, sent when a publisher's host has no seat up, holds to the same rule and types only into a director.

## The wire

`treehouse.mesh.v1` is one JSON frame per websocket text message. The dialer sends `mesh_hello`, the listener answers `mesh_welcome`, and then either side sends requests with an `id`, answered by `mesh_reply`:

* `mesh_send` delivers, or launches and holds. The reply carries the message state.
* `mesh_list` answers the host's sessions.
* `mesh_status` answers one session's redacted status.
* `mesh_page_store` answers one page's answer store to a role.
* `mesh_page_remove` removes a page this host keeps whose hosting seat has ended.
* `mesh_page_owner` answers whether this host published a page, and when. `mesh_page_reply` types the owner's [reply](page-store.md#the-reply-box) there, `mesh_page_view` and `mesh_page_views` count and read [page views](page-views.md) there on the same terms, and `mesh_page_director` asks a peer for a live director to take one.
* `hello` and `welcome` carry `features` and `host_kind`, which is how a peer is known to take over [timers](seat-timers.md#when-the-host-is-gone).
* `mesh_close` and `mesh_drop` end a session or discard its mail, for a director or the operator.
* `mesh_redirect` queues one undelivered message from a stuck seat on the sender's host onto a same-role seat here, stamped with its original sender. The receipts then follow `mesh_event` back, forwarded on if that sender is on a third host.
* `mesh_replica_sync` and `mesh_replica_push` move [replica sets](replica.md): notes, widgets and feedback reports. `mesh_feedback_file` fetches one screenshot of a feedback report.
* `mesh_event` is one way: `receipt`, `idle`, `prompt`, `ended` or `expired`.

An unknown frame type answers `error` and leaves the link up, so a later capability, file transfer first, is a new type on this link. Pings every 15 seconds drop a dead link. The code is `aterm/mesh.go` and `aterm/mesh_send.go`.
