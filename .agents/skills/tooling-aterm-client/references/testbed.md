# The treehouse client test bed

Seats drive the real treehouse client in a browser against a mock daemon, at desktop and phone sizes, so a quirk shows up before Kai has to report it. It lives in `aterm-client/testbed/` and needs no live seat and no phone.

**It is being retired** (COI-4054). Fix or delete a journey, never add one. Screenshots are no longer compared, and there are no baselines.

## Run it

* `just aterm-client-testbed` - install, fetch browsers, build, run every journey.
* `just aterm-client-testbed-ios` - the iPhone lane, every journey on WebKit's iPhone profile. [ios-lane.md](ios-lane.md) says what it proves.
* `just aterm-client-testbed --project=iphone` - one project. Pass `--grep @quirk` for the reported quirks only, or `--grep-invert @quirk` for the journeys that hold today.
* `just aterm-client-testbed-report` - open the last run's report with each failure's trace and screenshot.
* `SOAK_MINUTES=10 just aterm-client-testbed layout-soak` - the layout soak (COI-4361) in real time, with a screenshot and the boxes of the header, composer and transcript each minute. Without the variable it runs two quick rounds, as in CI.
* `just aterm-client-testbed-serve` - serve the mock on a port, to look at a screen by hand.

Every step also saves its screenshot, pass or fail, under `aterm-client/testbed/out/results/`.

## How it works

* **Mock daemon** - `mock-daemon.ts` serves `aterm-client/dist` at `/` and speaks `aterm.daemon.v1` on a websocket at the same origin, as the real daemon does, so the client needs no configuration. It scripts only frames the daemon has: `welcome`, `sessions`, `roster`, `attach` replay, `size`, `output`, `ask`, `asked`, `launch`, `subscribe` to `open_url`, and a seat's browser (`browser_watch`, `browser_control`, `browser_navigate`, `browser_state`, and a `browser_frame` a journey pushes, replayed to a later watcher as the daemon does). A frame it does not model answers with an `error`. It records every `input`, `answer` and `launch` for assertions. It can also fail on purpose: `silenceClients` leaves a socket open and mute, `dials('refuse'|'hang'|'ok')` and `refuseNext(n)` shape the next dials, and `dropClients` closes from its side.
* **Scenes** - `scenes.ts` draws a seat's screen at whatever size the client asks for, as a harness redraws on resize. Claude Code's AskUserQuestion dialog is emulated from real captures, so a click on a card walks the dialog.
* **Captures** - `fixtures/captures/` holds real Claude Code 2.1.318 screens, replayed verbatim at their own width on desktop. Add one by dropping a plain-text screen in that folder.
* **Roster** - the mock serves `src/lib/fixtures/roster.json`, so one fixture has one owner.
* **Another build** - `ATERM_TESTBED_DIST=<dir>` points the bed at any built client, to try a fix before it lands.
* **The Treehouse build** - `dist-treehouse/` names accounts and a broker at `.invalid` addresses, so a journey answers both with `page.route`: the hop's return, the session, the broker's list and its push calls. `startMock({ dist: "dist-treehouse" })` serves it. `app-push` uses it (COI-3752).

## Projects

* `desktop-1440` and `desktop-1920` - Chromium. The side panel starts open, which is itself COI-3238 item 2.
* `iphone` - iPhone 15 emulation on WebKit, Safari's engine.
* `android` - Pixel 7 emulation on Chromium.
* `phone-320` - the narrowest phone, Chromium.
* `iphone-landscape` (844x390, WebKit) and `android-landscape` (740x360, Chromium) - run only `landscape.spec.ts`, which counts the rows of seat output a person can read. The composer is one 44px row there (COI-3371), so the terminal takes 85 percent or more.

## Quirks go green

A journey tagged `@quirk` is a reported quirk. It fails now and goes green when the fix lands, so `just aterm-client-testbed` ends red while any quirk stands. Run it before pushing a fix.

State on main after PRs 193, 199, 203 and the find control, as the bed shows it, not as assumed:

* **Green** - COI-3243 bugs 2, 3 and 4 (`native-choice`, `native-choice-captured`), COI-3238 item 1's box drawing gap and find control (`terminal-text`), COI-3238 item 2 (`side-panel`), and COI-3243 bug 1's client half (`dialog-input-hold`, COI-3322): Send waits while a dialog is open and the message stays as a draft. The daemon half cannot be tested on a mock that would only assert itself, the dialog's tab bar as buttons (`native-choice`, COI-3320 item 3), and COI-3259 (`tall-dialog`, three real 34 by 20 captures at every size).
* **Bed lessons** (COI-3293) - the mock repaints its scene whenever the client reports a size, as a harness does, and that wipes what a journey pushed, so a journey that pushes bytes first sets a blank scene (`setScene(id, { render: () => [] })`). xterm 6 puts `xterm-cursor-pointer` on `.xterm-screen`, not the root. A wheel event moves xterm about three rows whatever its delta, so history depth is read with Shift+PageUp. Both judge now: a build with no link addon or 1000 rows of scrollback fails them. `composer-keyboard` held 24 runs in a row across the three phone sizes, so the layout jitter COI-3321 fixed does not return.

