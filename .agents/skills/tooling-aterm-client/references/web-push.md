# Web Push for a waiting seat

**The daemon sends a Web Push when a seat starts waiting, so a closed app or a sleeping phone still notifies.** An open page needs none of it, because the [client](../../../../aterm-client/README.md) cues itself. The service worker half is the client's, and this page is the contract it builds against. The [daemon](../../../../docs/aterm-daemon.md) owns keys, subscriptions and sending.

## Turning it on

* **Make a key** - `treectl vapid --out FILE` writes a P-256 key at mode 0600, refuses an existing file, and prints only the public half.
* **Keep it in SSM** - the file is the secret, stashed at `/coilysiren/aterm/vapid-key` and never tracked.
* **Feed the daemon** - `ATERM_VAPID_KEY` (or `--vapid-key`) in `daemon.env`, the way the Sentry DSN arrives. Rolling it out to a host is ansible's.
* **Without a key** - push is off, `web-push` is absent from the welcome features, and the `push_*` frames answer an error.
* **Subscriptions** live in `push-subscriptions.json` beside the passkeys at mode 0600, capped at 32.

## What fires

* **done** - a seat went busy then idle and stayed idle for 4 seconds.
* **prompt** - a permission or choice card holds the seat for 4 seconds.
* **ask** - an `ask` frame arrives, at once, with the question as the body.
* **artifact** - a seat's artifact turns to waiting on Kai, by `artifact_add` with `waiting` true or `artifact_waiting` from false to true. It goes out as an `ask` (title "<identity> is asking", body the artifact title), so no new `kind` or frame exists. A re-add of a page already waiting, and clearing waiting, push nothing.
* **notify and pages** - a coordinator's `notify_kai` pushes its own title and body, through the broker too when its ready lists `notify-event` (COI-3557). A coordinator's newly published page does the same with `page`, which a tap opens. Replacing a page pushes nothing (COI-4648).
* **Only a coordinator seat pushes.** done, prompt, ask and artifact go only for a seat whose role carries the coordinator attribute (`pinned_by_default`), on the local push and the broker alike. Every other seat is silent here and reaches Kai through the coordinator (COI-3517). The daemon's own [sign-in ping](operator-logins.md) is not gated. A roster the daemon cannot read counts as no coordinator.
* **enroll** - a code minted, a passkey enrolled or a device key added, from every daemon to every subscription, coordinator or not (COI-4007). The title names the host (its Treehouse name, else its host name) and the event. The body adds the time and `treectl passkey revoke`, never the code. Each push has its own tag, and the worker always alerts and never closes it. The daemon logs how many push services took it, or why none were tried: no VAPID key, or no subscriber. It also sends the broker `treehouse.reg.enroll.v1` (event and time) when the broker's ready lists `enroll-event`, and the broker pushes it to every browser and app token, so a daemon with no VAPID key still reaches the phone (COI-4012).
* **Baseline** - a seat already waiting when the daemon first sees it never fires. A second done or prompt about one seat inside 30 seconds is held.

**The daemon sends whether or not a page is attached.** A phone that sleeps leaves a websocket the daemon cannot tell from a live one, so counting attachment would suppress the push this exists for. What to show while a window is open is the service worker's call. Chrome adds its own notice for a push that shows none, and no documented exemption for a visible page turned up, so the worker always shows one. A visible, focused window already cues itself, so there the notification is shown `silent` and closed at once, leaving nothing in the tray for a seat the person is looking at. Any other window state leaves it standing, and the `tag` replaces repeats. A `done` is always `silent` and stays in the tray, since the daemon sends it for every seat whose turn ends and has no field for who a seat waits on (Jev, 0.99). Dropping one is not open to the worker, which must show every push. Jev chose this over always-audible, over a silent one left in the tray, and over one closed after 5 seconds (COI-2559, 0.89, confidence 0.85). Whether Chrome counts a closed notification as shown is inferred from the visible-notification rule and not tested on a phone (COI-2568).

## Frames

* `push_key` answers `push_key` with `key`, the public key to pass as `applicationServerKey`.
* `push_subscribe` takes `push`, the browser's `PushSubscription.toJSON()` as it is, and answers `push_subscribed`. `push_unsubscribe` takes `push.endpoint` and answers `push_unsubscribed`.
* **A remote device needs its passkey** for both, as for typing. The relying party is `coilyco.dev`, so only the page served there can subscribe.
* **An endpoint must be https on port 443** at `fcm.googleapis.com` or under `.push.services.mozilla.com`, `.push.apple.com` or `.notify.windows.com`. Anything else is refused, since the endpoint is a URL the daemon posts to.
* `push_status` answers `push_status` with `push_status`: `web_push` (a VAPID key is held), `subscriptions` (a count, never an endpoint), `last_ok` (RFC 3339, the newest message a push service took, kept in `push-subscriptions.json`), `broker` (`sent`, `no_link`, `unsupported` or `off`, what a notify would do at the broker now) and `question_text`. **A locked remote device may ask.** `push_test` sends one real `notify` titled "Test push" through both legs and answers `push_tested` with `broker` and `push_leg`, as a `notified` reply does. **It needs the typing guard** (a remote device unlocks first, a seat cannot send it) and is held to one per 10 seconds. Both ride the `push-status` feature, which any daemon lists with or without a key, and neither is a `push_*` frame of `localUsers`, so a broker channel may send them (COI-6554).
* The Android app takes the same payload over FCM with the app closed ([android-push.md](android-push.md)). **The payload** is JSON, `kind` (`done`, `prompt`, `ask`, `notify`, `enroll`, `approval`, `note`), `session`, `role`, `identity`, `title`, `body`, `tag` (`aterm-<session>`, so a second push replaces the first), and for a page `page` with `tag` `treehouse-page-<page>`. It is encrypted to the browser under RFC 8291, so the push service sees ciphertext. TTL is 600 seconds, urgency high.
* **A 404 or 410** from the push service means the browser dropped the subscription, and the daemon forgets it.

