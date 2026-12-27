# The transcript read

**The daemon reads a seat's conversation from the harness's own files, so the client shows prompts, replies and tool steps with full output.** It serves Claude, Codex, opencode and goose seats. The seat's PTY stays the seat, and this is a read-only lens (COI-3532). Code: `aterm/transcript*.go`. Fixtures and the replies a client's mock replays: `aterm/testdata/transcript/`.

## The frame

* **Feature** - `transcript` in `welcome`, so an older daemon is detected.
* **Request** - `{type: "transcript", id, session, limit?, before?, since?}`. `limit` is 50 by default and 200 at most. `before` and `since` are opaque cursors, and never both.
* **Reply** - `{type: "transcript", id, session, reader, items, cursor, older?, more?, updated_at}`. `reader` is `claude`, `codex`, `opencode` or `goose`.
* **Order** - items are oldest first in every reply. A request with neither cursor returns the newest page. `before` (the reply's `older`) returns the page before it. `since` (the reply's `cursor`) returns what was written after.
* **Gate** - the same as `send`: a remote device needs its passkey, since tool output can hold secrets.

## From a script

`treehouse transcript <seat> [--limit N] [--since C | --before C] [--json]` (COI-5605) sends this frame and prints the reply, the same items for every harness. It is not a security scan: thinking, subagent lines and attachments are left out and text is cut at 64 KiB. `treehouse transcript --stores --json` names each recorded seat's raw store instead: a claude or codex file, or an opencode or goose database with the seat's session id. It reads the ledger, not a seat, so a security scan can walk every harness's unredacted bytes.

## An item

`{id, kind, text?, at?, model?, complete?, from?, for?, shared?, tool?}` with `text_bytes` and `truncated` when the text was cut.

