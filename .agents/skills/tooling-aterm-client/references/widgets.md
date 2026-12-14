# Seat widgets

The owner asks a seat for a widget, and it shows as a tile in the client and on the Android home screen (COI-4938). **Only the client's decoder exists so far**, in `aterm-client/src/lib/widgets.ts`. The daemon half is COI-4939 and Android is COI-4940. The design and the reasons are on COI-4938.

## Format: `treehouse.widget.v1`

A definition is `{format, title, source, every?, blocks, link?}`. It is data, never code, so one definition draws the same on every client.

* **source** - `{kind: "push"}` when a seat writes the data, `{kind: "url", url}` when the daemon fetches it, or `{kind: "mcp", server, tool, arguments}` when the daemon calls a tool. An `mcp` tool must be annotated read-only, on an mcp-beaver server in the scope of the role that last saved the widget (COI-4941).
* **every** - `15m` to `24h`, as minutes or hours.
* **link** - opens on a tap. https only, with no user name or password.

## Blocks

At most 8 blocks. An unknown type is skipped, and a widget with none left says it needs a newer Treehouse.

* **stat** - `{label, value}`.
* **text** - `{text}`.
* **rows** - `{each, title, detail?, max?}`. `each` is a path to a list, and `title` and `detail` bind against one item. At most 8 rows, and the rest are counted.
* **progress** - `{label, value, of}`. The bar is clamped to 0 through 1, and there is no bar unless both are numbers and `of` is above 0.

## Bindings

* `{a.b}` is a path through an object's own keys. `{.}` is the item itself, for a list of plain values.
* Text, numbers and booleans (`yes` and `no`) print. Anything else prints `-`.
* No expressions, conditions or formatting. The writer of the data formats it.
* Every value is one line of plain text, with control and direction characters removed, cut to 200 characters.

## The line under a tile, worst first

1. `This widget needs a newer Treehouse`
2. `Could not update // no data yet`, or `Not allowed to update` in place of `Could not update` when the daemon's `error` is `not_allowed`
3. `Seat ended // no data arrived`
4. `Waiting for first data`
5. `Could not update // as of 14:05`
6. `Seat ended, no new data // as of 14:05`
7. `Old // as of 14:05`, past twice `every`
8. `as of 14:05`, with the date first when it is not today

A seat's end stops only a `push` widget, since the daemon reads the other two itself. No block draws before first data.
