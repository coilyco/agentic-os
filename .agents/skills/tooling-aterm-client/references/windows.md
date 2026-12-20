# Treehouse for Windows

The same Tauri project as [the Mac app](desktop.md) and the Android app, built for x86_64 Windows with a per-user NSIS installer (COI-4740). There is no daemon on a Windows machine, so it reaches seats by signing in at accounts and going through the [broker](treehouse-broker.md).

**Installer** - `Treehouse-setup.exe` on the [`treehouse-windows` release](https://github.com/coilyco/agentic-os/releases/tag/treehouse-windows). It is not code signed, so SmartScreen warns on a first install.

## What differs from the Mac

* **Sign-in** - the plugin opens the default browser. The return, `dev.coilyco.treehouse:/signin`, is a URL scheme the installer registers (`src-tauri/windows/hooks.nsh`). Windows starts the app again with the address, and the single-instance plugin hands it to the running one. A closed app reads it from its own arguments at start.
* **Kept sign-in** - the refresh token rests in Windows Credential Manager, so a relaunch reads seats at once and typing asks for a sign-in ([kept-session.md](kept-session.md), COI-4742).
* **No seat is opened** - the Mac keeps a director live on its own daemon. Windows has none.
* **Open at sign-in** - off until chosen, asked once on first run and kept in Settings (COI-5626).
  `tauri-plugin-autostart` writes the `Treehouse` value under `HKCU\...\Run`, which Tauri's
  uninstaller removes. The client shows it only where the plugin answers.
* **The origin** is `https://tauri.localhost`, as on Android, so accounts and the broker need no change. `desktop.rs` asks for it, since a window built in code defaults to `http`.

## Crash reports

A first-run choice with nothing pre-selected, kept in Settings (COI-5644). Nothing leaves
without a yes. A panic or a cut-off run waits in `logs\report`, and the next start's page
takes it and sends it through the bundled client's Sentry, scrubbed of hosts, queries and
home folder names. A crash before the page loads stays in the log. A cut-off run may be a
logoff, so it is sent as information and not as a crash. A build with no
`TREEHOUSE_APP_SENTRY_DSN` secret asks nothing and sends nothing.

## Build and update

The [`treehouse-windows` workflow](../../../../.github/workflows/treehouse-windows.yml) builds on a GitHub-hosted Windows runner, since the repository is public. A push to main publishes. The version is the newest `aterm-android` tag's major.minor with the run number as the patch.

The app checks `latest.json` on that release and installs in passive mode, which restarts it. A waiting release installs at launch. An open app checks every 15 minutes and installs after 10 minutes with no input, when Treehouse is not in front, the Mac's rule. Jev picked it over idle alone and over asking (p=0.83). An update is verified against the public key in `tauri.windows.conf.json`, and the private half is the `TAURI_SIGNING_PRIVATE_KEY` Actions secret. Jev picked the Tauri updater over a scheduled download and a local build (p=0.90).

## Not checked

Nothing here has run on a Windows machine yet: the install, the scheme, the sign-in and an update.

**Why it ended** is in `%LOCALAPPDATA%\Treehouse\logs\treehouse.log` (COI-5566),
one rotation at 256 KB. It has start, sign-in return, window close, panic, update
install and exit lines, in UTC. A killed or crashed run cannot write its own, so
the next start says the previous one was cut off. A Windows logoff may read the
same way.

**Downloaded installers** stay in `%TEMP%\Treehouse-<version>-updater-*` after an
install. The app removes those at or below its own version, at launch and at each
update check (COI-5627).
