# How long a seat has been in its state, its last reply, and what it says it is doing

Daemon fields the seat rows and the pinned reply read (COI-3289, COI-3303, COI-3339). All ride the session view in `list` and in every pushed `sessions` frame.

## State age

* `state_seconds` is how long `state` has lasted, as the daemon saw it. Absent from a daemon without feature `state-age`, and `0` is a reading.
* Counting starts when the daemon first sees the state. After a daemon restart it counts from the restart, and a seat still starting counts from its start.
* The daemon looks at each seat five times a second and pushes a `sessions` frame the moment `state` flips, so a client need not poll.
* `prompt` holds across a repaint. A card that is gone for under 1.5 seconds still reads `prompt`, and a card that closes reads `prompt` 1.5 seconds longer, so "waiting 4m" does not reset on a flicker.
* Flips are rare. `busy` to `idle` needs three quiet seconds, and a working claude shows its interrupt hint, which keeps it `busy`.

## Last reply

* `last_reply` is the first line, as before, and `last_reply_at` (RFC 3339) is when that reply ended. Claude's transcript stamps it. For other harnesses it is the transcript file's modification time when the reply was first read. Feature `last-reply`.
* The whole text is fetched, not pushed, so the `sessions` frames stay small. Send `{type: "last_reply", target}` and read `{type: "last_reply", reply: {session, text, truncated, at}}`. Fetch when `last_reply_at` changes.
* `text` is cut to 8 KiB on a rune boundary, and `truncated` says so. A seat with no finished reply yet answers empty text and no `at`.
* **Drawn as markdown (COI-3543).** `src/lib/markdown.ts` parses a reply to a tree and `Markdown.svelte` and `InlineText.svelte` draw it node by node, so no HTML string is built and raw tags stay visible text. Only `http`, `https` and `mailto` addresses become links. The pinned line and the sidebar preview use `parseLine`, which treats a cut as expected so no half mark shows. Every code block carries a Copy button in its top-right strip that copies exactly the block's text, reads Copied, and selects the text where the page cannot write the clipboard (COI-3952, `CodeBlock.svelte`, journey `code-copy`).
* **What counts.** The prose a seat wrote since its last tool result, in its last finished turn. Narration before a tool call is dropped. A turn that ends in tool calls with no closing prose keeps the earlier reply. Messages a seat sent to other seats are tool calls, not replies.

## Background work

* `background` is how many background tasks the seat's footer counts (shells, monitors, read off the `⏵⏵` line of a claude seat, 2026-11-09). A seat waiting on CI reads `idle` and `background: 1`. Feature `background`.
* **Absent means unknown, never zero.** Absent from an old daemon, from another harness, from a footer cut by the terminal width, and while a card or startup screen hides the footer. Offer one-tap close on `background: 0` alone.
* A `close` of a seat whose checkouts hold commits on no remote or changed files is refused with `reason: "unpushed_work"` (feature `close-unpushed`). Show the error text, and send the close again with `force` only after a confirm. Only the seat's own checkouts count (COI-3784, COI-3918). When its process works in an aos session shadow, those are the clones in that shadow's `projects`, at most two levels down. Otherwise only the checkout its working directory is inside counts, never a clone beside it, so a seat launched in the shared projects root is not held by an untracked file in an unrelated clone. In each checkout only the current branch counts, since a shadow shares its other branches with every seat, and a branch whose changed files already read the same on the default branch, as after a squash merge, counts as pushed. A branch with no net change still counts. A clone or worktree the seat made under its shadow's scratchpad (`tmp/*/s/*/scratchpad`, one or two levels down) counts the same way (COI-6052). The refusal names the checkout and the branch (COI-3639).
* `{type: "reopen", target: "name@ref"}` resumes a closed seat headless, whatever its harness, answered `reopened` with `role` and `seat`. It claims a fresh name, so find the seat in the next `sessions` push. Refused with no conversation on record, or while the name is live. Feature `reopen`.

## Notify

