---
name: tooling-aterm-client
description: Work on the treehouse web client in aterm-client/ (Svelte 5, TypeScript, Vite, xterm.js), the window onto treehouse agent sessions. Covers its architecture, native choice cards, views and browser, how it is built and served, and the rules for changing it. Triggers - treehouse client, aterm-client, svelte, xterm, aterm.daemon.v1 client, waiting seats, glow, toast.
---

# treehouse client

The client surface for treehouse sessions: layout, components, terminal rendering, and
the words on screen. It lives in `aterm-client/`, beside the daemon in `aterm/`
that owns the protocol and the PTYs.

## Shape

Svelte 5, TypeScript, and Vite, with xterm.js for terminals. `src/lib/` holds the
state, the roster decoder, and the mock host. `src/components/` and `src/panels/`
hold the surface. Design reference: `teable:coilyco/agentic-os#8220`.

## Boundaries

`aterm.daemon.v1` is owned by the daemon in `aterm/` ([aterm-daemon.md](../../../docs/aterm-daemon.md)).
`src/lib/daemon-host.ts` follows it and never extends it. The mock scripts only
behaviour the daemon has.

Deployment config does not live here: hosts, allowed origins, tags, which roles
appear, and publishing belong to the deployment, which passes them in at build
time. Nothing here fetches it at runtime.

## Commands

Every command is a root `just` verb: `aterm-client-install`, `-dev`, `-check`,
`-test`, `-build`, `-gate` (the CI gate), `-embed`, `-install-dir`, `-build-hosted`, and
`-sync-creatures`. [running.md](references/running.md) says what each does.

## Validation

**No new Playwright tests** (COI-4053). A new check is a vitest test, pure-function or
jsdom ([app-tests.md](references/app-tests.md)).

Run `just aterm-client-gate` and `pre-commit run --all-files` before committing. A
layout change is not done until it has been rendered at 320px wide and walked by
keyboard. Look at the dev Mock host (`just aterm-client-dev`) with a browser tool, so
never hand Kai a click to test. Teach that host the screen a bug needs (`src/lib/mock-harness.ts`).

**Test a login flow from captured screens, the dev Mock host, or the emulator lane, never with a real login on the host.** A fresh `claude` login opens the host browser and a Keychain prompt Kai cannot approve (COI-3682). [Guard](../tooling-aosguard/references/login-guard.md).

## Contracts

The roster fixture in `src/lib/fixtures/roster.json` is a snapshot of
`treehouse --list --json` (`aterm.roster.v1`). Refresh it from the live command rather
than editing it by hand.

## References

