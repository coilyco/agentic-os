# The daemon's screen model

`aterm/screen.go` rebuilds each seat's screen from its output. Readiness, card holds, delivery, and `session_status` all read this copy, never the window a person sees. A mistake here looks like something happened in the seat when nothing did.

## A name in the input box (COI-4430)

Seats showed their own name as unsubmitted text, and deliveries waited 20 seconds. Nothing had typed it. Three faults in the model did this.

* **The title printed into the box.** claude's idle title is `✳ <name>`, and `✳` is the bytes `E2 9C B3`. The ANSI parser took `0x9C` for an 8-bit string terminator, so the rest of the title printed at the cursor, which claude parks in its box. `maskStrings` now hides non-ASCII bytes inside OSC, DCS, SOS, PM, and APC strings. Upgrading the parser does not help: `charmbracelet/x/ansi` v0.12.0 does the same.
* **The named top rule was not a rule.** claude writes the name into the box's top rule. With a long name on a narrow screen the line was under 80 percent `─`, so the box read as unknown. `isRule` now takes a labelled rule at any width.
* **A restarted daemon had half a screen.** It rebuilds from the holder's last 1 MiB, and claude redraws only what changed. `repaint` now changes an adopted seat's size and back, which makes claude draw everything.

No keypress was needed to clear the name, since it was never in the seat. A daemon running these fixes rebuilds the screen without it.

## What a sender is told

`delivered` can carry a reason, shown by `treehouse send`, `send_message`, and the receipt in the sender's inbox.

* **Stray text.** The box already held unsent words, which went in with the message. The reason quotes them. Faint text is claude's placeholder or suggestion and does not count, and neither does `Press up to edit queued messages`.
* **Unconfirmed.** The box could not be read for 20 seconds, so nothing shows the message was submitted.

A composer send records the same reason in the daemon log. The client does not show it.

## When claude changes

These readings depend on how claude draws. After a Claude Code upgrade, run `claude --name a-long-seat-name-for-testing` in a narrow PTY and read the raw bytes for the box, the rules, and the title. Checked against 2.1.341 on 2026-12-09.