* A coordinator seat pings Kai with the `notify_kai` tool, `{type: "notify", token, title, body}` on the wire (feature `notify`). The daemon sends clients on the `sessions` channel `{type: "notify", notify: {id, session, role, identity, title, body, at}}`: `at` is RFC 3339, `id` is unique per notify so a client plays it once, and title and body are cut to 60 and 140 characters with control characters dropped. The daemon keeps each one (see the next bullet). The `notified` reply counts `delivered` as the clients offered it, which is not display, then `broker` (`sent` is handed to the link, with no receipt, else `no_link`, `unsupported` or `off`) and `push_leg` (`disabled`, `no_subscriptions`, `pending`, or `settled` with `tried` and `accepted`), waiting up to three seconds for the push services (COI-6377).
* **Kept and replayed (feature `notify_replay`, COI-6389).** Each notify is kept in `notifications.json` beside `pins.json` (`aterm.notifications.v1`, newest 200, 7 days, 0600, temp file and rename), so a ping sent with no client attached is still found. On `subscribe` to `sessions`, right after `pins`, every unseen one is sent oldest first as `{type: "notify", notify: {...}, replay: true}`. A client skips the chime and the system notice for `replay`. `{type: "notice_seen", id, notify_id}` marks one seen for every client and answers `{type: "notice_seen", id, unseen: [...]}`, and the same frame with no `id` goes to every other client. An unknown id changes nothing. The write is gated as `pin` is: `passkey_required` for a locked device, `session_descendant` inside a seat.
* **Ask and log (feature `notify_log`, COI-6416).** A notify may carry `needs_you` (bool), `deadline` (RFC 3339, refused with `bad_text` unless `needs_you`) and `link` (an https URL, at most 300 characters). The event then has `needs`, `deadline` (UTC) and `link`, each omitted when unset, and a client reads a missing `needs` as FYI. `{type: "notify_log"}` answers `{type: "notify_log", id, pings: [...newest first], seen: [ids]}` for any attached client: every kept ping, seen or not, with the ids among them a person has cleared. A deadline in the past does not drop a ping, so the log lists it and the client marks it past. Clearing a row is `notice_seen`.
* Web Push goes out too, whether or not a page is attached: `kind: "notify"`, the same `title` and `body`, `tag: "aterm-<session>"`, and `note`, the notify id, so the worker shows it as it is and a tap opens that row (or the seat when the daemon predates `notify_log`). The broker leg sends `note` on the `treehouse.reg.event.v1` notify only when its `ready` lists `notify-note`, and the phone push carries it as `note`.
* Only a role the roster marks `pinned_by_default` may send one, looked up by the token's role slug. The seat's refusal carries `reason`: `not_coordinator`, `too_soon` (one per seat per 10 seconds), `bad_text`, or `roster_unavailable`, which fails closed. Until an agent-compose release carries the attribute no seat may.
* The tool's bar: a real decision or a result that needs Kai, never routine status. A seat's own waiting sounds or notifies nothing.

## Roster

* A role in `aterm.roster.v1` may carry `pinned_by_default: true`, agent-compose's role attribute, set for the coordinator. Absent means false, so an older roster pins nothing. A person's own pin or unpin wins over it. It may also carry `opens_on` (`messages`, `views`, `browser` or `terminal`) from `aos-cli/roles/roles.json`, the tab the client opens that role's seats on. The client opens a tab it has, else its own default, and keeps no role name (COI-3631).
* **Deltas** (feature `sessions-delta`, COI-3992) - a `subscribe` to `sessions` with `delta: true` gets the whole roster first, then `sessions_delta` frames: changed seats in `sessions`, ended ones by name in `removed`, and the daemon's `now`. A push in which only the clock moved, or a busy seat printed, sends nothing, except a seat crossing 30 seconds of quiet either way, which a 5-second tick catches for delta subscribers only. So a client counts `quiet_seconds` and `state_seconds` itself from each view's `quiet_since` and `state_since`, offset by `now`. A change to the terminals or dead lists sends the whole roster again. At 60 seats a full push is 27,943 bytes and a one-seat delta 559. A client that does not ask gets every push whole, as before. `ping` (feature `ping`) answers `pong` with the same id: frames on one connection are handled in order, so it proves earlier input landed, as `list` does, without the roster. The client asks whenever the welcome lists the feature (COI-4030). It anchors each seat's counters at the moment that seat's own view arrived, so a seat a delta leaves out keeps counting, and the daemon's clock is never trusted against the phone's.