* [windows.md](references/windows.md) - the Windows app.
* [bang-hint.md](references/bang-hint.md) - where a `!` line runs.
* [seat-files.md](references/seat-files.md) - reading a seat's docs.
* [features.md](references/features.md) - shipped.
* [brand-controls.md](references/brand-controls.md) - the `th-` buttons, fields and cards, and how a page frame gets them.
* [colour-meaning.md](references/colour-meaning.md) - the one-meaning-per-colour rule, the terminal palette, and the busy-seat before and after.
* [app-tests.md](references/app-tests.md) - whole-app tests in jsdom against the mock daemon.
* [android-emulator.md](references/android-emulator.md) - `just aterm-android-emulator`: drive one live emulator running the real Treehouse app, its lock, and the debug APK.
* [android-emulator-rig.md](references/android-emulator-rig.md) - starting and stopping the whole emulator rig, and the one-tap check for a choice card in the real app.
* [tap-trace.md](references/tap-trace.md) - the `?taptrace` flag: an on-device record of a tap or submit, no seat content.
* [context-meter.md](references/context-meter.md) - the per-seat context-token count, where each harness's reading comes from, and Kai's freeze exception.
* [architecture.md](references/architecture.md) - the host seam, envelopes, activity, the composer.
* [discovery.md](references/discovery.md) - the `hosts` frame and how the host list merges the daemons it finds.
* [feedback.md](references/feedback.md) - the Feedback sheet, and the `feedback` frames that keep its note and screenshots as a record for a frontend-eng seat.
* [choices.md](references/choices.md) - native choice cards, `ask_choice` and `send_user_question`.
* [seat-state.md](references/seat-state.md) - how long a seat has been in its state, and its last reply.
* [transcript.md](references/transcript.md) - the `transcript` read: a seat's prompts, replies and tool steps, the frame, and peer messages.
* [session-names.md](references/session-names.md) - session refs, name@ref, and why a close by stale name is refused.
* [dead-seats.md](references/dead-seats.md) - dead seats, Reopen, and the window a close ends.
* [grants.md](references/grants.md) - approval grants: one Kai decision carried to the executing seats, and the daemon's refusals.
* [passkey.md](references/passkey.md) - the passkey unlock a remote device needs before it types.
* [tailnet-access.md](references/tailnet-access.md) - which tailnet devices attach, owner logins on a tagged node, and why a Tailscale Serve front is never loopback.
* [linux-seat.md](references/linux-seat.md) - what the listeners allow a seat user on Linux, and the probe that checks it (COI-3498).
* [reach.md](references/reach.md) - why a device cannot reach the daemon, the layers the client names, and the six-hop connection check.
* [seat-views.md](references/seat-views.md) - a seat's five views on the View button, and the client half of the transcript read: peers, paging, refusals.
* [media.md](references/media.md) - the viewer for images, video and files a seat shares, the sequence, the file fallback, and trying it with no daemon that shares files.
* [sizing.md](references/sizing.md) - sizing a PTY for clients of different sizes, the `size` frame, and `pty-size`.
* [seat-limit.md](references/seat-limit.md) - a host's seat limit, role list and size mark.
* [desktop.md](references/desktop.md) - the windowed Treehouse app for the Mac: its identity, what it does at launch, and the verbs that build and install it.
* [android-opener.md](references/android-opener.md) - why a window does nothing for window.open, and how an artifact or link opens in the device's own browser.
* [android-emulator-lane.md](references/android-emulator-lane.md) - the CI emulator lane: dispatch a ref and a step file, get named screenshots back, no rig lock.
* [native-notify.md](references/native-notify.md) - the Mac and Android apps' system notification for a coordinator's notify, and what a tap does.
* [android-speak.md](references/android-speak.md) - read a reply aloud on Android with the `speak` plugin.
* [save-file.md](references/save-file.md) - the `savefile` plugin: what Download does in the app, and where a file lands.
* [android-sharetarget.md](references/android-sharetarget.md) - Android's Share sheet.
* [attachments.md](references/attachments.md) - any file on a message.
* [system-browser.md](references/system-browser.md) - the `systembrowser` plugin: sign-in in a Custom Tab, and the return.
* [device-key.md](references/device-key.md) - the Android app's unlock with the phone's own key.
* [device-key-daemon.md](references/device-key-daemon.md) - the daemon half: frames, attestation checks, app origin.
* [mac-devicekey.md](references/mac-devicekey.md) - the Mac's software key behind Touch ID.
* [resume.md](references/resume.md) - the unlock that survives a phone lock, and its window.
* [replica.md](references/replica.md) - state every linked daemon copies, so notes outlive their host.
* [pages-failover.md](references/pages-failover.md) - publish goes to the pages host's next replica when the first is down.
* [passkey-replica.md](references/passkey-replica.md) - one enrollment for every daemon: a primary publishes it, replicas follow.
* [operator-logins.md](references/operator-logins.md) - AWS and gcloud renewal from a phone.
* [treehouse-broker.md](references/treehouse-broker.md) - the brokered path: its three settings and how a channel unlocks with an accounts token.
* [views-and-browser.md](references/views-and-browser.md) - MCP Apps views and the shared browser.
* [browser.md](references/browser.md) - the daemon's streamed Chromium and its `browser_*` frames.
* [web-push.md](references/web-push.md) - the daemon's Web Push to a closed browser, its frames, and the service worker.
* [image-upload.md](references/image-upload.md) - `image_upload` and [`file_upload`](references/file-upload.md): files, caps, guards.
* [media-daemon.md](references/media-daemon.md) - `treehouse show`, the `media` channel and `media_read`: the daemon half, and its guards.
* [page-ask.md](references/page-ask.md) - `ask_page`, a daemon-rendered question page.
* [Typed pages](references/page-typed.md)
* [page-open.md](references/page-open.md) - open, share or cite a page by URL.
* [open-url.md](references/open-url.md) - `treehouse open`, the `open_url` frame, the shims every seat launches with, and the native fallback.
* [artifacts.md](references/artifacts.md) - `treehouse artifact`, the `artifact` frames on the views channel, the path and size limits.
* [terminal-split.md](references/terminal-split.md) - the Terminal tab, the split, and the side panel's default tab by role.
* [screen-model.md](references/screen-model.md) - the daemon's own copy of a seat's screen, what it got wrong about the input box, and what a sender is told.
* [compose.md](references/compose.md) - the `compose` frame: one composer send with a receipt, typed by the daemon, never twice.
* [mcp-apps-gateway.md](references/mcp-apps-gateway.md) - the daemon gateway and the `views` frames a client receives.
* [github-token.md](references/github-token.md) - `treehouse github-token` and `treehouse git-credential`: a seat pushes as the coilyco-ops App, granted wide and minted narrow.
* [deploy.md](references/deploy.md) - served by a daemon, or hosted.
* [widgets.md](references/widgets.md) - a seat's widget format and tile words.
* [slack-adapter.md](references/slack-adapter.md) - the Slack client design, frozen 2026-10-02.
