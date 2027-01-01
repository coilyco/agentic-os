# Treehouse for the Mac

A windowed Tauri 2 app around the same client bundle the [Android app](android.md) ships (COI-3471). It is built from `aterm-android/`, whose name predates it (COI-3338). It opens at login on a `prod-director` seat and replaces the Portfolio Director kitty launcher as the login item.

**The identity is productName `Treehouse` and bundle id `dev.coilyco.treehouse.desktop`.** The signed CLI wrapper `Treehouse.app` that ships inside the aos formula already holds `dev.coilyco.treehouse`, and macOS privacy grants attach to that id (COI-50), so the windowed app must not take it. `tauri.conf.json` keeps `dev.coilyco.treehouse` for Android, where it is the permanent application id. `tauri.macos.conf.json` is merged over it on macOS only and sets the Mac name and id. The wrapper is untouched. The two bundles share a file name and sit in different folders, the wrapper in the Cellar and the app in `~/Applications`.

**Tauri's `"targets": "all"` does build a macOS target.** `just treehouse-mac-build` produced a 6 MiB arm64 `Treehouse.app` with only the Command Line Tools, no Xcode. No workflow builds the bundle yet. `treehouse-mac.yml` compiles the shell and runs its Rust tests on `macos-15`, which the workflow contract admits on a public repo only, so a Mac is not needed to prove a menu or shell change (COI-5740).

## What it does at launch

`src-tauri/src/desktop.rs` runs before the window exists.

* **It waits up to 30 seconds for the daemon**, since the daemon LaunchAgent and a Login Item start together, then asks `treehouse agents --json` for a live `prod-director`.
* **It opens one headless when there is none**, with `treehouse --headless prod-director`. A live director is never duplicated.
* **It opens the window and injects nothing.** The client names its own host at build time. `treehouse-mac.sh` builds it with `VITE_ATERM_LOCAL_HOST=ws://127.0.0.1:7419/` and `VITE_ATERM_LOCAL_LABEL="this Mac"`, so an empty profile lists `this Mac` first, writes nothing to storage, and rests on that host's seat overview and not on the director's terminal (COI-3518, COI-3476). The director is still kept live for the overview to list.
* **A person's own choices win.** A stored host list is theirs, even an empty one, so a removed `this Mac` stays removed. A last-open host beats the build's, and a profile an older build seeded lists the host once. Only an app build reads the setting, and Android names none.
* **There is no open-this-role setting.** The overview replaced it, since no launch opens a seat (COI-3518).

The loopback daemon accepts the webview's `tauri://localhost` origin, since its origin check reads the host and not the scheme. **A tailnet or Serve-fronted daemon accepts it by exact match**, because that check demands https for every other origin, and a pod behind Serve refused it until COI-3645. **A second target is a saved host**, typed in the host panel and kept on the device, so a cloud target needs no rebuild (COI-3469). Discovery, the broker and a `wss` host work as in any app build.

## Reload

On the Mac, View > Reload (Cmd+R) fires a cancelable `treehouse:reload` window event
(COI-4800). A client that answers it re-reads the open page view, or itself when none is
open. A window whose client never loaded is reloaded by the shell. On Windows, Ctrl+R is
WebView2's own. No Windows menu binds it, which would take it from shell history search.

**Reload never swaps the client.** The app runs the bundle it was installed with, so Cmd+R keeps an old client until `keep-current` installs the staged build (10 minutes idle, COI-6462). The banner's first field is the client sha, which reads `dev` here because the build comes from a git archive (COI-6463).

## Allow Folder Access

The app menu's Allow Folder Access runs `treehouse grant-folders` through the login shell, off the menu's thread because macOS waits on the person for each folder. A dialog then shows the verb's lines, one per folder, and its error when it failed. A second click while one runs does nothing. What the verb does and why: [the folder grant](../../../../docs/treehouse-desktop-grant.md) (COI-5740).

## Commands

**A seat does not run the install or the login swap.** The umbra fs guard refuses a write under `~/Applications`, and a login item is Kai's. The infrastructure `treehouse-mac` role does both, and `just mac-converge apply` in infrastructure runs it outside the session with the real `HOME` (COI-3234). It rebuilds when a path in its `treehouse_mac_trees` setting changed on main, which includes `scripts/treehouse-mac.sh`, or when a newer `aterm-android` release tag exists, and prints `login: changed` or `login: unchanged`.