Journeys that hold today: `reconnect` (COI-3352: a restart ridden out, a silent socket, a page returning after hours, a hung dial, a host unreachable at page load, a cold start whose first or attach dial fails, and an hour of tries that ends in a rest, each reconnecting with no tap, on a faked clock), `unlock-resume` (a locked device redials inside and after the resume window, COI-3305), `read-output`, `switch-seats`, `ask-card`, `native-choice` (one question), `start-seat` (COI-3480: a launch opens the new seat once the roster lists it, and a tap elsewhere first cancels the move. The mock's `launchDelayMs` slows the roster), `waiting-count` (COI-3342: of 20 seats, 5 finished a turn, 2 ask and 1 has a page waiting, and the title, badge and chip say 3), `idle-close` (COI-3488: Close shows on the fully idle seats only, asks first, sends name and ref, says a daemon refusal, and shows in the seat's own view), `header-activity` (COI-3519: the open seat's top bar carries its line under the name on one line, whole on hover, live, flagged when old and absent when none, and a phone's bar has none), `pin-seat` (COI-3346: a pinned seat leads the list and survives a reload, the header pins too, and a role pinned by default starts pinned until unpinned), `hide-role` (COI-3346: of 12 engineers and 2 directors, switching the engineers off leaves the one holding a question, counts the rest, survives a reload, and a pinned engineer stays), `origin-icon` (COI-3504: each row and the open seat's header carry the icon and its words, and an unknown origin none), `duplicate-seat` (COI-3742: a row's Duplicate and the sidebar's launch the same role and harness once and land on the new seat, by keyboard too, and a dropped host holds it as Reconnecting. The in-flight and read-only holds are `app-duplicate.test.ts`, since the mock answers a launch in one round trip), `seat-rows`, `seat-sheet` (phones), `composer-keyboard`, `pty-size` (COI-3291: a short conversation does not grow the PTY), `stream-under-load`, `open-url`, `wide-line` (COI-3317: a PTY held wider than a phone scrolls to its last character, swipes, keeps its place through a resize, and shows an edge cue. The mock's `holdWide` stands in for a wider client), and `capRows` for a raw client that holds the PTY's rows (`tall-dialog` uses it, since a capture cannot redraw taller), `message-expand` (COI-3362: a long and a short message open and close in the Messages tab, by keyboard too, and the waiting question stays), `tall-pty` (COI-3447: on a phone a dialog taller than the box is asked for rows until its first option shows, the rows go once it is gone, and a dialog that fits asks for none), `composer-attach` (COI-3411: the Add image button is a 44px target left of the field, centred with the field and Send at one line, four lines and a chip. The mock's `images: true` option offers `image-upload` so the button shows).

`media-viewer` (COI-3458: a shared image opens in a viewer and its chip is spent once seen, three frames read as a sequence that follows the newest until the person steps back, Rotate keeps the image on screen, a video shows its controls, a file it cannot show gets a card and a chunked Download, a gone file says so, and the keyboard and 44px targets hold), `seat-views` (COI-3532, COI-3757: all five choices from one tap on the View button, an old stored choice mapping onto the five, the three stops from a mock transcript, no peer message at any level, a refusal opening the screen with one line, arrow keys, kept per seat, polling by cursor, and a desktop that keeps its screen), `wrap-line` (COI-3544: on a phone the Wrap switch folds a line wider than the box, one tap undoes it, the choice is the seat's and the device's, it works by keyboard, typing and the newest rows still work, and it sends the daemon no frame. A box on a row boundary keeps its rows across the switch (COI-4127). On a desktop it has no switch, and a desktop page's screenshot is the same bytes while a phone page of the same seat wraps. COI-3564: a tap on either half of an address folded across lines opens it, a tap on other text opens nothing, and an envelope's stripe spans its folded row and goes with the switch), `text-size` (COI-3481, phone-320 only, since the button shows under 360px wide or at a size but 14): the control is a 44px target, a smaller size asks the PTY for more columns, the choice survives a reload, a stored value that is not a step is ignored, and the control works by keyboard.

## What it cannot tell you

