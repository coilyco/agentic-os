# Architecture

The client is one Svelte app with no router. State lives in `src/lib/app.svelte.ts`, and the sidebar's tabs choose what the main pane shows.

## The host connection

`HostConnection` in `src/lib/protocol.ts` is the whole seam: subscribe, attach, detach, type, resize, launch. `DaemonHost` maps it onto `aterm.daemon.v1` over the daemon's loopback websocket (agentic-os `docs/aterm-daemon.md`, Wire contract), and `MockHost` scripts the same events for the Mock host, a row only `just dev` lists. No production build carries either (COI-3743). The terminal subscribes before it attaches, so the replay an attach triggers is never missed. Launching sends the daemon's `launch` frame, which runs `treehouse <role> [seat]` on the host and opens a real window there. Selection is by session name, never role, since a role runs any number of instances on any harness.

## Why envelopes are matched, not reported

A peer message is typed into the target harness's input, and the harness decides where it echoes it, often behind its own prompt. The daemon cannot know which screen rows hold it, and its message events carry the body (`text`) only to a client allowed to type, cut at 32 KiB, so an old or locked host sends none. The daemon does escape envelope-shaped lines inside a body with a leading backslash, so the client marks a logical line holding an unescaped `[from <role> <identity>]` from a sender it has a message event for. Wrapped rows are joined first, so a narrow pane still marks the whole line. A seat quoting another's envelope in its own output would also be marked, which is cosmetic.

## Activity is output, not a flag

The daemon's `ready` means a seat has once been ready for a message, and some TUIs keep bracketed paste on while they work, so neither says whether a seat is busy. A working agent redraws constantly and an idle one prints nothing, so the client attaches to every live seat without replay or resize and calls it busy for 1.5 seconds after its last output. Output within 800ms of this client's own attach, resize, or typing is echo or redraw, and does not count. Attaches are reference counted so a closing terminal tab never detaches the monitor.

## Choices

Native choice cards read a harness's own select menu off the screen. See [choices.md](choices.md).

## The browser never answers terminal queries

A program reads the reply to a terminal query as input. The seat's kitty window already answers, so a browser reply is a second copy, and replayed history re-answers old queries: a live test typed `^[]11;rgb:...^[[4;1R` into a seat. The browser swallows status, attribute, and colour queries.

## Why a composer

Dictation tools insert text into a focused text field. xterm.js takes keys through a hidden textarea it clears as it reads, which dictation does not reliably drive. The composer is an ordinary textarea, so whatever can type into a browser can type to a seat.

## Views and the browser

See [views-and-browser.md](views-and-browser.md).

## Narrow screens

Below 720px the top is one bar, the seat switcher, which names the seat on screen and opens the seat menu: seats, roles to start, hosts, Send feedback, Roles and Settings on the first tap (COI-3744). Every sheet, drawer and picker is its own screen with no scrim, except the View dropdown (COI-4151), the menu from the bar down and the rest edge to edge (COI-3741). The seat stays mounted underneath, covered, so going back finds the draft and the scroll where they were (`full-screen` journey). The session header keeps only a heading for screen readers. The tab strip is 44px and stays put while the composer has focus, so the side panel is one tap away mid-draft. With the soft keyboard up (the composer focused and the window over 150px short of its tallest at that width), the seat's 320px floor and the strip's gesture-bar gap both go, so the composer stays above the strip and the seat's output gives way instead. With no seat on screen those lists stay in the page. Below 1000px the side panel becomes a bottom sheet ([views-and-browser.md](views-and-browser.md)).

## One input at every width

The composer is the input, and the harness's own input box is scrolled out of view. A tap on the terminal raises no keyboard. Why the composer wins: it is a real textarea, so dictation, paste, and `@` work, where xterm's hidden textarea is unreliable on Android. A screen that stops reading as the box keeps it hidden for 3 seconds, so a half-drawn frame does not pop the harness's input into view, and a menu lets go at once (COI-3576). The box is hidden only when the screen ends in a shape one harness draws (`lib/harness.ts`): Claude Code's rule, one prompt row, a rule, and at most three status rows. opencode's left rail with a model row, a cap and its `ctrl+p commands` hint. codex's `›` prompt above its `? for shortcuts` row. goose's context gauge above its `> Enter to send` row. A permission dialog or select menu never matches, so a seat waiting on a prompt is never hidden. Captured screens sit in `src/lib/fixtures/`. No codex or goose permission prompt and no opencode one has been captured, so those guards rest on the harnesses' own words. The hidden rows are asked of the PTY anyway and clipped at a row, so the harness draws them below the fold. An unrecognised harness shows both inputs. Desktop crops it too, since two text boxes on one screen left Shift+Enter sending from the harness's box, where xterm cannot tell it from Enter. The composer opens at three lines on desktop.

