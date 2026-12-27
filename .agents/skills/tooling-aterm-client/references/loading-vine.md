# The loading vine

The growing vine is the client's one loading signal (COI-4104). Where the client is waiting on something, a vine grows. When the wait ends, whether it worked or failed, the vine stops and sits full and still, or goes with the words it sat beside. A still vine means "done waiting", never "still trying".

## The component

`src/components/Vine.svelte`, grown by `src/lib/vine.ts`. One component draws both the edge decoration and the loading signal. The edge vine stands on both sidebars: beside the left sidebar (`App.svelte`) and on the left border of the right rail while its panel is shut (`SideRail.svelte`, spot seed 6). An open panel has the vine on its drag handle (`SplitHandle.svelte`).

**The look (COI-4140)** - every vine is grown from its seed as two hanging pothos stems: Kai picked `Pothos trail` on the gate artifact. `HALFWAY` and the jasmine stay in `lib/vine.ts` as species to grow from. A species is data, so moss (COI-4120) and the canopy (COI-4122) can grow from the same engine. Each vine is grown once per seed, length, side and reach, then cached.

* **`growing`** - leave it out for decoration, which grows once. An edge vine stands on a desktop or a tablet and hides on a phone, upright or on its side. A phone draws the vine as the seat bar's lower edge instead, and `SeamVine.svelte` draws it along the other structural seams Kai approved, at 720px or less (COI-4130). Pass it for a wait: while true the vine grows, fades, and grows again every 2.6 s, and once false it sits full and still. A loading vine shows at every width.
* **`shape`** - `edge` runs down a vertical edge, `rule` runs left to right along a line it straddles and takes no height, and `sprig` is a short one in the flow beside words (`width`, 96 px by default).
* **`sides`** - `both`, `end` (below a rule, right of an edge), or `start` (above a rule, left of an edge). Pick the side with room, so a leaf never covers text.
* **Reduced motion** - the vine is drawn full and still, and the words beside it carry the state. It is always `aria-hidden` with no pointer, so every wait keeps its own words in a `role="status"` line.
* **The seat header** - `vineWaits()` in `SessionPanel` counts every loading vine growing inside the seat view, and the rule under the header grows while that count is above zero. A vine that should not feed it passes `counted={false}`. A phone folds the header away, so it has no rule. Jev chose "the seat's current view is loading" over "the seat is working" (p 0.60, confidence 0.40), so this is the call to revisit if the rule feels quiet.

## Every wait

The vine:

* **Reconnect banner** (`LinkBanner`) - a rule along the banner's lower edge. It grows while the client dials and stands still once it has stopped trying.
* **Checking a host** (`HostPanel`) - a sprig under "Checking".
* **Connection check** (`ConnectionCheck`) - a sprig under the verdict. It grows while the hops run and stays still beside the verdict.
* **Host row checking or reconnecting** (`Sidebar`) - a rule along the row. Still once the link rests.
* **Seat row starting** (`Sidebar`) - a rule along the row.
* **The roster is on its way up** (`Sidebar`) - a sprig.
* **Seat starting** (`SessionPanel`) - a sprig under the starting line.
* **Seat header** (`SessionPanel`) - the rule echoes any wait in the seat view, on a desktop.
* **Transcript first read** (`Transcript`) - a sprig.
* **Terminal tab opening or waiting** (`TerminalPane`) - a sprig.
* **Seat screen asked for again** (`Terminal`) - grows while it asks, still once it gives up.
* **Opening a view** (`ViewsPanel`) - a sprig.
* **Media loading** (`MediaViewer`, image and video) - a sprig.
* **A sent image loading** (`SentImages`) - a sprig in the placeholder.
* **Opening a page in the browser** and **restarting the browser** (`BrowserPane`) - a sprig each.
* **The whole last reply loading** (`LastReply`) - a sprig.
* **Searching every seat** (`SeatSearch`) - a rule under the search bar.
* **Opening a hosted page** (`HostedPagesList`) - a rule along the row.

Not the vine, and why:

* **Composer image upload** - `Composer.svelte` was held by COI-4102, so it waits on COI-4115.
* **Reconnecting lede on the host page** - the banner and the connection check below it each grow already, and a third on one screen is noise.
* **A host not answering** - not a wait. The verdict is in, and the connection check carries the vine while it runs.
* **Show earlier** in the transcript - the button names it, and a block appearing above the feed would move the rows the reader is anchored to.
* **A file chip's "loading"** (`TranscriptMedia`) - the image replaces the chip in place, and a vine would change the row's height while it loads.
* **Reloading a hosted page** - the page stays shown while it reloads, and the button names it.
* **Passkey, device key, fingerprint and approval waits** - the client waits on the person, not on a system, and a growing vine would say the client is busy.
* **Alert switches** (`AttentionSwitches`) - they wait on the browser's permission prompt, so the same.
* **Saving a host name, and saving a file with its percent** - a quick request the button names, and a percent says more than a vine can.
* **No roles yet** (`ConfigurationPanel`) - the client cannot tell a starting host from one with no roles, so it is not known to be a wait.
* **A seat working** - the seat's work, not the client loading. The header rule follows the view instead, as above.

## Checking it

`src/journeys/vine-wait.dom.test.ts` cuts the link at desktop and phone sizes and checks the banner vine grows, stops when the link is back, stays still with reduced motion, and never scrolls the page sideways. The connection check is easiest by hand: add a host whose requests hang (a Playwright `page.route` that holds them stands in for Tailscale being off) and watch the sprig under the verdict.
