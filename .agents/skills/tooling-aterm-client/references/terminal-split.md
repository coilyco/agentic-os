# Terminal split and side-tab defaults

The Terminal tab sits beside Views and Browser in a seat's side panel (COI-2499). Source: `src/lib/side-tab.ts`, `src/lib/terminals.ts`, `src/components/TerminalPane.svelte`.

## Default tab by role

* **Table** - `ROLE_DEFAULTS` in `side-tab.ts` is the only place a role name picks a tab. `sysadmin-*` opens Terminal and `frontend-*` Browser. Every other role, and a `frontend-*` seat with no page open, opens Views when the seat has one and Terminal when it has none (COI-4473, decided once when the seat opens). A stored pick is kept even when its tab is empty.
* **No shell behind a closed sheet** - a phone's sheet stays mounted while put away, so the Terminal pane mounts only once the sheet has been raised.
* **Override** - clicking a tab remembers it per role in `aterm.side-tab.v1`, so every instance of that role opens on it. The role's default never overwrites a stored pick.

## Pane states

The worst state is checked first (`paneState`). Each has words in `paneText`.

* **unsupported** - the welcome's `features` lacks `terminals`, a daemon older than COI-2498.
* **waiting** - the welcome or the first terminal list has not arrived. The pane opens no shell before then, or a reload would start a second one.
* **opening, refused** - a spawn in flight, then the host's reason with Try again. An unanswered spawn becomes a refusal after eight seconds.
* **locked** - the typing guard refuses this browser. An existing shell can be watched, and no new one is offered.
* **closed, ready** - none beside this seat. Choosing the tab opens one unless Kai closed it, which `aterm.terminal-closed.v1` remembers.
* **live, ended** - a shell, or a read-only one with Open a new terminal. A shell that drops out of the list is shown as ended at once, and its exit code fills in when the `exit` frame comes, since the daemon fixes no order between the two.

## The frame

Terminals arrive in the `sessions` frame's own `terminals` list, never in `sessions`. With `terminal-label` in the welcome, spawn sends the seat as `label` and `applyList` reads it back, so any device finds the shell. Without it the client keeps terminal id to seat in `aterm.terminal-seats.v1` from the `spawned` reply, and a second device sees the shells without that association. A remote device is refused with `remote_terminal` unless a user-verified passkey assertion finished on its connection within 5 minutes (COI-6224, [resume](resume.md)). The refused pane then offers Unlock with passkey, which asserts and asks again (COI-6219). The Android app page is `https://tauri.localhost`, so it cannot assert and keeps Try again.

## Split and keyboard

The split handle is a window splitter. Drag, Left and Right (Shift for larger steps), Home, End, or double-click to reset. The width is remembered in `aterm.side-width.v1`. Below 1000px the handle goes and the panel is a bottom sheet instead. The shell takes Tab, so Ctrl+Alt+Left returns focus to the composer and Ctrl+Alt+Right enters the shell.

## Mock host modes

