# Seat user

A daemon can run every seat as another uid, so a seat cannot read the daemon's own files, `daemon.key` included (COI-4038, for the COI-4035 container proof). It is Linux only and off by default.

## Turning it on

* `treehouse daemon --seat-user UID:GID`, or `ATERM_SEAT_USER=UID:GID` in the daemon's environment. The daemon must run as root, to start a process as another uid, and refuses to start otherwise.
* Root is refused: uid 0 and gid 0 are errors, since a root seat reads everything the split hides.
* On macOS and Windows the flag is an error. Seats there run as the user, per COI-3013.

## What changes

* **A seat** starts with `Credential{uid, gid, groups: [gid]}`, so it keeps none of the daemon's groups. `HOME`, `USER` and `LOGNAME` are the seat user's, read from the passwd entry, else `/` and the number.
* **A terminal** (Kai's login shell) still runs as the daemon. Only seats switch.
* **The socket directory** is 0750 and the socket 0660, group = the seat gid, so the seat can connect and no one else can. Holder sockets, `daemon.key`, the lock and the logs stay 0600 and root-owned.
* **A peer running as the seat uid** has seat standing even when its process left the session tree, by daemonizing or by entering the container another way. `SO_PEERCRED` supplies the uid.

## Showing the seat's view

`--seat-proof "COMMAND"` (`ATERM_SEAT_PROOF`) runs one command as the seat user at start, with a 30 second limit, and logs each output line as `seat proof as UID:GID: ...`. SEAT_PROOF uses it to show `daemon.key` unreadable and the socket reachable.

## Where it lives

`aterm/seat_user.go` (parse, env, proof), `seat_user_linux.go` (credential, root check), `seat_socket.go` (modes), `hold.go` `runHold` (starts the seat), `daemon.go` `serve` (peer uid).
