# Native notifications in the Mac and Android apps

A coordinator's `notify_kai` reaches the page as a `notify` frame ([web-push.md](web-push.md), [seat-state.md](seat-state.md)). In a browser the page raises a `Notification`. The apps have no web notifications, so the Android app carries Tauri's official notification plugin (COI-3578) and the Mac app its own commands (COI-3517).

## The Mac app

The official plugin's Mac half posts through `NSUserNotificationCenter`, drops the result, and reports permission as always granted. On macOS 27 nothing showed, and Notification Center held no record of the app. So `src-tauri/src/mac_notify.rs` posts through `UNUserNotificationCenter`, on `objc2-user-notifications` (Jev picked this over the plugin's `preview-macos-un` backend, p=1.0).

* **Commands** - `mac_notification_state`, `mac_notification_ask` and `mac_notification_post`, the app's only IPC commands. The page calls them when the app's user agent says Macintosh.
* **Asking** - the system's own prompt, once, under the same rule as below. A refused or failed post is logged to stderr and reported to the page.
* **Click** - the notification's identifier names its seat and page. A click brings the window forward and raises `aterm:notification-tap` on it, and that seat or page opens. A click that launches a quit app opens the app only.
* **In front** - a banner shows with the app in front too, when the page asked for it. It carries no sound, since the page chimes.

## The page, and Android

* **Shell** - `tauri-plugin-notification` is pinned in `aterm-android/src-tauri/Cargo.toml` and registered in `lib.rs`. `capabilities/default.json` grants only `is-permission-granted`, `request-permission`, `notify`, `get-active`, `register-listener` and `remove-listener`.
* **Page** - `aterm-client/src/lib/native-notify.ts` reaches the plugin through `window.__TAURI__.core` (`withGlobalTauri`), so no npm package is added. `handleNotify` in `push.svelte.ts` plays the chime, then shows the system notification only while the person is not on that seat and the system allows it.
* **Asking** - the page asks the system once ever, with `aterm.notifyAsked.v1` marking that it did, because Android reports a first no as never asked and the prompt came back on every launch. It asks only with a host attached, the page on screen, and no composer showing (no seat or launch form open), since the prompt is a system dialog that covers the page and eats taps. A person who said no is not asked again from here, and the chime still plays.
* **Small icon** - on Android the notification names `ic_stat_treehouse`, a flat white canopy in `aterm-android/src-tauri/icons/android/drawable-*`, which `scripts/aterm-android-icons.sh` writes from the client's canopy and the build copies into `res/` with the launcher icons. Without it the plugin falls back to Android's circled "i" (COI-3613).
* **Tap** - on Android a tap on a plain notification comes back as the plugin's `actionPerformed` event, but with no notification or extras in it: the plugin never fills `sourceJson` (checked in 2.7.0, 2.8.0 and 2.8.1, and seen on the emulator as `{actionId: "tap"}`). The page therefore gives each seat its own notification id, records what it raised in `aterm.notified.v1`, and on a tap asks the plugin what still shows (`get_active`). The newest raised notification that is gone is the one tapped, and that seat opens. Swiping away a newer notification and then tapping an older one can open the wrong seat.

## Where a ping lives (COI-6385)

A `notify` frame is sent once and the daemon keeps no copy, so a ping lives in three places: the system's own notification list (Notification Center, the Android shade, the browser's push tray), `app.notify` which holds only the latest, and, since COI-6385, the per-device list in `aterm.notices.v1` that the Seats page shows under Waiting on you. A client not attached at that moment holds nothing, and the system list is then the only copy.

A daemon that lists `notify_replay` (COI-6389) keeps each ping with a `session` for 7 days, newest 50, and sends every unseen one again, oldest first, as `notify` with `replay: true` when a client subscribes. The client lists a replay and makes no sound or banner. Opening or clearing a kept note sends `notice_seen` with `notify_id`, the daemon marks it seen for every device and answers `unseen`, and other attached clients get the same frame with no id, which empties their lists. A note put away while that daemon is out of reach waits in `aterm.notices-seen.v1` and is sent when it attaches, so a replay never lists it again.

## The Notifications page (COI-6416)

Every `notify` this device hears, live or replayed, is kept in `aterm.pushlog.v1` for 7 days (newest 200, one row per ping id) and listed on the Notifications page at `#/notifications`. A ping that asks something of Kai carries `needs` (and `deadline`, `link`) from the daemon and sits under "Needs you" until she opens it, marks it done, or the page it names stops waiting. Everything else is FYI. A daemon that lists `notify_log` is asked for its whole kept history on attach (`pings` newest first, `seen` ids), so pings sent while this device was away are listed and an ask cleared on another device closes here. A tap on any ping (service worker, Mac, Android, the in-app toast) opens `#/notifications/<ping id>` scrolled to that row, never a bare seat. The Web Push payload names the ping in `note`, and Android's `aterm.notified.v1` record keeps it beside the seat. A Mac tap carries only the seat and page, so the page lands on the newest row from that seat, as it does for a daemon that sends no `note`.

**A `notify` with `quiet: true` is FYI the daemon pushed nowhere (COI-6371).** The client lists it on the Notifications page and does nothing else: no chime, no system notice, no toast, no row under Waiting on you. A ping without `quiet` is one that needs her or was asked for, and `needs` marks a Needs-you row.

## Not verified

* The Mac app showing a banner, and a click opening its seat. The commands compile and their parsing is tested, and nothing has posted on a real desktop. An ad-hoc build resets macOS privacy grants (COI-3477).
* A phone. The Android check is on the emulator rig, with `POST_NOTIFICATIONS` granted through the prompt.

## Supply chain

The plugin is `tauri-apps/plugins-workspace`, owner `tauri-bot`. It adds `notify-rust` and `mac-notification-sys` (owner `hoodie`, 2015 and 2017) for desktop, and `zbus` 6 with `zbus_utils` and `zruntime` (owner `zeenix`, `z-galaxy` org) for Linux. None is compiled into the Android build.