`?terminals=` picks one: `ok`, `early` (reply before the list), `off` (no channel), `refuse`, `remote` (the daemon's `remote_terminal` refusal, which every phone gets), `silent` (never answers), `mute` (no first list), `locked` (typing refused). They script COI-2498's frame, with the list ahead of the `spawned` reply and the exit.

## One button, one sidebar (COI-4088)

Kai, 2026-11-30: almost everything about a seat's settings goes into the sidebar, on phone and desktop.

* **A phone's button** - one 44px square at the right end of the seat bar and on the landscape rail (`SidebarToggle`, `#side-toggle`). Its name says open or close. `seat-sidebar.svelte.ts` holds the open seat's state, so the button can live in the bar while the panel lives in the seat.
* **A wider screen's rail** (`SideRail`, COI-4717) - over 720px, a 68px column at the right edge, full height, with a button per view, Find and More at its foot, and an expander that names them row for row. The panel and the names come out to its left, so no button moves. Pressing the view already showing closes the panel. Below 1000px the panel is a drawer over the seat from the rail's edge. Escape puts away the names, then the panel.
* **Inside, above the tabs** (`SeatSettings`) - View (the five choices), Find, Pin, Reload connectors while it is offered, Close while the seat is fully idle (a phone asks in its sheet), and Send feedback. Find and Send feedback put a phone's sheet away first, since it covers what they open.
* **The top band is empty** - it keeps its height for canopy styling, with a heading only a screen reader hears. The left sidebar already names the seat. The phone bar keeps the seat switcher. On a phone there is no strip: the sheet is out of sight until the button raises it, up to the seat bar. Over a seat, Send feedback leaves the left sidebar and the phone menu, which keep it on the host pages.
* **The action row is a grid** (COI-4153) - View, Find, Pin and Reload connectors share the sidebar's width in equal columns, two across at the panel's own width with an odd last button spanning, and one row once the panel is dragged to about 520px. Close and Send feedback take the whole row, so every outer edge lines up. The open View menu, a note and the reload question are left out of the count. Checked by the `settings-row` journey.
* **Keyboard** - Enter on a phone's button opens the sheet and moves focus to its view menu. Enter on a rail button moves focus to the panel's heading. Escape closes it, and focus returns to the button.
* **Checked by** `src/journeys/side-panel.dom.test.ts`. Layout at 320px is looked at by hand.

## When the tabs do not fit (COI-3865)

* **A badge sits on its icon's corner** on the rail, a count as a small bubble and "live" as a dot still in the accessible name. A phone's view menu shows the same badge on each row.
* **Never a row of tabs** (COI-4144) - a phone's one button names the view showing, and its menu lists every view with its badge as 44px rows. Arrows, Home and End move, Enter picks, Escape puts the menu away and leaves the panel open. A wider screen's head only names the view the rail picked.
* **One green rule per section** - the 2px rule is the head row's own, edge to edge under the name and the close button, for every view (COI-4152). The shell's vertical padding sits on xterm's own element, the one FitAddon subtracts, so the first row clears the pane header by 12px at every size (COI-4148).

## Closing the panel and its page (COI-3820)

Kai, 2026-11-28: "I dont see an option to close the sidebar browser." Beside the seat, only one button in the header closed it then.

* **Close** - on a wider screen, an X in the panel's head, a 44px target named Close the side panel, which returns focus to the view's rail button. A phone's sheet has no X: its bar button closes it, and so does Close the sidebar in the view menu, since an alert can cover the bar (COI-4473).
* **A phone's header is the view's name alone** (COI-4473, Kai's pick). The view menu also holds Find in output, More for the seat, End the shell while one is live, and Close the sidebar. The shell's own title row shows only for a `!` line, and the Ctrl hint never shows on a touch screen.
* **Escape** - closes the panel beside the seat as it puts the sheet away, from the settings, the tabs and the Views and Files tabs. The shell and a driven page keep Escape (`escapeAnswered` in `sheet.ts`).
* **Kept per seat** - `aterm.side-open.v2` holds each seat's choice, the newest 100. A seat with none falls back to the device-wide `aterm.side-open.v1`. A sheet starts put away on every load, as before.
* **Close page** - on a host whose welcome lists `browser-close`, the Browser tab's bar offers Close page. It sends `browser_close` with the seat, and the host ends that page and answers `browser_state` `none`, which reads "You closed the page." A page the seat is driving asks first, with focus on Keep it so a second Enter ends nothing. A page this screen holds closes at once. The daemon half is COI-3828 ([browser.md](browser.md)), and the mock's `browserClose` option models it.

## A file dropped on the shell (COI-6292)

Dropping a file on a live shell uploads it to the host the shell runs on, with the [`file_upload`](file-upload.md) frames, then types its path single-quoted at the cursor in one `input`. It never sends Enter, so the line is read before it runs. Several files go on one line. Source: `src/lib/terminal-drop.ts`, `TerminalPane.svelte`.

* **Where it lands** - the connection that holds the shell is the one that uploads, so a shell on a linked host gets a path valid on that host. The file stays in that terminal's `images/` directory until the shell ends.
* **The cue** - a dashed outline while a file is over the pane. The pane takes the drop, so the composer attaches nothing.
* **Refusals** - the host's reason shows under the shell, and nothing is typed. A read-only browser says it can only watch. A path with a control byte is not typed.
* **Checked by** `src/journeys/terminal-drop.dom.test.ts`, and the daemon half in `aterm/daemon_terminal_upload_test.go`.

## Left-sidebar terminal

## A staged command (COI-3306)

A seat's `stage_command` types a command on the input line of the shell beside it and sends every client a `staged` frame: `session` the shell, `label` the seat, `body` the command, `text` the note. The client keeps it in `app.staged` by seat. Source: `src/lib/staged.ts`, `TerminalPane.svelte`.

* **For the seat on screen** the Terminal tab comes forward (raising the sheet below 1000px) and the cursor goes into the shell, so Enter is one key. A stage for another seat only waits: opening that seat's Terminal shows it.
* **The note sits above the shell** with the command and the seat's words, amber because it waits on a person. It is never typed.
* **It goes when the line does.** The daemon sends nothing when a line is run, so the client reads what it types: Enter, Ctrl-C or Ctrl-U, as the daemon [counts a draft](kai-draft.md), and not a newline inside a paste. A closed or ended shell hides it.

Not built, since Kai is undecided. A host terminal would be an entry with no seat label in `app.terminals`, shown by the same pane and `Terminal.svelte` with an id of its own. Only `terminalFor`, which finds a seat's shell by label, would need a sibling.

## Motion beside it

Nothing may animate a size around a terminal. See [motion.md](motion.md).
