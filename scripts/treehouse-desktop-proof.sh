#!/bin/sh
# Print the evidence a Desktop Folder grant to Treehouse survives upgrades (COI-5738).
# Usage: treehouse-desktop-proof.sh [file-in-Desktop]
# Run it from a seat on the Mac before and after each upgrade, then compare the outputs.
# It reads nothing but signature metadata and the byte count of the first 16 bytes of one
# file, and grades nothing. See docs/treehouse-desktop-grant.md.
set -eu

[ "$(uname -s)" = Darwin ] || { echo "run this on the Mac that holds the grant" >&2; exit 1; }

target=${1:-}
if [ -z "$target" ]; then
    # The first plain file, so the probe needs no file name from the human.
    target=$(find "$HOME/Desktop" -maxdepth 1 -type f ! -name '.*' 2>/dev/null | head -1 || true)
fi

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

if [ -z "$target" ]; then
    echo "desktop read skipped: no file in ~/Desktop"
    exit 0
fi
# macOS has no timeout(1). The alarm survives perl's exec, so a head stuck on a consent
# alert dies itself (exit 142), and no pipe is left open behind it.
out=$(mktemp)
trap 'rm -f "$out"' EXIT HUP INT TERM
rc=0
perl -e 'alarm 10; exec @ARGV' head -c 16 "$target" > "$out" 2>/dev/null || rc=$?
if [ "$rc" -eq 0 ]; then
    echo "desktop read of $(basename "$target"): $(wc -c < "$out" | tr -d ' ') bytes, no prompt"
else
    echo "desktop read of $(basename "$target"): failed or no answer in 10 seconds (exit $rc)"
fi