**An open app no longer blocks the install (COI-3899).** Treehouse is the login item, so it is nearly always open, and from Nov 17 to 28 every converge deferred and the Mac stayed at 0.42.0. Now the converge builds and stages even while the app is open, and a LaunchAgent the role installs runs `update` every 15 minutes. `update` installs at once when the app is closed. When it is open, it waits until there has been no keyboard or mouse input for 10 minutes (`TREEHOUSE_IDLE_AFTER`) and Treehouse is not the app in front. Then it sends SIGTERM, swaps the bundle, and relaunches it in the background. Drafts are kept in localStorage and sessions live in the daemon, so a quit loses neither. It refuses a staged build signed by a different certificate than the installed one, since macOS grants follow the signer (COI-50). It uses SIGTERM and not an Apple event, so it needs no Automation grant. Jev picked this over a Tauri updater feed and an install-at-login swap (p=0.93).

**New source reaches the Mac with no converge (COI-3899).** The LaunchAgent runs `keep-current`, which is `refresh` and then `update`. `refresh` fetches `TREEHOUSE_REPO` and compares the `aterm-android`, `aterm-client` and script tree hashes plus the newest release tag against the last build's stamp. When they moved, it exports the ref, builds, and stages. A build that fails is run once more in the same pass from an empty cargo `target/`, with the old one set aside and put back if that fails too. If that fails too, a macOS notification says so, `built.failed` records the source, and the same source is tried again after an hour (`TREEHOUSE_RETRY_AFTER`), or at once when it moves (COI-4467). The sync keeps each plugin's generated `permissions/` folders, because deleting them under a kept `target/` broke the first build of a release tag cut on already-built source. `Cargo.toml` leaves build tools unstripped, since macOS 27 will not load a stripped macro library and every clean build failed. The converge calls the same verb, so the check has one owner. Jev picked this over a scheduled full converge (p=0.95).

* `just treehouse-mac-test` runs the shell's Rust tests.
* `just treehouse-mac-build` builds the client for the app, builds the bundle, and signs it under the bundle id. The version shown is the newest `aterm-android` release tag, or `TREEHOUSE_VERSION` where the tree has no tags.
* `just treehouse-mac-arch [app]` fails when the built app, or the bundle named, holds a Mach-O with an Intel slice and no arm64 slice, or an `LSRequiresCarbon` key. macOS warns "Support Ending for Intel-based Apps" for the first (COI-3700). The second is Tauri's default plist key, dropped after bundling because it may count as an Intel component, which is unproven (COI-3703). The build runs it before signing. It reads headers and the plist (`scripts/check_app_bundle.py`), so its tests need no Mac, and it checks the bundle and not what the app starts at run time.
* `just treehouse-mac-sign-setup` imports the signing identity from SSM. Run it once, from a session with AWS access.
* `just treehouse-mac-refresh` builds and stages when the source moved, and needs `TREEHOUSE_REPO`.
* `just treehouse-mac-install` copies it to `~/Applications/Treehouse.app`. The role calls it.
* `just treehouse-mac-stage` copies the build to `~/.local/state/treehouse-mac/staged/`. `just treehouse-mac-update` swaps it in under the rule above, prints `update: current`, `update: installed <version>` or `update: waiting, <why>`, and exits 75 while it waits. The role calls both.
* `just treehouse-mac-enclave-sign-in on|off|status` sets [the sign-in switch](kept-session.md#the-mac-switch-coi-5009), off by default.
* `just treehouse-mac-login on` adds Treehouse, then removes Portfolio Director, and takes Treehouse off again if the removal fails, so there is one. `off` reverses both. `status` lists them. The role calls it.

## Not yet

* **The signing identity is COI-50's self-signed certificate** (`Coilyco Code Signing`, in SSM under `/coilysiren/codesign/`), imported once by `just treehouse-mac-sign-setup` into a keychain of its own, so an unattended build needs no AWS session. A rebuild keeps the same designated requirement, which `treehouse-mac.sh build` prints. Every build is signed with the hardened runtime (`--options runtime`) and fails if the flag is missing, so another process of the user cannot inject a library into it (COI-5014). Rotating the certificate expires every grant. With no identity the build fails, and `TREEHOUSE_SIGN_ADHOC=1` allows a throwaway ad-hoc one.
* **The Cargo package is still `aterm-app`**, a code name nobody reads. The executable inside the bundle is `Treehouse` (`mainBinaryName` in `tauri.macos.conf.json`), so the process list says that (COI-3550).
* **The Android build was not re-run** after the `cfg(desktop)` split in `lib.rs`. Its next scheduled run is the check.
