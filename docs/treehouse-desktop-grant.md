# Treehouse folder grant (COI-5738)

**A seat on a Mac reads `~/Desktop`, `~/Documents` and `~/Downloads` only after a one-time Files and Folders grant to the Treehouse bundle (`dev.coilyco.treehouse`).** The signed bundle in [aos-cli.md](aos-cli.md) keeps one designated requirement (identifier plus certificate, no build hash) across releases, so the grant survives upgrades. `TeamIdentifier=not set` is what a self-signed certificate looks like and is not a fault. Never grant Full Disk Access, which would expose Mail, Messages and browser data.

**Nothing ever asks until the bundle's own code reads the folder.** A seat's `ls`, `head` and `find` are Apple platform binaries, and macOS logs `Platform binary prompting is 'Deny'` and `Policy disallows prompt` for them. The read fails with `Operation not permitted`, no alert is raised, and no row appears under Privacy & Security, Files and Folders. Answering a prompt is a different act from reading under a grant: once a row exists for the responsible bundle, a seat's platform-binary children read through it.

**`treehouse grant-folders` raises the three prompts.** It re-launches the bundle through LaunchServices (`open -n -W`), so macOS attributes the reads to `dev.coilyco.treehouse` and not to the shell, seat or terminal that ran the verb. The bundle's Go code then lists each folder and reads one byte of its first plain file, and macOS asks once per folder, with the text in the bundle's `NS*FolderUsageDescription` keys. Allow all three. The verb prints `allowed`, `denied`, `no answer` or `missing` per folder and exits 1 unless all are allowed.

* **A denial with no alert** is a stored Don't Allow, which macOS never asks again. Reset it with `tccutil reset SystemPolicyDesktopFolder dev.coilyco.treehouse`, and `SystemPolicyDocumentsFolder` or `SystemPolicyDownloadsFolder` for the others, then run the verb again.
* **Run it from any shell, or from the Treehouse app's menu, Allow Folder Access.** The alert names Treehouse, never the terminal, because of the re-launch.

**Proof across upgrades.** A seat on the Mac runs `just treehouse-desktop-proof` before and after each upgrade and the outputs are compared:

* `designated =>` - the same line each time, with no `cdhash`. After two releases only the `CDHash=` value differs.
* `Signature=adhoc` - absent. Homebrew re-signing ad hoc after install would reset the grant on every upgrade.
* `daemon pid` - the binary the daemon runs. A daemon started before the upgrade keeps the old one until launchd restarts it.
* `Desktop`, `Documents`, `Downloads` - each `ls ok, read N bytes, no prompt`. A hang past 10 seconds or `exit 1` means the grant is missing or reset.

Rotating the certificate in SSM `/coilysiren/codesign/aterm-cert` expires the grant, so it is rotated only on purpose.
