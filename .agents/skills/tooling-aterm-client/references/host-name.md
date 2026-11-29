# Host name

A host's name, such as `kai-server`, is the label every Treehouse client shows for a daemon (COI-3957). Treehouse accounts stores it against the daemon id, so it is the same on every device. It is a label only. The daemon's identity, certificate key, passkeys, socket and seat addresses never read it, so a rename cannot break enrollment or routing. The accounts side, the shape and the routes are in treehouse-servers' `docs/contract-forks.md#names`.

## Where a name comes from

* **Enrollment** - `treehouse treehouse enroll --name`, the OS host name when empty, or the provisioned name. No product code names a host.
* **A rename** - from a client's host list, or from a terminal on the host.

## On the host

`treehouse host name` prints the name, and `treehouse host name kai-server` sets it. A name is 1 to 64 characters with no control characters and no space at either end, and the CLI refuses a bad one before it asks the daemon. A daemon not enrolled with Treehouse says so and names `treehouse treehouse enroll`.

The CLI sends `host_name` over the local socket, with a `host_name` member to set and without one to read. Only the local socket may ask: a browser or brokered client is refused and told to rename from the host list. The daemon signs a renewal proof and calls accounts' `POST /v1/daemons/name`, which answers with a fresh certificate carrying the stored name. The daemon writes it over `daemon.cert` and hands it to the broker as `treehouse.reg.cert.v1` at once, so the broker's list shows the new name now. The welcome lists the `host-name` feature, and a CLI talking to an older daemon says it restarts on the new binary.

`brokerLink.reissue` serializes renewal and rename at accounts, so a renewal that began before a rename cannot land after it carrying the old name.

## In a client

Pick a machine of the account in the host list, and Rename sits under its heading, online or offline, on the Mac and Android apps alike (COI-3970). It opens a field holding the current name. Save sends `POST /v1/daemons/{id}/name` to accounts with the access token the window already holds, and the heading and the host row change at once. Escape or Cancel closes it and puts focus back on Rename. A plain session may rename, as it may list, so a read-only device can still rename.

* **Refused** - a bad name is caught before accounts is asked (`host-name.ts`, the contract's `host_name`, counted in characters). A refusal from accounts shows its reason under the field, and the field goes back to the old name. A session accounts ends signs the window out.
* **Which name shows** - each list refresh, every half minute, reads accounts' `GET /v1/daemons` beside the broker's list and shows accounts' name by daemon id. The broker learns a name only at the daemon's next renewal, within the hour, so a rename on the phone shows on the Mac at its next refresh, not an hour later. A list read that started before a rename landed cannot put the old name back. When accounts' list fails, the last names it gave stay, else the broker's.
* **Not here** - a direct host, reached by its tailnet name, has no account name and no Rename.
* **Checked** - `app-brokered.test.ts`, and `just aterm-client-drive` at 1280px and 320px against routed accounts and broker with a virtual passkey.

## For daemon code

`d.treehouse` holds the broker link once the daemon has a certificate, nil before, and a provisioned daemon sets it late from a goroutine. `certName` reads the name from a certificate already verified. The code is `aterm/host_name.go`.