* **kind** - `prompt` (Kai's), `reply`, `tool`, `note`, `peer`.
* **id** - the harness's own, stable. A running tool keeps its id, and the finished one replaces it in place.
* **text** - cut at 64 KiB on a rune boundary. A reply carries at most 1 MiB of text in all, oldest items dropped first.
* **complete** - on a reply: the turn ended.
* **model** - Claude: on each assistant line. Codex: the turn's model. opencode: the assistant message's. goose: the message's requested model.
* **tool** - `{name, class, summary, full_summary?, ok?, output?, output_bytes?, truncated?, diff?, args?}`.
  * `class` is `shell`, `edit`, `read`, `search`, `mcp` or `other`.
  * `summary` is built here (`Ran just gate`, `Edited reply.go +12 -3`), so a client needs no harness vocabulary.
  * A shell summary starts after any leading `cd <dir>` joined by `&&`, `;` or a newline, since a seat's scratchpad path would take the whole line. A bare `cd` stays. `full_summary` carries the command as typed, only when the two differ, and Verbose shows it (COI-3738).
  * `ok` is true or false, and absent while the tool runs or when the harness cannot say.
  * `args` (COI-5605) is a string map of `file_path`, `notebook_path`, `path` and `skill`, each cut at 4 KiB. Only claude and goose fill it so far, and an edit body never enters it.
  * `diff` is `{files, added, removed}`, counts only. The patch text is not sent. An edit carries no `output`.
  * `output` is cut at 64 KiB with `truncated` and the full size in `output_bytes`.
* **Left out** - reasoning and thinking, attachments, subagent lines, and the harness's own bookkeeping.

## Peer messages

Anything another seat sent is `kind: "peer"` with `from: {role, identity}`. **Unstamped input is Kai's** and stays a `prompt`.

**Peer messages belong in a seat's main view** - Kai, 2026-11-30 (COI-4091), reversing the earlier rule that they never did. A seat another seat started showed only "No messages yet" in Focus, because the message and the whole turn answering it were left out. The client now shows the message with its sender's creature, and the answer as an ordinary reply. The daemon's `for` and `shared` are unchanged, and the client no longer filters on them.

* **`sent_at` and `late`** - [when it was sent](message-text.md#send-time-and-age), and whether it waited too long. `at` stays the delivery. Absent means unknown.
* **What marks one** - the stamp `[from <role> <identity>, <time>]` that the daemon builds in `envelope()` for every line it types into a seat (treehouse send, MCP `send_message`, daemon notices and relays, feedback), and that a body cannot forge. Claude's own cross-session message carries a structured `origin.kind: "peer"`, resolved to a role through the ledger, with the bare name as `identity` when the ledger does not know it. A message queued while a Claude turn ran is a `queued_command` attachment and is read the same way.
* **`for`** - on a reply, tool or note that answers a peer message: that peer item's id. Absent means the item answers nobody.
* **A peer that starts its own turn** (the seat was idle) is answered by the whole turn, so every item until the next prompt carries `for`.
* **`shared`** - set only with `for`, when the peer landed inside a running turn. The files cannot separate what answers it from what continues Kai's earlier task, so only the model's **immediate response** to it carries `for` and `shared: true`, and the work after that carries neither. Tagging everything until the next prompt marked 146 of 159 peer-tagged items on a busy seat, which told the client nothing.
* **How it is derived** - Claude follows `parentUuid` (a queued message is a `queued_command` attachment), opencode follows the assistant message's `parentID`, Codex follows `turn_id` and the order of items in the turn. goose takes typed input between turns only, so the last prompt decides.

## How each harness records a tool step

* **Claude** - a `tool_use` block in an assistant line, and its `tool_result` block (with `is_error`) in a later user line. That line also holds a richer `toolUseResult`: edit hunks for the diffstat, `stdout` and `stderr` for Bash. One content block is one line, so a reply is several lines sharing `message.id`, merged into one item.
* **Codex** - the typed `item_completed` events, not the raw `response_item` calls: `CommandExecution` (`status`, `exit_code`, `aggregated_output`), `FileChange` (`unified_diff`), `McpToolCall`. There is no error flag, so `ok` comes from `status` and `exit_code`.
* **opencode** - a `part` row with `type: "tool"` and `state: {status, input, output, metadata}`. `status` is `completed`, `error` or `running`, and a bash `metadata.exit` other than 0 is not ok.
* **goose** - a `toolRequest` part and, in a later user message, its `toolResponse`, both in `messages.content_json`. goose's own tools are `shell`, `write`, `edit`, `tree` and `read_image`, and an extension's is `server__tool`. A shell's `structuredContent.exit_code` other than 0 is not ok, and a message with `userVisible: false` is left out.

All four stores are the harness's own and unversioned, so a field not named in the readers is never read.

## Cursors and polling

* **Cursor** - opaque. A byte offset for Claude and Codex, a creation time and part id for opencode, a creation time and message row for goose. A client never builds one.
* **Poll `since`** every 2 seconds while a view is open. An unchanged file answers without reading. There is no push yet.
* **A running tool** holds the `cursor` back to before it, so the next `since` returns the tool again once it ends.
* **Large files** are read from the end in a growing window, never whole.

## Refusals

An `error` frame with a `reason`, and the client falls back to the screen on any of them.

* `no_transcript` - no file for this seat.
* `ambiguous` - two seats share one folder, so which session is this seat's cannot be told.
* `unreadable_format` - the file is not a format the reader knows.
* `unsupported_harness` - a harness with no transcript the daemon reads.
* `bad_cursor` - a cursor this daemon did not issue, or one past a replaced file. Fetch the newest page again.
* `passkey_required` - a locked remote device.

## Search

`transcript_search` finds a phrase anywhere in the same files and hands back a `before` cursor per match. [transcript-search.md](transcript-search.md) (COI-3797).

## Refs

`link_resolve` turns a ref in a reply into its live title and status. [link-resolve.md](link-resolve.md) (COI-4760). A web address in any message, a seat's included, gets a card from `link_preview` with no tap, and a Treehouse page address in any message hydrates locally. All of it is specified in [link-preview.md](link-preview.md) (COI-4809, COI-5135).

## Changing it

Run `UPDATE_GOLDEN=1 go test -run Transcript ./aterm` to rewrite the goldens, and read the diff. The fixtures are real file structure with text, paths and ids replaced, because this repository is public.
