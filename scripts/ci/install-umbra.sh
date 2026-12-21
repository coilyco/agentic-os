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
# v0.315.0: generated guards resolve the passwd home when HOME is unset (COI-5434).
[ "$(printf 'v0.315.0\n%s\n' "$("$dest/umbra" --version | awk '{print $3}')" | sort -V | head -1)" = v0.315.0 ] || { echo "umbra older than v0.315.0" >&2; exit 1; }
