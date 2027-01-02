# Passkey unlock

A device on another machine sees and types only after a passkey assertion with user verification (COI-5387: one gate, no read-only view). The frames and the daemon half are in [aterm-daemon.md](../../../../docs/aterm-daemon.md). This page is the client's side.

## What a person sees

* **Locked** - `welcome.typing` says `passkey_required` with `passkey` `enrolled` or `unenrolled`. The daemon answers no read, so the seat list, pins, notes and views are empty, and the client clears what a redial kept. A `typing` push lifts it, the daemon runs the subscribes it refused, and focus returns to the composer.
* **Standing unknown** - a refusal that carries no standing shows both the unlock button and the code steps, so a phone is never left with neither.
* **A machine on the account** - one button, Unlock with your account, leads a locked direct connection ([treehouse-broker.md](treehouse-broker.md)). What follows sits closed under it.
* **Unenrolled** - a code field, with the code from `treectl passkey enroll`. The daemon still refuses to mint one inside a session.
* **The code field** - shows what is typed as the terminal printed it, lowercase with the dash after four characters, placeholder `abcd-2345`. Any case and any dash work, since the daemon compares lowercase with no dash. Set up stays off until all eight characters are in, so a short code never spends one of the daemon's five tries. The device key screen uses the same field (COI-3980).
* **Enrolled** - one button, Unlock with passkey. A new connection asserts again unless a resume proof restores it (below).
* **Reachable unlocked** - on a hosted build the host page always carries "Set up a passkey with a code", whatever the lock says.
* **A refused send** - input has no reply, so a lock within 15 seconds of Send is that send refused. The text returns as the draft, and the lock panel says it was not sent.
* **A failure** - the daemon's own words for a wrong code, or a sentence for what the browser reported.

## Resuming after a redial

The daemon holds an unlock per connection, so a redial starts locked. When the welcome lists `resume`, the asserted reply carries a one-use `resume` proof, and the client sends `resume` on the next welcome before anything else. `resumed` hands back the next proof and the daemon pushes `typing` allowed. `resume_ended` is one reason for every failure and leaves the lock, so the person sees "Your unlock ended while this device was away" above the Unlock button. The proof lives in the host object's memory, never in storage or an event. A link that dies mid-resume keeps it. Without `resume` in the welcome nothing is sent and the proof is dropped. The window is the daemon's flag, see [resume.md](resume.md) (COI-3305).

## Why it is shaped this way

* **Only the hosted build runs the ceremony in a page.** The relying party is `coilyco.dev`, so the daemon-served page cannot assert. It shows where to go and sends nothing. The Android app asserts through its own plugin ([android-passkey.md](android-passkey.md)).
* **The daemon spends the code at `passkey_enroll_begin`**, before it returns options. The client checks the browser can run a ceremony first, and a failure after begin says the code is used up.
* **Cancel on an ask is refused for a locked device**, so it stays disabled there, unlike a loopback read-only browser.
* **A read-only terminal lets Tab leave.** xterm traps Tab, and the unlock button sits after the terminal.

Open: Chrome's Local Network Access check blocked an https page from a loopback socket in testing. A tailnet host may prompt for permission the same way. Not seen on a real tailnet.

## Frames

`passkey_enroll_begin` (`enroll_code`) answers `passkey_enroll_options`, and `passkey_enroll_finish` (`credential`) answers `passkey_enrolled`. `passkey_assert_begin` answers `passkey_assert_options`, and `passkey_assert_finish` answers `passkey_asserted`.
