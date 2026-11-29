package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// aliasName is the command's old name, kept for one release window. COI-3950,
// references/treehouse-rename.md
const aliasName = "aterm"

// execHopEnv marks a command the ATERM_DAEMON_EXEC hop re-ran under the alias, so
// the far side stays quiet about a name the caller never typed.
const execHopEnv = "ATERM_EXEC_HOP"

// aliasNote tells a caller who ran `aterm` to run `treehouse`. It writes nothing for any
// other name, and nothing on the far side of the exec hop.
func aliasNote(argv0 string, stderr io.Writer) {
	if filepath.Base(argv0) != aliasName || os.Getenv(execHopEnv) != "" {
		return
	}
	fmt.Fprintln(stderr, "treehouse: `aterm` is the old name of `treehouse` and stops working after one release window (COI-3950). Run `treehouse` instead.")
}
