# Whole-app tests without a browser

A test mounts the real app in jsdom against the mock daemon, clicks and types as a person would, and reads both the page and what the mock heard. It runs with every other vitest test in `just aterm-client-gate`. It replaced the Playwright test bed (COI-4054), and screenshots and baselines went with it (COI-4053).

## Write one

* Name it `src/journeys/<what>.dom.test.ts`. The suffix puts it in the jsdom project in `vite.config.ts`.
* **Import `./bed.ts` first**, before `app.svelte` or anything that imports it, with a static `import`. A dynamic `import("./bed.ts")` after `vi.resetModules` makes a second module and poisons later tests.
* `startBed({ device: "phone", ...mockOptions })` starts a mock daemon. `openSeat`, `switchSeat`, `sidebar`, `listed` and `reload` are the moves most tests need.
* Query by role and name with `screen` and `within`. `getByRole` has no `exact` option, and a throwing `getByRole` inside `until()` races, so use `queryByRole` there. Wait with `until(find, "what")` (a synchronous finder) or `expect.poll`, never a fixed sleep except to show that nothing arrives.
* A native Enter on a focused item is `fireEvent.click(document.activeElement)`. A second device on the daemon is a raw `ws` socket sending frames (`shared-pins.dom.test.ts`).
* Fake time: `vi.useFakeTimers({ shouldAdvanceTime: true, toFake: [...] })` and `advanceTimersByTimeAsync` in steps under a second (`reconnect.dom.test.ts`).
* `just aterm-client-test src/journeys` runs only these. Run `just aterm-client-check` too, since CI type-checks the tests.

## The mock daemon

`src/testing/mock-daemon.ts` speaks `aterm.daemon.v1` and scripts only frames the real daemon has. `src/testing/scenes.ts` draws a seat's screen at the size the client asks for, and its dialogs replay real Claude Code captures in `src/testing/fixtures/captures/` (drop a plain-text screen there to add one). The roster is `src/lib/fixtures/roster.json`.

## What the bed stubs

jsdom has no layout, so `bed.ts` stubs a textarea width, `dialog.showModal`, `Element.animate`, `IntersectionObserver`, `URL.createObjectURL`, and the media queries for the device. `screenText()` reads the terminal's rows, which xterm renders in jsdom.

## A bed leaves nothing behind

`vi.resetModules()` drops the module cache and nothing else, so an app that leaves keeps every `window` and `document` listener it registered, and its state with them. A `history.back()` from one test lands a task late in the next, and the old app's `popstate` handler wrote `last-open` after `startBed` had cleared storage. The new app then restored that host, attached, and folded the host row away before `bed.host()` could find it (COI-5147, the `start-fold` flake). `bed.ts` records the listeners an app adds and removes them when it leaves, and clears its intervals, which otherwise fire after jsdom is gone (COI-4826). `bed-leaves` holds the rule: it dispatches the late `popstate` itself, with no timing. Where a test fails only in a long file or under load, look for a stale instance first.

## What it cannot check

* **Layout** - jsdom measures nothing and applies no stylesheet. Widths, overlap, 44px targets, 320px, safe areas and scroll position are not checked. Something CSS would hide is still found.
* **A real engine** - nothing here is WebKit or Chromium, so an iOS or Android quirk needs a device or the emulator lane.
* **CPU budgets** - the seat-scale budget needs a real engine (COI-4365).

For these, look at the screen yourself with a browser tool against the dev Mock host (`just aterm-client-dev`).

## The network is shut

`bed.ts` refuses every websocket and fetch except to a mock the test file started. `startBedAt(url)` opens it to one real daemon for the bad-network lane ([bad-network.md](bad-network.md)). A test that plays accounts or a broker replaces `fetch` itself (`sign-out.dom.test.ts`).