## A restart is not a loss

A daemon restart is routine: launchd revives a crash, an upgrade kickstarts it, and the holders keep every seat alive. So `DaemonHost` redials itself once a welcome has come, and the window keeps the open seat, the roster, and the connection object. A host that never answered reports `closed` and is not redialed by the socket, since it has no state to keep. The app asks it again instead, on the same schedule (below).

* **Backoff** - 1 second, doubling, spread 20% either way, with the last wait trimmed so the final automatic try lands one hour after the loss (`src/lib/backoff.ts`, COI-3352). No wait passes 5 minutes (`MAX_WAIT_MS`), so a restart of any length costs at most that after the daemon is back. That is 20 tries. A dial that has not welcomed in 10 seconds is dropped. After the hour the link rests: nothing is scheduled, the banner says so, and the next return to the page or Retry dials. A phone client exists to stay attached, so the long tail is the job. A return to the page skips the wait.
* **Coming back** - the browser coming online, the window taking focus, and the tab becoming visible act at once, and a phone's frozen timers never run late through them. A pending wait is skipped and the hour starts over, so a short wait follows a failed dial. A dial still out is dropped for a new one when it is over 1.5 seconds old, since it may sit on a path that is gone. A link that claims to be open is probed with the cheap `list` request.
* **A silent link** - a socket can stay open and carry nothing after a phone sleeps or changes networks, and no close ever fires. Each `list` request (every 20 seconds while visible, and on every return) arms a probe, and any frame clears it. Eight seconds with none declares the link lost and starts the backoff. This uses a request the daemon already answers, so no ping frame exists on the daemon.
* **A host that never answered** - a page opened while the daemon is down, or a first dial that fails, leaves the host `unreachable` and no socket to redial. `Recheck` (`src/lib/recheck.ts`) asks again quietly on the same hour of backoff and on every return to the page, and attaches the host if it is the one picked. Its Checking screen is skipped so the page does not flicker. After the hour it waits for a return.
* **What comes back** - after the welcome the host subscribes again, and the next sessions list triggers one `attach` per seat it held. A seat with a terminal replays at its last size into a cleared screen. The rest are watched without replay, and a seat the daemon no longer lists is dropped. Browser watches are sent again.
* **Resuming a screen** (COI-3614) - the host keeps the last 1 MiB each opened seat's terminal drew, in memory for the six newest seats (`screen-tail.ts`), counted by the `offset` every `output` frame carries (the daemon leaves it out at 0, so a first frame without one starts the stream). A reopen or a reconnect sends `attach` with `offset` set to the end of them, so the daemon replies with what came after and not its whole 1 MiB (measured 2026-11-10). The held bytes are drawn right after the host's `size` frame, or its `attached` reply on a host without `pty-size`, since a new xterm is still at its 80x24 default and bytes parsed at that width stay misplaced after the resize (COI-3839, journey `reopen-wide`). A frame that does not join what was held, because the seat's scrollback moved past it, clears the screen first (`output_reset`) and takes the host's. A restarted seat (its `started` or `pid` changed) starts over, and ask-again after a blank pane asks for the whole screen. Nothing is stored on the device.
* **What is not sent** - frames typed or clicked into the dead link are dropped, never queued, so a keystroke cannot land after the redial. The terminal, composer, choice cards, and launch buttons say reconnecting meanwhile, and a draft stays in the composer.
* **A send across a redial** (COI-4409) - a redial's welcome is locked until the resume lands, and that lock is not a refusal: the words go back to the composer only when the daemon answers that input with its lock (`input_locked`). A send whose link dies unconfirmed shows Not confirmed with Retry (`pending-sends`). The paste-mode Enter is held by `send-outbox.ts` until the link can type, since a backgrounded phone freezes timers, and goes again when its link died unconfirmed, so an Enter lost on a stalled link still submits what was pasted. A second Enter on an empty box is harmless, and a send's one frame in a non-paste harness has no Enter to resend.
* **Newer build** - the first welcome's `version` is the build that served the page. A later welcome with a higher one sets `app.newerBuild`, and the banner offers Reload. A reload reaches the new build because the worker asks the network first for a navigation. A hosted page is not served by the daemon, so it never shows the cue.