## Launch origin

* `origin` is `window` or `headless`, how the seat was launched. Feature `origin`. Absent means unknown: an older daemon, an older launcher, or a seat adopted from a holder an older daemon started. The client shows none of it: Kai had the origin box taken out of the rows, the header and the phone bar on 2026-11-30 (COI-4039).
* `window` is a seat the `treehouse` launcher started in a terminal window and attached to. `headless` is a seat started with no window: a `launch` frame from the app, `treehouse send --launch`, `treehouse resume --headless`, `treehouse bypass`. The daemon cannot tell the app from those other headless launches, so label it "no window", not "app".
* It is a fact of the launch. Attaching or detaching a client never moves it, and it survives a daemon restart, since the holder keeps it.

## Activity line

* `activity` is one line the seat wrote about what it is doing, and `activity_at` (RFC 3339) is when it set it. Both are absent until the seat sets one. Feature `activity`.
* A seat sets it with `treehouse activity "<text>"` and empties it with `treehouse activity --clear`. On the wire that is `{type: "activity", token, text}`, answered by `{type: "activity", session, text}` where `text` is what was stored. Empty `text` clears.
* Only the session's own token names the session. There is no target, and the daemon never reads the line off the screen, so a seat's output cannot set it.
* The daemon cuts the text to **57 characters** (runes, not bytes) and drops control and format characters. A line break or tab reads as one space. The cut is plain, with no ellipsis added.
* Setting pushes a `sessions` frame at once. Setting the same text again moves `activity_at` and pushes, which is how a seat says the line is still true. The age is `now - activity_at`, and a client decides what counts as stale.
* The line ends with the session, and a daemon restart drops it too, since it is held in memory. An adopted seat shows none until it sets one again.

## The screen detector (COI-3788)

Beside `state`, each session view carries `tui`, one detector's reading (`aterm/screenstate.go`). `choice`, `permission`, `mcp_menu`, `resume_picker`, `login` and `update_prompt` hold the seat for a person, so `state` reads `prompt` and a message waits. `busy` is recent output or the harness's spinner. `idle` needs the harness's own empty input box, and a screen no signature matches reads `unknown`, never a guess, which stays `idle` in `state`. Each harness carries its own signatures, tried in order, and a sign-in screen reads before the seat is ready. A claude screen ending in the live input box holds no dialog, since a dialog replaces the box, so dialog words a reply, a draft or tool output shows match nothing (COI-4426). Claude's are tested against real 2.1.332 screens in `aterm/testdata/claude-screens`, named by state. The client's choice card and menu card follow `tui` ([choices](choices.md)).

**Quoted card words (COI-4927).** A message the daemon types can quote a card, and a seat with no input box on screen read that as its own card. The detector now discounts a stamped message that shows whole, matched with spaces and borders ignored (`aterm/card_echo.go`). A session keeps the last 8 that quote card words, over a restart.

It errs toward holding, since a missed card lets Enter answer it. A quote still holds the seat when it is scrolled part way off, redrawn by the harness, or typed by Kai, whose words are unstamped.

## Blocked seat (COI-4764)

A director seat hears about a seat waiting on a person, so it does not sit unseen.

