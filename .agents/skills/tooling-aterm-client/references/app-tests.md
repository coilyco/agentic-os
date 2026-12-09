# Whole-app tests without a browser

A test mounts the real app in jsdom against the mock daemon, clicks and types as a person would, and reads both the page and what the mock heard. It runs with every other vitest test in `just aterm-client-gate`. It replaces the Playwright journeys (COI-4054).

## Write one

* Name it `src/journeys/<what>.dom.test.ts`. The suffix puts it in the jsdom project in `vite.config.ts`.
* `startBed({ device: "phone", ...mockOptions })` starts a mock daemon. `openSeat`, `switchSeat`, `sidebar`, `listed` and `reload` are the moves most tests need.
* Query by role and name with `screen` and `within`. Wait with `until(find, "what")` or `expect.poll`, never a fixed sleep except to show that nothing arrives.
* `just aterm-client-test src/journeys` runs only these.

## What it can check

What the app does: which screen opens, what a button sends the daemon, what survives a reload, what a status line says, which control is held and why.

## What it cannot check

* **Layout** - jsdom measures nothing and applies no stylesheet. Widths, overlap, 320px, safe areas and scrolling are not checked. Something CSS would hide is still found.
* **The terminal's picture** - xterm mounts but draws no text, so a test cannot read the seat's screen.
* **A real engine** - nothing here is WebKit or Chromium.

For those, look at the screen yourself with a browser tool against the dev Mock host (`just aterm-client-dev`).

## The network is shut

The client's default daemon address in a test is the one a real daemon listens on. `bed.ts` refuses every websocket and fetch except to a mock the test file started. Import `bed.ts` before anything that imports the app.
