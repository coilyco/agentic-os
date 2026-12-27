#!/usr/bin/env bash
# Every Tauri plugin crate's Rust tests: aterm-plugins.yml, and the matching just verb.
# Mac-only code compiles only on a Mac: tooling-aterm-client references/desktop.md.
set -euo pipefail

repo_root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
crates=()
for manifest in "$repo_root"/aterm-android/plugins/tauri-plugin-*/Cargo.toml; do
  [ -f "$manifest" ] && crates+=("$(dirname "$manifest")")
done
[ "${#crates[@]}" -gt 0 ] || { echo "no plugin crate under aterm-android/plugins" >&2; exit 1; }

if [ "${1:-}" = --list ]; then
  printf '%s\n' "${crates[@]##*/}"
  exit 0
fi

# What Tauri links against on Linux, installed on the CI runner only.
if [ -n "${CI:-}" ]; then
  sudo apt-get update -qq
  sudo apt-get install -y -qq libwebkit2gtk-4.1-dev
fi

# One target directory, so the crates share the compiled tauri.
export CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-$repo_root/target/plugin-tests}"
failed=()
for crate in "${crates[@]}"; do
  echo "== ${crate##*/}"
  (cd "$crate" && cargo test) || failed+=("${crate##*/}")
done
[ "${#failed[@]}" -eq 0 ] || { echo "failed: ${failed[*]}" >&2; exit 1; }
