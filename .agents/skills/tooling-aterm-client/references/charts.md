# Charts in the transcript (show_chart)

**A seat shows a chart by sending data, never markup** (COI-6373). The treehouse MCP tool `show_chart` takes `kind` (`bar`, `line` or `stat`), `title`, optional `source`, `x_label`, `y_label` and `unit`, then `series` (1 to 4 of `{name, points: [{x, y}]}`, 200 points each and 800 in all) or `stats` (1 to 6 of `{label, value, note}`). Anything over a cap, a non-finite number, a repeated x or an unknown kind is refused with the cap named.

**The daemon makes the view itself, so it shows for every seat** and needs no `ATERM_MCP_APPS` gateway. `chart_show {token, chart}` is judged by the seat's token like `media_show`, spends the show window, and answers `chart_shown {session, view_id, text}`. The welcome feature is `chart-views`. The view is `server treehouse`, `tool show_chart`, `resource_uri ui://treehouse/chart`, so a client pairs it with the step `mcp__treehouse__show_chart` with no gateway entry. It has no server behind it, so a `view_call` on it is refused.

**One renderer ships in `aterm/chart_view.html`** (embedded in the daemon), vanilla SVG speaking the ext-apps handshake. It draws light or dark from the host's `theme` (and `host-context-changed`), the fixed categorical palette in slot order, a readout per mark (hover, or the arrow keys, Home and End), a Table toggle with a real `<table>`, a legend for 2 or more series, and a `Source:` line. Every model string reaches the page through `textContent`. It sizes from its own width and reports `size-changed`.

**The tool result is the fallback and the record.** It is a short text table (the title, kind and source, then one row per x), so a client without views, or a step showing a few lines, still carries the data. `structuredContent` holds the normalized spec. A late client gets the view and its result replayed like any other, and a view restored after a holder re-adopt keeps drawing because it needs no gateway server.

Tests: `aterm/chart_test.go` (caps, text, frames, replay, refusals) and `aterm-client/src/lib/chart-view.test.ts` (the shipped HTML run under jsdom: handshake, 24 bars, keyboard readout, table, stat, hostile labels).
