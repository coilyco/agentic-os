# UTC times in local time

A UTC time in what a seat wrote shows in the reader's device zone (COI-5514). Kai, 2026-12-20: "I think treehouse might need a UTC auto-converter". It is display only: the UTC words stay as real text, so a copy, a selection, `textContent` and the records keep UTC. No zone is set anywhere.

## Forms

* `17:00Z` and `06:35:24Z`, on the UTC date of the message, or a day either side when that is over 18 hours off.
* `2026-12-20 15:30Z`, `2026-12-20T15:30:00Z` and `12-20 15:30Z`, which takes the nearest year.
* `15:30-17:30Z`, with a date on either end.

The local form carries the zone's short name, and the day when it differs from the message's local day (`Sat 09:00 PST`). A device on UTC changes nothing. Left alone: a time inside a path, a name or a `://` address, and code blocks, typed fields and `<pre>`.

## Where it shows

* **The app's own text** - transcripts, cards, notes, toasts, widgets and page titles, through `UtcText.svelte`. Hover shows UTC and a tap swaps the two. Inside a button or link the tap stays the control's.
* **A seat's sandboxed page** - `utc-page.ts` puts `utc-times.js` itself in the frame. A bare time takes its date from `document.lastModified`. A page whose framework holds its text nodes opts a subtree out with `data-utc="keep"`.
* **The raw screen** - `terminal-utc.ts` draws over the grid and never changes the buffer. The local words cover the UTC ones only where the row has room. Elsewhere the time is underlined, and hover or a tap shows the local words. Wrap converts in place, since folded rows reflow. The harness's input box is left as typed, and a time the harness or the PTY cut across rows keeps UTC.
* **Published pages** - served by coilyco/treehouse-servers from its own copy of `utc-times.js`, so change both.

The screen has no message time, so a bare time there takes today's date. Scrollback from days back reads as today.

## Tests

`src/lib/utc-times.test.ts` holds the forms and the row reading, `utc-times.dom.test.ts` the display, the tap and the copy.
