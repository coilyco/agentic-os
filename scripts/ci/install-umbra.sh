#!/usr/bin/env bash
# Puts the latest released umbra on PATH for later steps of the job.
set -eu
dest=${RUNNER_TEMP:?}
curl -fsSL -o "$dest/umbra" https://github.com/coilyco/umbra/releases/latest/download/umbra-linux-amd64
chmod +x "$dest/umbra"
echo "$dest" >> "$GITHUB_PATH"
"$dest/umbra" --version
# umbra controls proves a paths-within gate from v0.288.0.
[ "$(printf 'v0.288.0\n%s\n' "$("$dest/umbra" --version | awk '{print $3}')" | sort -V | head -1)" = v0.288.0 ] || { echo "umbra older than v0.288.0" >&2; exit 1; }