## Settings > Notifications

**One section shows every host's push legs and tries each** (COI-6554). It sits in Settings under Alerts. Each reachable daemon is asked on its own short socket (`askPushStatus`, `askPushTest` in `daemon-host.ts`), so a host the page is not attached to can be read and tried, through the broker with the account's unlock when it is brokered. A row says in words whether Web Push is on and how many browsers hold it, the last delivery, the broker link, and, in a browser, whether this browser is subscribed through that host. **Send test push** shows each leg's result and says when nothing took it. **Subscribe this browser**, again and **Unsubscribe** use the same `enablePush` steps as the switch over `oneShotPushChannel`, and a brokered host has neither since a broker channel refuses `push_*` subscribes. The Notify when closed switch lives at the top of the section as This device, and the app adds Register this device again.

* **Reads the broker gives no receipt for** - `broker: sent` means handed to the link. The broker pushes a notify only while no client has that daemon open, so a phone looking at the host shows no banner for the test.
* **The question-text setting** (COI-3377) shows on each row as read-only. The daemon reads it from the config snapshot and has no write path, so the toggle does not move here.
* **Not verified: a real device.** The tests are jsdom against the mock daemon (`notification-settings.dom.test.ts`) and Go against a stand-in push service (`daemon_push_status_test.go`).

## Built on the standard library

Encryption is RFC 8291 and the token RFC 8292 on `crypto/ecdh`, `crypto/hkdf` and `crypto/ecdsa`, with no dependency. `webpush-go` was read first. It has one maintainer, its last tag is January 2025, and later fixes sit untagged on its main branch. One test replays the RFC 8291 example byte for byte, and another has a stand-in browser open a sent message.

## The client

* **The switch** - Notify when closed, in the Alerts group beside Sound and Highlight, off by default and shown only when the welcome lists `web-push`. A tap asks for notification permission first, since some browsers only prompt inside the tap. It then sends `push_key`, calls `pushManager.subscribe`, and sends `push_subscribe`. Off sends `push_unsubscribe`, then drops the browser's subscription even when the daemon could not be told, since a dead endpoint answers 410.
* **Its states** - off, working, on, and a refusal that leaves it off and says why: a blocked site, a dismissed prompt, a push service the browser could not reach, a daemon refusal, and a page that cannot receive push at all (insecure, no worker, a dev build, an iPhone not yet on the Home Screen). A locked remote device is told before any prompt, and the hosted client says to unlock while a daemon-served page says passkeys only work at coilyco.dev.
* **On means** - this browser holds a subscription and `aterm.push.v1` in local storage lists the host it subscribed through. A subscription is bound to one key, so a host with another key replaces it.
* **The worker** - `pwa/sw.js` shows the payload's `title` and `body` under its `tag` (closed again at once when a focused window is watching), and a payload that is not that still shows a generic notice. A tap focuses an open window and messages it the seat, or opens the app at `?seat=<session>`.
* **Opening the seat** - the page attaches the host this browser subscribed through, waits 15 seconds from attach for it to list the seat, then selects it. Opening a seat closes its notification.

## Verified and not

* **Against a private daemon** with a test key and its own state directory, in Chromium: the frames, the switch off to on to off with the daemon's store and the browser's subscription agreeing, a blocked site at 320px, the worker's notification with none open (audible), a click opening the seat, and a cold launch at `?seat=` attaching the host and opening it.
* **Tests** - `src/journeys/web-push.dom.test.ts` shows the switch absent without the feature, off with it, a blocked site and a locked device. Its mock daemon answers the `push_*` frames. The iPhone tab that holds the switch back is not checked, since jsdom is no Safari. The worker is covered in `push-worker.test.ts` against fakes.
* **A delivered push, desktop Chrome** - 2026-12-13 (COI-2568), a private daemon's `sendPush` answered 201 and the worker showed the notification, under automation flags and without. Of 18 sends 15 showed, two answered 410 and one was accepted and never showed. A focused Treehouse window leaves nothing to see, by the rule above, so park the page first. That likely explains the first attempt, not proven.
* **Not verified: a real device**, a real tap on an OS notification, and a tailnet-only phone. The open question from COI-2529 stands.
* **Not built:** a host hint in the payload, so a browser subscribed through two daemons cannot tell which a tap belongs to, and a worker `pushsubscriptionchange` handler.
