#!/bin/sh
# Write claude-env.sh into a shim directory. usage: install.sh <shim-dir>. The guards
# themselves (git, rm, find, mv, aws, kubectl, helm, ssh, scp, sftp) are the Go
# seat-guards release tarball, which the caller unpacks into the same directory.
set -eu

dest=${1:?usage: install.sh <shim-dir>}

mkdir -p "$dest"
dest=$(CDPATH= cd -- "$dest" && pwd)
# Claude Code sources CLAUDE_ENV_FILE before each Bash command. Its shell snapshot
# defines `find` as a function and may reorder PATH, and either one skips a guard.
printf 'unset -f find 2>/dev/null || :\nPATH="%s:$PATH"\n' "$dest" > "$dest/claude-env.sh"
echo "installed claude-env.sh into $dest"
