#!/usr/bin/env bash
# Device key plugin tests on hosted Linux (.github/workflows/devicekey.yml).
# Mac-only code compiles only on a Mac: tooling-aterm-client references/desktop.md.
set -euo pipefail

repo_root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)

# What Tauri links against on Linux.
sudo apt-get update -qq
sudo apt-get install -y -qq libwebkit2gtk-4.1-dev
cd "$repo_root/aterm-android/plugins/tauri-plugin-devicekey"
cargo test
