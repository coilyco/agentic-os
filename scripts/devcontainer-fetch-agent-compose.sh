#!/usr/bin/env bash
# The dev container's initializeCommand. It runs on the host, where the gh login reads
# the private release, so no token enters the image. See docs/dev-container.md.

set -euo pipefail

feature=$(CDPATH='' cd -- "$(dirname "$0")/../.devcontainer/features/agentic-os-agent" && pwd)
pin=$feature/agent-compose.pin
dest=$feature/agent-compose
version=$(sed -n 's/^# agent-compose \([0-9][0-9.]*[0-9]\).*/\1/p' "$pin")

verified() {
  if command -v sha256sum >/dev/null; then
    (cd "$dest" && grep -v '^#' "$pin" | sha256sum -c - >/dev/null 2>&1)
  else
    (cd "$dest" && grep -v '^#' "$pin" | shasum -a 256 -c - >/dev/null 2>&1)
  fi
}

mkdir -p "$dest"
if verified; then exit 0; fi

patterns=()
while read -r _ asset; do
  patterns+=(--pattern "$asset")
done < <(grep -v '^#' "$pin")

gh release download "agent-compose-v$version" --repo coilyco/treehouse-servers \
  --dir "$dest" --clobber "${patterns[@]}" || {
  echo "could not read the private agent-compose release, is gh signed in?" >&2
  exit 1
}
verified || { echo "agent-compose $version does not match $pin" >&2; exit 1; }
