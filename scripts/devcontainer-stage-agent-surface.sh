#!/usr/bin/env bash
# The dev container's second initializeCommand step. The agent feature's build context
# is its own directory, so the checkout's pieces are staged beside install.sh first.
# See docs/dev-container.md.

set -euo pipefail

root=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
dest=$root/.devcontainer/features/agentic-os-agent/surface

rm -rf "$dest"
mkdir -p "$dest/python/agentic_os"
sh "$root/scripts/guardfile-python-modules.sh" "$root" |
  while IFS= read -r module; do
    cp "$module" "$dest/python/agentic_os/"
  done
cp "$root/aos-cli/repositories/substrate-repos.txt" "$dest/"
sh "$root/scripts/stage-shim-src.sh" "$dest/shim-src"
cp -R "$root/.umbra" "$dest/umbra"