* **Not a real phone** - WebKit emulation is not iOS. The keyboard journey shrinks the viewport by a keyboard's height, which a real iOS keyboard does not match. A Simulator run is the follow-up if Kai sees something here misses.
* **Authored screens** - only the dialog screens are captured. The working screen and the answered screen are authored.
* **`stream-under-load` is a guard, not proof** - it passes on main without the COI-3246 fix, because its burst repaints with absolute cursor moves. The proof is `stream-resize-queued` (COI-3292): one 20000 frame burst of relative moves with a size frame right behind it, compared with a reference xterm that drained first and then resized. Built without `afterQueued` in the size handler it fails 6 of 6, and with it passes 6 of 6 (`ATERM_TESTBED_DIST` against a build of each). Its reconnect case holds with and without the reconnect ordering, so it guards the symptom and proves nothing.

## In CI

The `gate` job passes first, then the `testbed` job runs every journey in two shards on GitHub-hosted Ubuntu runners, for a pull request that changes `aterm-client/**` (COI-4047). A pull request runs the PR set (`ATERM_TESTBED_SET=pr`: desktop-1440, android, phone-320 and both landscapes) and skips `@quirk`. A push to `main` runs only `gate`. Every Monday a scheduled run takes every project and the `@quirk` report, and a manual run does the same with `full` on. Each shard runs four workers and stops at ten failures. Reported quirks never fail a run.

A red `gate` on a `main` push, or a red weekly run, files or comments on a Linear record through the `alert` job (`scripts/file_main_red.py`, secret `LINEAR_ALERT_KEY`, COI-3606).

## Beside the drive

`just aterm-client-drive` drives the dev Mock host at 1280px and 320px with a few assertions. The bed is the wider tool: a mock daemon, five viewports. They do not share code. `just aterm-client-review` reuses the bed's mock to shoot every state of a release at three widths, as a gallery for Kai ([review-pass.md](review-pass.md)).

## How many seats it holds

`just aterm-client-scale 25,100,200` starts the mock daemon with that many seats, one in ten working, and prints per roster frame cost, burst long tasks, output streaming CPU, and seat switch times from a real Chromium. `SCALE_LIVE=<daemon page>` runs the real client against a real daemon, read only, and never opens a seat since attaching resizes live terminals. `just aterm-client-scale-live <absolute dist path>` runs a built client of your choice against the live daemon's seats at a phone's size and reads each seat's heap, nodes and long tasks, so two builds can be compared. It never types, and the daemon treats an agent-started browser as a watcher. The 2026-11-11 result is on COI-3651: 7 live seats held 150 to 600 items, 8.5 to 13 MB, no long tasks. `SCALE_HISTORY=200,2000,8000` measures the open seat by how many items it holds, with heap, nodes and long tasks per 10 second window. It is a measurement and not the gate.

The gate holds two lines. `journeys/seat-scale.spec.ts` asserts 100 seats show no main-thread task over 100 ms of CPU time across seat switches and typing, and that a planted one fails it. CPU time and not wall time, since a busy runner's pauses counted as page work (COI-4365). Time spent blocked, as in a synchronous wait, is not counted. `src/lib/app-scale.test.ts` asserts a pass over every row of a 3000 seat roster is cheap, which a per row rebuild of the seat set broke (COI-3363). Timing a whole page ratio was tried for the second and was too noisy to gate on.

Read cost ratios and not milliseconds when the machine is busy: every figure inflates under load. A Mac running dozens of seats is busy.

**A real harness session, replayed (COI-3552).** `testbed/record-harness.py` runs a real Claude Code or Codex in a pty in a throwaway directory, at the rows and columns the client asks for, and keeps its bytes. Its steps are `[regex, text to send, seconds to wait]`, a trailing `\\r` is sent a second after the text, and `RECSTEPS` carries them as JSON. `RECORDED_FILE=<recording> pnpm exec playwright test recorded-diff --project=android` replays them through the client as a seat's history and screenshots the result, so a diff reads on the brown ground as the harness drew it. The journey prints the terminal box to record at, and the recording lives outside the repository since it holds a real session. Claude Code was recorded at 42 rows by 47 columns, the box the android project first asks for, which the client then crops to 37 rows once it finds the harness's input box. Codex hung at exec from an agent's shell on 2026-11-11, before reading its arguments.

**A clock jump and seat activity (COI-3818).** A journey that jumps the page clock and then waits in real time races the client's busy window (1.5 s) and the Transcript's quiet timer (5 s), which run on that clock. Output landing across the jump reads as the seat working, so a send reads Queued, not unsent, until both pass. `untilUnsent` in the harness steps the clock until the entry reads unsent, and every unsent journey uses it.
