# The visual review pass

A gallery of the client's states at phone (390), tablet (820) and desktop (1440) widths, for Kai to look at and comment on (COI-4128). It is a picture of a release, not a test: nothing in it asserts a look, and it is not the gate.

## Run it

1. `just aterm-client-review` builds the newest `aos-v*` release, or `just aterm-client-review aos-v0.733.0` builds a named ref. The build lands in `aterm-client/testbed/review/out/dist/`, stamped with the ref.
2. Every state in `testbed/review/states.spec.ts` is reached on the test bed's mock daemon and shot as a JPEG at CSS pixels, about 8 MB for the set.
3. `scripts/review_gallery.py` writes `testbed/review/out/gallery/index.html` beside the shots, with the release, its commit, the state list, and what was left out.
4. Publish `index.html` as an Artifact with the `shots/` folder as its files, then `treehouse artifact add --waiting` from a copy in the scratchpad, since the daemon reads a source only from the seat's own folders.

Each shot also carries its edge gaps: how far the nearest text or control sits from the screen's top and bottom. Content a scroller still has more of is left out. The gallery prints both under the shot and marks any under the 16px gutter (COI-4138). That is a measurement for the reviewer, not a verdict.

To refresh an existing gallery, publish to its URL. A state that fails to reach still gets its row, saying why, so one broken state never stops the pass.

## Add a state

Add an entry to `STATES` in `states.spec.ts`: an id, its group, a name, one line of how it is reached, any `MockOptions`, and a `reach` function. Reach it the way the journey that owns it does, and borrow that journey's locators. Give `only: "phone"` to a state a wider screen does not have. A state the pass cannot reach goes in `SKIPPED` with its reason, which the gallery prints at the top.

## What it cannot show

The same limits as the test bed: emulation, not a phone, and no native app chrome. The skipped list in the gallery names each state left out and why, among them the hosted build's account pages, Android plugins, MCP app views, and short-lived notices.