* **What counts.** A choice, permission, MCP menu, resume picker or sign-in screen held 45 seconds, or no input box 3 minutes after launch. A director's own seat never counts, nor one typed into just now.
* **Who hears.** A director on the same host, else the first linked host that has one. It hears once for each wait, and with no director up the daemon tries again each minute.
* **What it says.** One `[from aterm daemon]` line with the seat, the kind and the prompt's words, quoted and capped as data.
* **Goose.** Its approval menu now reads as `permission`, so a queued message is held instead of typed into it.
* **The client's half (COI-5390).** A seat still `starting` after the same 3 minutes (`stateSince`) reads "waiting at its start screen" in the sidebar and the overview, with no spinner. It sits under Waiting, since only a person can answer the screen, and the open composer drops its working ring and "is working" line (COI-5394). The grouping is `groupOf` in `overview.ts`, and moving the seat to Done is one line there. The launcher's own `[y/N]` update prompt is no harness's, so `launcherScreens` names it `update_prompt` for every seat while it is the last thing on the screen (COI-5463). Such a seat reads "waiting at the update prompt" and stalls at 45 seconds, the daemon's `heldGrace`, and a sender hears it is at a startup dialog.

## Mail queued behind a card (COI-4917)

A card takes no input, since the Enter that submits a message would answer it. So mail behind one waits, and the daemon alerts the operator instead. It goes out as a notify does: attached clients, Web Push and the broker, titled for the seat, so a tap opens the card.

* **Pressing mail.** A send marked `urgent`, or carrying a `deadline` (`--urgent`, `--deadline 16:31Z`, or the `send_message` fields, feature `send-alert`). It alerts for a seat of any role once the card has stood 15 seconds, and each newer pressing message alerts again.
* **Interrupting send.** `treehouse send --interrupt <seat> <msg>` (feature `send-interrupt`, director only) types Esc into a busy seat, waits up to 8 seconds for it to leave busy, then queues the message as the next prompt. It refuses a seat on a prompt (Esc would answer it) or holding Kai's draft, and refuses `--new`, `--launch` and `name@host`. A seat still busy after Esc fails the send with nothing queued. Mail already queued on that seat still lands first.
* **Dispatch ack.** `treehouse send --ack 5m` tells the sender when the target stays silent, and `treehouse sweep` lists open records whose owner seat is gone ([handoff-ack.md](handoff-ack.md), COI-5985).
* **Ordinary mail.** Alerts only for a coordinator seat (`pinned_by_default`), whose card already pushed once, so the first summary waits 10 minutes.
* **Repeats.** While mail still waits, again after 10 minutes, then 30, then hourly. Nothing queued means no repeat.
* **The words.** `Deadline 16:31Z passed. 3 queued, 1 urgent, from Whale, Vera +1. Card up 2h5m.` It carries no message text, so no body reaches a lock screen.
* **Held back** while someone is typing at the seat. Composer sends do not count as queued.
* **Older peers.** A cross-host send to a daemon that predates the marks says so in its reason. A brokered phone gets the broker's wording (COI-3557).

## Reload connectors (COI-3787)

`reload` (feature `reload`, `treehouse reload <seat>`, Reload connectors under More) restarts a seat on its own conversation, as `treehouse resume` would, under the identity it had. It refuses a seat whose `tui` is not `idle` unless forced, and one holding Kai's draft, her recent typing, messages, or no conversation to resume even when forced, so nothing ends that cannot come back. It then waits up to 90s for `tui` to read `idle` and says which it saw. Claude reads its claude.ai connectors at start, so one added since reaches the seat. The daemon cannot see a tool list, and the reply says so.

## Usage limit (COI-4036)

