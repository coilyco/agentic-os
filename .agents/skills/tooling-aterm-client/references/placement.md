# Placement

A seat started with no host picked lands on a host that can run it (COI-4101). The start panel's first buttons, **Start on claude, any host**, do it. **Or only on <host>** keeps the old launch pinned to the attached host. Nobody has to pick a host first. Pinning is still there for anyone who wants it.

## The rule

The client ranks every listed host, then tries them in order.

1. **Hosts that cannot take the seat are passed, with the reason.** That covers a host that is not answering, one still being checked, the attached host while its link is down, a brokered host other than the attached one (accounts unlocks only that connection), the dev mock, any host whose weight is 0, and, for a send from a seat, any host whose [role list](seat-limit.md#role-list) leaves the role out (COI-6103).
2. **A higher weight goes first.** Each daemon sets its own weight.
3. **Then the host with the fewest running seats.** The attached host counts its live seats. Any other host counts the sessions its probe saw.
4. **Then the host name**, so the order is the same every time.

The client attaches to the first host, waits for its session list, and sends the ordinary `launch`. A refusal moves on to the next host, and so does no answer within 20 seconds. A refusal can be a role or harness that host's roster lacks, or a guard on a locked device. The first `launched` ends it. Once every host has passed, the start panel names each host and its reason, for example `No host could start eng-platform. kai-server: not answering, the tailnet did not answer.`

**Each host owns its own weight.** No host name appears anywhere in the rule. `treehouse daemon --placement N`, or `ATERM_DAEMON_PLACEMENT`, sets a whole number from 0 to 100, and 0 means the host never takes a seat started with no host. When it is unset, an ephemeral [host kind](host-kind.md) gets 0, because its work ends with it, and every other kind gets 1. The `welcome` carries `placement` and the feature `placement`, and it sends 0 too. A daemon that predates the feature counts as 1, so an older host still takes seats. The setting belongs with the rest of that host's daemon environment, so a fleet-wide preference goes out through the same rollout as the daemon's other flags.

## From a seat

`treehouse send --new` and `--launch` with no `@host` follow the same rule (COI-4750). The sender's daemon ranks itself and its linked hosts, and a peer opens the seat over the mesh. `--launch` first delivers to a live seat of the role, here or on a linked host. A peer's refusal moves on to the next host. A launch that goes unanswered does not, so it is never opened twice. `role@host` pins it, this host included.

## Where it shows

While it runs, the start panel says which host it is trying. The new seat opens when it is listed, as any launch does ([launch-follow](architecture.md)). The seat then shows a line naming its host, `Started eng-platform on birch.`, because the seat header carries no host name of its own.

**Starting with nothing attached.** The client keeps the last roster it read on this device (`aterm.known-roles.v1`). The Start a seat list therefore shows even when no host is attached, such as when the host last opened is down. A device that has never read a roster still has to open a host once.

## Not yet

* **A brokered host that is not attached is passed.** Placing on it needs a second unlocked broker channel. That is tracked in COI-4114.

The code is `src/lib/placement.ts` (ranking), `startAnywhere` in `src/lib/app.svelte.ts` (the attempts), and `aterm/placement.go` (the weight, and a seat's placed send).
