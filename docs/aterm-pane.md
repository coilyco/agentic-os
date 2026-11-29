# Splitting a treehouse window

Two verbs that put something beside a running session and take it away again.
The window is [the native agent terminal](aterm.md), and what moves out of the
pane's way is [the role's creature](aterm-creature.md).

**`treehouse pane on` splits, launches, and moves the creature, and `treehouse pane off` puts it all back.** Every caller before this hand-rolled the same four `kitty @` calls, and the recipe was prose in a skill rather than code with a test. `on` selects the `tall` layout, launches the command after `--` with `--dont-take-focus` so the keyboard stays in the session, tags the new pane with a kitty user variable, then recomposes the plate so the creature lands inside what the session kept. `off` restores the plate, closes the tagged pane, and returns to `fat`. Both take `--json` for a machine-readable result carrying the role, the tag, the measured share, and the plate path.

**`off` needs nothing that `on` left behind, which is the whole reason it exists as a verb.** The failure that motivated this is a preview pane or an agent dying between the background change and the restore, leaving the creature replaced with no way back, because kitty's remote control has `set-background-image` and no matching getter. Recording the original path only moves the problem, since the record dies with whatever process held it. Instead the plate is re-derived: `creaturePlatePath` already names it by hashing the recipe, the geometry, and the art together, so the same role and the same share always name the same file and regenerating is free when it is already there. The role comes from the session card treehouse itself put in the window's argv, which `kitty @ ls` reports, so the answer survives for as long as the window does. A window opened by a treehouse older than this card field carries no role, and `--role <slug>` is the way through.

**The share is measured after the split rather than assumed from the request.** kitty reports each pane's columns, so the surviving pane's share is its columns over the tab's total, which at the default `tall` bias comes out near 0.497 rather than the 0.5 the bias advertises, because the divider column belongs to neither pane. That error is under one percent at any usable width and the plate geometry is not sensitive to it. Only a side-by-side layout is measurable this way: under `stack`, which is what a zoom keybinding usually selects, every pane reports the full width, and the ratio would halve the creature for a session that still fills the window, so an unmeasurable layout gets the whole window rather than a guess.

**The plate grows instead of the art shrinking, so nothing is ever resampled.** `composeCreaturePlate` places the art once on an empty canvas and lets kitty do the scaling, and the split case keeps that property by dividing the canvas width by the occupancy rather than resizing the creature. At half occupancy the canvas doubles, the art keeps its pixels, and `cscaled` therefore draws it at half the size, anchored `creatureInset` in from the divider instead of from the window edge. The aspect stays 16:10 at every occupancy, so the crop described in [the creature doc](aterm-creature.md) behaves exactly as it does at launch. The plate is cached per share, so a split plate and a launch plate are different files and neither overwrites the other.

**The invariant is that the creature keeps the same proportional presence, and it was checked against real pixels rather than argued.** Measured out of the plate, the ink bounding box is 407x479 at +325+37 on 853x533, so unsplit the creature is 47.71% of the window width with a 14.19% gap to the right edge. Rendered at true scale into a 1503px pane, which is the 0.497 share a real split produces, the derived placement gives 721px of ink at 48.0% of the pane and 213px of clearance. The unsplit 47.71% and the split 48.0% are the same number inside rounding, which is what "the same proportional inset" has to mean if it means anything checkable.

**A hand-tuned placement was rejected, and the reason is not that it looked worse.** Composing the trimmed ink at a fixed 300px on the 853px canvas at +111+15 puts 1064px of ink into that pane, 70.8% of it, with 46px of clearance, and at true scale the palette reads as colliding with the divider rather than sitting near it. The deeper defect is that those constants are not a function of the split at all: tuned at exactly 50/50 they do not move when the ratio does, so at 70/30 the creature lands in the wrong pane entirely. A middle option at 56% of the pane with a 12% gap was rendered too and has slightly more presence, and it was rejected as well, because it buys that presence by breaking the invariant that makes the derived version correct at other ratios. If more presence is ever wanted, the lever is `creatureWidthShare`, which moves the split and unsplit cases together and keeps the proportion intact.

**Nothing here escapes the window it was run in.** `set-background-image` is never given `--configured`, which would rewrite the value new windows inherit and take the blast radius out of the session. Everything the verbs change is runtime state that dies with the OS window. The preflight refuses before any of it when `KITTY_LISTEN_ON` is unset or the window will not answer, naming `allow_remote_control` rather than surfacing a raw kitty error, because the usual cause is a kitty that was never configured to listen. `off` is idempotent: it checks for the tagged pane before asking kitty to close it, since asking kitty to close nothing is an error and running `off` twice is the ordinary case rather than a mistake.

## Not in scope

Pane pixel measurement is the third thing every caller reimplements, and it is
deliberately not a verb yet. Measuring a pane means `TIOCGWINSZ` against
`/dev/tty` rather than stdout, because inside a command substitution stdout is a
pipe and the ioctl raises `ENOTTY`, which fails as an empty measurement rather
than an error. That belongs to whatever draws into the pane, and the recipe
stays in the `tooling-aterm-splitscreen` skill until a caller needs it as code.
Tracked as agentic-os#1434, which carries the interface question that kept it out.

## `treehouse stage`

**A seat puts a command on the input line of the plain terminal beside it, and Kai presses Enter.** `treehouse stage --note "<one line>" -- <command>` or MCP `stage_command` sends a `stage` frame. The daemon finds the terminal whose `label` is the caller's session name from its token, opens one if none exists, and types the command with no Enter. The frame names no target, and one that does is refused.

**Control bytes are refused, because that shell is Kai's, outside the seat's sandbox.** A newline, carriage return, Ctrl-C, escape, tab, or a format or line-separator character is refused in the command or the note (`checkStagedText`).

**The note is a `staged` frame to subscribers, never typed.** A terminal holding an unsent line refuses a second stage. The answers are `staged`, `refused` with the reason (exit 2), and `no_client` with nothing opened (exit 8).
