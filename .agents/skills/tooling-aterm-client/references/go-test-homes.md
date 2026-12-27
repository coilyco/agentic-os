# treehouse tests read no real home folder

`just aterm-test` must never open or stat a file in a real home folder. macOS can hold an
open of `~/Desktop` on an access prompt, and one launch test once sat there for five
minutes and timed the whole suite out. COI-4269.

## What a test run gets

`TestMain` runs every test under [`home_guard_test.go`](../../../../aterm/home_guard_test.go):

* `$HOME` and the password database lookup answer with a throwaway directory.
* `PATH` loses its entries inside a home folder.
* A variable naming a path inside a home folder is unset, and so is every `AOS_NATIVE_*`.
* `TMPDIR` is `/tmp`, since a native seat's own temp directory sits inside a session shadow.
* Chromium gets `--use-mock-keychain`, since the real keychain lives in a home folder.
* Daemons and holders a test starts inherit all of it.

## What fails the run

Go logs each path the test process opens, stats or changes into. After the tests, the guard
reads that log and fails the run if any path is inside a home folder, naming each one. A home
folder is the host's own, or anything under `/Users/<name>` or `/home/<name>`, so a literal
Mac path fails on Linux CI too. The checkout, the temp directories, `GOROOT` and a CI
runner's temp and tool directories are allowed.

The log does not name the test. `-run` narrows it down, and the fix is `t.TempDir()`.

## What it does not see

* A process a test starts is isolated as above, but its file reads are not logged.
* A syscall or cgo call that skips the `os` package is not logged.
* The read has happened by the time the run fails.

## Live runs

Setting any `ATERM_LIVE_*` variable turns the isolation and the guard off, because those runs
read the real host on purpose.