A codex seat whose last turn ended on its plan's usage limit carries `limit` on its session view, `{until, over}`. The daemon reads it from the rollout it already tails for `context` (`aterm/usage_limit.go`). The turn's `task_complete` error says `usage_limit_exceeded`, and `until` is the latest `resets_at` of a window at 100 percent in the last `token_count` whose `limit_id` is `codex`. A `premium` count with null windows follows that one, so it is skipped. `until` is absent when no window was full, `over` is set once `until` has passed, and a new `task_started` clears `limit`. The client shows it as the summary of the seat card as `⚠ limit until 1:50 PM` in the device's time, and `⚠ limit over at 1:50 PM` once its own clock passes `until`. `treehouse agents` prints the same in local time. A claude seat carries `limit` only while it sits on the usage-limit menu (COI-5354): `{card: true}`, plus `until` and `over` when the line above it says `resets Dec 18, 10pm (UTC)`. A reset with no date counts forward from when the seat reached the menu, and one in a zone the host does not know leaves `until` off. `treehouse agents` prints `at the usage-limit menu, limit over at 10:00PM`. The menu has no timeout, so a seat left on it holds every message queued behind it (COI-5364). The daemon's watcher presses Escape, the menu's own cancel, once the reset is a minute past and nobody has typed for 45 seconds, and tries twice, 30 seconds apart. It never presses Enter, since the menu's other rows can switch the seat to paid usage. If the menu is still up after two tries, or its reset is unreadable and it has stood an hour, a director is told once. A menu whose reset is ahead is left alone. Resuming a codex seat is still by hand (COI-4042). Each harness's half sits behind `usageLimits` (`aterm/usage_limit_harness.go`): goose is a stated no-op until a limit screen or record of its own is captured (COI-5603).

## Harness notices and settings (COI-4107, COI-4108)

What a harness shows its user and never writes to its transcript, read in `aterm/harness_state.go`. Claude only so far. Its transcript records no warning, and no `/effort` or shift+tab change either, so the screen is the live source (checked against 2.1.332, 2026-11-30).

* `notices` is `[{text, since}]`, the warnings the seat printed at column 0 under `⚠`, such as `1 MCP server needs authentication · run /mcp`. Feature `notices`. Each one stays open until Kai dismisses it, or until the screen shows the welcome banner without it, which means the warning cleared. A screen scrolled past the banner clears nothing. `{type: "dismiss_notice", session, text}` closes one, and empty `text` closes all. It answers `notice_dismissed`, needs a typing connection, and pushes `sessions`. A dismissed text stays quiet until it leaves the screen and comes back.
* `harness` is `{mode, model, effort}`. Feature `harness`. **An absent field is unknown**, and the client shows it as "unknown". `mode` is the footer's (`⏵⏵ bypass permissions on` reads `bypassPermissions`, `⏸ manual mode on` reads `default`, `plan`, `acceptEdits`, `auto`), falling back to the transcript's `permission-mode` line. `model` and `effort` are the newest of the screen and the transcript: the welcome banner (`Sonnet 5.5`) and the effort mark (`◐ medium · /effort`), against `/model` and `/effort` answers in the transcript. Both fall back to the latest request's `requestedModel` (`claude-opus-5-5`) and `effort`. So a value reads as a display name or an id depending on its source, shown as given. A screen reading lands within 200ms, and a transcript reading within 4s. The client lists all three under Context in the seat sidebar's More menu (COI-4117), only for a host whose welcome lists `harness`.

## A seat held at a card keeps its queue (COI-5354)

`treehouse close` refuses a seat holding an undelivered message, and `--force` does not lift it. A seat at a menu holds each message sent to it as `held`, so one nobody answers cannot be closed. Three director verbs empty it, each for the operator's client or a `prod-director` seat on this host (frames `queue`, `redirect`, `drop`, with a feature of the same name):

* **`treehouse queue <seat>`** prints each message with its id, sender, age and body, `--json` for a record. A timer or answer the seat armed for itself is marked `own`. Kai's composed messages print without their text unless her own client asks.
* **`treehouse redirect <from> <to>`** moves each message not being typed to the end of `<to>`'s queue, which must be a seat of the same role. A daemon line above the body names the seat it was sent to and who moved it, and the sender gets a receipt saying where it went. Own timers and Kai's words stay. `<to>` may be `name@host` for a seat of the same role on a linked host (COI-5371), listed first like a close: each message goes over the mesh as `mesh_redirect` under its original sender's stamp, the sender's receipts come back through the moving host, and a refusal from that host puts the message back and ends the run. `<from>` stays on the host that holds the mail, so a director on the other host runs it there.
* **`treehouse drop <seat>`** discards the rest, and cancels any timer among them.

Before a close, `treehouse timer list` on the seat records the timers it still holds, since a close loses them.
