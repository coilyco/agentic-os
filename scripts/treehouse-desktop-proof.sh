#!/bin/sh
# Print the evidence a Desktop Folder grant to Treehouse survives upgrades (COI-5738).
# Usage: treehouse-desktop-proof.sh
# Run it from a seat on the Mac before and after each upgrade, then compare the outputs.
# It prints signature metadata and the byte count read from one file per folder, and
# grades nothing. See docs/treehouse-desktop-grant.md.
set -eu

[ "$(uname -s)" = Darwin ] || { echo "run this on the Mac that holds the grant" >&2; exit 1; }

link=$(command -v treehouse || true)
[ -n "$link" ] || { echo "treehouse is not on PATH" >&2; exit 1; }
exe=$(perl -MCwd=realpath -e 'print realpath($ARGV[0])' "$link")
bundle=${exe%/Contents/MacOS/*}
[ "$bundle" != "$exe" ] || { echo "$exe is not inside an app bundle" >&2; exit 1; }

echo "version $(treehouse --version 2>&1 | head -1)"
echo "bundle $bundle"
# Signature=adhoc means a rebuild changes the identity and every grant resets. A
# certificate signature shows Authority lines and no Signature=adhoc line.
codesign -dv --verbose=4 "$bundle" 2>&1 | grep -E '^(Identifier|Signature|Authority|TeamIdentifier|CDHash)=' || true
codesign -d -r- "$bundle" 2>&1 | grep '^designated' || echo "designated: none"
codesign --verify --strict "$bundle" 2>&1 && echo "verify ok"

pid=$(launchctl print "gui/$(id -u)/dev.coilyco.aterm-daemon" 2>/dev/null | awk '/^[[:space:]]*pid = /{print $3; exit}')
if [ -n "${pid:-}" ]; then
    # A daemon started before an upgrade keeps running the old binary.
    echo "daemon pid $pid runs $(ps -p "$pid" -o comm= | tr -d '\n')"
else
    echo "daemon not found under launchd"
fi

# No timeout(1) on macOS. The alarm survives perl's exec, so a stuck ls dies (exit 142).
# ls and head are Apple binaries on purpose: a seat's own tools must read with no prompt.
bounded() { perl -e 'alarm 10; exec @ARGV' "$@"; }

out=$(mktemp)
trap 'rm -f "$out"' EXIT HUP INT TERM
for folder in Desktop Documents Downloads; do
    dir=$HOME/$folder
    rc=0
    bounded ls -A "$dir" > "$out" 2>/dev/null || rc=$?
    if [ "$rc" -ne 0 ]; then
        echo "$folder: ls failed or no answer in 10 seconds (exit $rc)"
        continue
    fi
    file=
    while IFS= read -r name; do
        if [ -f "$dir/$name" ]; then file=$dir/$name; break; fi
    done < "$out"
    if [ -z "$file" ]; then
        echo "$folder: ls ok, no plain file to read"
        continue
    fi
    rc=0
    bounded head -c 16 "$file" > "$out" 2>/dev/null || rc=$?
    if [ "$rc" -eq 0 ]; then
        echo "$folder: ls ok, read $(wc -c < "$out" | tr -d ' ') bytes, no prompt"
    else
        echo "$folder: ls ok, read failed or no answer in 10 seconds (exit $rc)"
    fi
done
