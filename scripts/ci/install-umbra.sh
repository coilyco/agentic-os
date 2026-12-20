#!/usr/bin/env bash
# Puts the latest released umbra on PATH for later steps of the job.
set -eu
dest=${RUNNER_TEMP:?}
curl -fsSL -o "$dest/umbra" https://github.com/coilyco/umbra/releases/latest/download/umbra-linux-amd64
chmod +x "$dest/umbra"
echo "$dest" >> "$GITHUB_PATH"
"$dest/umbra" --version
