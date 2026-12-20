#!/usr/bin/env bash
# Puts the latest released umbra on PATH for later steps of the job.
set -eu
dest=${RUNNER_TEMP:?}
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$(uname -m)" in x86_64) arch=amd64 ;; *) arch=arm64 ;; esac
curl -fsSL -o "$dest/umbra" "https://github.com/coilyco/umbra/releases/latest/download/umbra-$os-$arch"
chmod +x "$dest/umbra"
echo "$dest" >> "$GITHUB_PATH"
"$dest/umbra" --version
# v0.300.0: paths-within reads chmod, after the v0.298.0 find and v0.296.0 protect.
[ "$(printf 'v0.300.0\n%s\n' "$("$dest/umbra" --version | awk '{print $3}')" | sort -V | head -1)" = v0.300.0 ] || { echo "umbra older than v0.300.0" >&2; exit 1; }
