# treehouse tests wait only on what they test

`just aterm-test` is one package run under Go's 10 minute default, so a wait every test pays
by accident adds up to minutes. Two did on macOS. COI-4284.

## A fake seat is not asked for its colors

Several fake seats are the test binary re-run on a pty. The binary imports `bubbletea`,
whose `init` asks the terminal for its background color and waits 5s when nothing answers,
before `TestMain` runs. `TestMain` therefore sets `TERM=dumb`, which is not asked, and a
seat spawned with the test's environment inherits it.

A fake seat given an environment of its own needs `TERM=dumb` in it.

## A test client reads whether or not the test does

A client that spawns a seat stays attached to it. A unix socket buffers 8 KiB on macOS and
about 200 KiB on Linux, so a seat that painted more than that into an unread client stalled
for `clientWriteTimeout`, 5s, until the daemon dropped the client.

`dialTest` reads the socket as bytes arrive and holds them until the test asks. A test of
what the daemon does with a slow client dials the socket itself.

## Waits that remain

The slowest tests left wait on purpose: a card that stays up, an idle grace, a window in
which nothing more may happen. Shortening one means making the product's own timer
adjustable by that test.
