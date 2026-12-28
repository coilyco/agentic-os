# Kai's draft in a treehouse seat

How the daemon decides a seat holds Kai's unsent draft, the `operator_drafting` flag on a session row (a daemon older than COI-4182 also sends it as `kai_drafting`, and readers take either).
A draft holds peer messages back until it is sent, cleared or [stashed](draft-stash.md), and it makes
[`treehouse close`](../../../../docs/aterm-daemon.md), `treehouse reload` and `treehouse clear` refuse.

**No `--force` lifts Kai's hold (COI-3856).** A seat passes that flag, so it overrides unpushed work only. A keystroke from any client in the last 30s (`closeTypingHold`) holds a close, reload or clear even when the count reads zero, since Ctrl+U or Esc Esc mid-thought leaves her typing. The close re-reads the hold under the write lock just before it ends the session, not only when the request arrives.

**A send never goes in on top of a draft (COI-4597, COI-4618).** The Enter that submits a message would submit the draft too, so no age lifts the hold. A composer send too, which the client shows held with the reason. A box in shell mode (`!`) holds even when empty, composer sends included, since Enter there runs the line. A close or reload refuses on either reading below.

**Whitespace alone, non-breaking spaces included, holds no close, reload or send**, unless a moved cursor, Tab or recall hides what the box holds. `clear` and the typed `/exit` still count it, since a command typed behind a blank goes as a prompt.

**A claude box is read from the screen** (`aterm/draft.go`), and believed over the key count, which drifts. Its placeholder and next-prompt suggestion are nobody's text. They are faint, or, where the box's own border has no colour, they start at the cursor, where typed text ends at it. Claude draws a bare border when it has no `TERM` (COI-4464), so the daemon names one at spawn when the launcher did not. Such a seat still colours some of its transcript, so the daemon asks the border and not the whole screen (COI-4649). The daemon's own message left in a box, after a dropped Enter, does not hold.

**Otherwise the draft is counted from Kai's keys.** `trackDraft` in `aterm/daemon_session.go` reads every key a person types through a client. Printable keys add one, Backspace removes one, and Enter, Ctrl+C and Ctrl+U set it to zero (codex and opencode, below, not always). A paste counts all of its characters, newlines included. The next section says where codex, goose and opencode differ. Escape sequences and a terminal's replies to queries (OSC, DCS, cursor and device reports, mouse reports) are not text.

**Keys arrive in two encodings, and both are read.** Claude Code turns on the kitty keyboard protocol (`CSI > 5 u`), so in a seat Ctrl+C arrives as `CSI 99;5u` and Ctrl+U as `CSI 117;5u`, not as `0x03` and `0x15`. A `CSI code;mods u` key clears, sends or edits the count exactly as its legacy byte does. Keys that answer a card are not counted. A release event (`:3`) is ignored after its press, and caps lock and num lock are not chords. Under the report-all-keys flag, text arrives as `CSI code u` and still counts. Shift+Enter (`CSI 13;2u`) is a newline inside the draft, not a send.

**Two Escape presses in a row clear a claude seat's draft**, because Claude Code clears its input line on Esc Esc. codex, goose and opencode do not, so theirs stays. A terminal session keeps its count, since a shell completes on Esc Esc and keeps the line. A legacy Escape is one ESC byte, which is also how every escape sequence starts, so a chunk ending on a lone ESC counts as one press. A key's bytes arrive in one chunk from a client, so an arrow split across chunks is rare, and any other key between two Escapes resets the run.

## codex, goose and opencode

Their boxes are not read, so the count is all there is and `aterm/draft_keys.go` follows their keys. A count may run high, which holds a send, and must never run low, which submits a draft.

**A word delete (Ctrl+W, Alt+Backspace) takes what that harness takes**, measured on codex 0.167.1, opencode 1.19.0 and goose 1.52.0 (COI-4618):

* **codex** - the spaces, then one run of word characters (`_` included) or of punctuation. Both keys.
* **opencode** - one space or punctuation mark, then the word before it. Both keys.
* **goose** - Ctrl+W takes a whitespace-delimited word. Alt+Backspace takes letters and digits, plus whatever separates them from the cursor.

A character with no measured rule (emoji, non-Latin scripts) is never counted as deleted, except by goose's Ctrl+W, which takes any non-space.

**Ctrl+J is a newline in the draft**, not a send. Ctrl+U takes only its own line.

**A moved cursor stops the delete count.** After an arrow, a click, Tab or any chord with no rule here, Backspace, Ctrl+W and Ctrl+U change nothing until Enter or Ctrl+C clears the box, since a guess could submit what they left behind. Keys at a card leave the draft as it was.

**A recalled line counts as a draft** (COI-4627). On an empty box Up, in all three, and Ctrl+P, Ctrl+R and Ctrl+Y, in codex and goose, bring back a line no key typed, so the seat holds until Enter or Ctrl+C. Walking back down with Down does not release it: in opencode the first Down only moves the cursor. Inside a Ctrl+R search, Enter or Ctrl+C may only close the search, so neither clears the count.

## An Enter that does not send (COI-4637)

At a popup or a dialog, codex and opencode may take Enter and keep the draft. Measured on codex 0.167.1, opencode 1.19.0 and goose 1.63.0:

* **codex** - an `@` or `$` popup inserts, but an `@` that matched nothing sends. An unknown `/command` is refused and stays. A known one runs, and `/mention` leaves `@`.
* **opencode** - an `@` popup inserts. An `@` or `/` popup with no match ignores every Enter. `/review` is inserted, `/new` runs. In a Ctrl+P or Ctrl+X dialog, nested ones included, Enter and Ctrl+C leave the draft under it.
* **goose** - every Enter sends. Only Esc before it keeps the line, which already reads as Alt+Enter.

The keys cannot tell these apart, so the daemon keeps the count and reads the box back (`aterm/draft_box.go`). This happens when the draft holds `@`, `$` or `/`, or a key with no rule here was pressed, as Ctrl+P and a click are. The count is released once the box is drawn empty, on output newer than the last key and 1.5s after it:

* **codex** - the cursor at the box's start, on a row whose only text is faint (the placeholder).
* **opencode** - the cursor at the start of a box one blank row tall, or showing `Ask anything`. A dialog takes the cursor, so it never reads as empty.

**A box never read empty is not held this way.** A harness version that draws it differently would otherwise leave a seat held, and refusing to close, with nothing able to release it. It behaves as before COI-4637.

## Keys during a delivery

**The PTY is locked for one write at a time, never across a wait** (COI-4422), so a key is behind at most that write.

* **A key that can change the box ends the daemon's Enters**, since an Enter would send the person's text with the message. It is `delivered` if their own Enter sends it, else `failed` with the text left in the box. Typed before the first byte, it only holds the message.
* **Some input changes nothing**: Escape, anything typed while a card is on screen, and the terminal's focus, mouse and query reports.
* **A typed `/clear` or `/exit` is refused during a delivery**, so no client waits on it.
* **Only Escape and Ctrl+C at a card are logged**, as `<key> received at a card in <session> from <device>` under the log's UTC stamp. It is logged on arrival, even if the typing guard then refuses it. No other key is logged, since timing would time a password.

**What the count cannot see.** An Enter that keeps text in a box never read empty, or with none of the marks above in the draft, still sets the count to zero. A harness that clears its line some other way, a slash command that empties the box, or a click in a client's own composer leaves the count where it was, which now holds a send only where no box can be read.
