# Host name

A host's name, such as `kai-server`, is the label every Treehouse client shows for a daemon (COI-3957). Treehouse accounts stores it against the daemon id, so it is the same on every device. It is a label only. The daemon's identity, certificate key, passkeys, socket and seat addresses never read it, so a rename cannot break enrollment or routing. The accounts side, the shape and the routes are in treehouse-servers' `docs/contract-forks.md#names`.

## Where a name comes from

* **Enrollment** - `aterm treehouse enroll --name`, the OS host name when empty, or the provisioned name. No product code names a host.
* **A rename** - from a client's host list, or from a terminal on the host.

## On the host

`aterm host name` prints the name, and `aterm host name kai-server` sets it. A name is 1 to 64 characters with no control characters and no space at either end, and the CLI refuses a bad one before it asks the daemon. A daemon not enrolled with Treehouse says so and names `aterm treehouse enroll`.

The CLI sends `host_name` over the local socket, with a `host_name` member to set and without one to read. Only the local socket may ask: a browser or brokered client is refused and told to rename from the host list. The daemon signs a renewal proof and calls accounts' `POST /v1/daemons/name`, which answers with a fresh certificate carrying the stored name. The daemon writes it over `daemon.cert` and hands it to the broker as `treehouse.reg.cert.v1` at once, so the broker's list shows the new name now. The welcome lists the `host-name` feature, and a CLI talking to an older daemon says it restarts on the new binary.

`brokerLink.reissue` serializes renewal and rename at accounts, so a renewal that began before a rename cannot land after it carrying the old name.

## In a client

A client renames with `POST /v1/daemons/{id}/name` on accounts, using the access token it already holds. The broker learns the name at the daemon's next renewal, within the hour. So the host list shows accounts' name, from accounts' `GET /v1/daemons` by daemon id, over the broker row's `name`, which makes a rename on the phone show on the Mac after a refresh.

## For daemon code

`d.treehouse` holds the broker link once the daemon has a certificate, nil before, and a provisioned daemon sets it late from a goroutine. `certName` reads the name from a certificate already verified. The code is `aterm/host_name.go`.
