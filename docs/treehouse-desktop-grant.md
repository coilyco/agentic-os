# Treehouse Desktop Folder grant (COI-5738)

**Seats on a Mac are children of the launchd daemon, so macOS asks on behalf of `Treehouse` (`dev.coilyco.treehouse`), and a read of `~/Desktop` hangs until someone clicks Allow on the Mac.** The signed bundle in [aos-cli.md](aos-cli.md) keeps one designated requirement (identifier plus certificate, no build hash) across releases, so the grant is made once. `TeamIdentifier=not set` is what a self-signed certificate looks like and is not a fault. Grant Files and Folders for Desktop only, never Full Disk Access, which would expose Mail, Messages and browser data.

**Proof across upgrades.** A seat on the Mac runs `just treehouse-desktop-proof` before and after each upgrade and the two outputs are compared:

* `designated =>` - the same line both times, with no `cdhash`. After two releases only the `CDHash=` value differs.
* `Signature=adhoc` - absent. Homebrew re-signing ad hoc after install would reset the grant on every upgrade.
* `daemon pid` - the path of the binary the daemon runs. A daemon started before the upgrade keeps the old one until launchd restarts it.
* `desktop read` - `bytes, no prompt`. A hang past 10 seconds means the grant is missing or reset.

Rotating the certificate in SSM `/coilysiren/codesign/aterm-cert` expires the grant, so it is rotated only on purpose.
