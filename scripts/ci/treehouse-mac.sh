#!/usr/bin/env bash
# The windowed Treehouse app's Rust tests on a Mac runner: treehouse-mac.yml.
# Mac-only code compiles only on a Mac: tooling-aterm-client references/desktop.md.
set -euo pipefail

repo_root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
dist="$repo_root/aterm-client/dist"

# The shell embeds the client bundle at compile time and needs the folder to exist.
# The tests never read it, so an empty page stands in for a client build.
if [ ! -d "$dist" ]; then
  mkdir -p "$dist"
  printf '<!doctype html><title>Treehouse</title>\n' >"$dist/index.html"
fi

bash "$repo_root/scripts/treehouse-mac.sh" test
