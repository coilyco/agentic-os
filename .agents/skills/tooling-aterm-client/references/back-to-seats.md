# Escape and Back to Seats

From a single seat, Escape and Back go to the Seats view (COI-3904). The code is the history block in `lib/app.svelte.ts` and `escapeKey` in `panels/SessionPanel.svelte`, and the `back-to-seats` journey holds each case.

## Back

* **One history entry per seat on screen.** Opening a seat pushes `{aterm: "seat", seat}`. Moving from seat to seat replaces it, so Back always lands on Seats and never on the seat before. Leaving a seat any other way steps back over its entry, so Back never returns to it.
* **Forward** returns to the seat, unless that seat has ended, which goes to Seats and drops the entry.
* **Every Back is the same history.** Browser Back, the Android back button through the webview's history, and Cmd-[ and Cmd-] in the Mac app, which the webview does not bind itself.

## Escape

Everything nearer has it first, and the seat view takes only what is left.

* **A terminal keeps it.** In the seat's terminal or the side panel's shell, Escape is the seat's: it interrupts the agent.
* **A card, dialog or reader keeps it.** Focus inside a card follows the card's own rule. A choice card's Escape cancels only when the card is focused, so leaving never answers a seat's question.
* **A draft is let go of first.** With words in the composer, the first Escape blurs it and keeps the draft. The second goes to Seats. Drafts stay per seat in storage (COI-3533), so the words are there on return.
* **A raised phone sheet closes first.** The desktop side panel is layout, kept open or closed per seat, so Escape from the transcript leaves it as it is. Escape inside the panel still closes it (COI-3820).
