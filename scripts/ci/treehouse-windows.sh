#!/usr/bin/env bash
# The Treehouse Windows installer and its update feed (COI-4740). The workflow calls each
# subcommand as one step. Reference: tooling-aterm-client references/windows.md.

set -euo pipefail

repo_root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
# One rolling release, so the app's update address never changes.
RELEASE_TAG=treehouse-windows
RELEASE_TITLE="Treehouse for Windows"
FIXED_NAME=Treehouse-setup.exe
KEEP=3
JUST_VERSION=1.58.0
JUST_SHA256=759f16fb7aa17c5c8b9594b6d4a8c1a6630dfd042cf2b3ff84841454d3d188dc

fail() {
  echo "::error::$*" >&2
  exit 1
}

# The fleet's tool installer is Linux only, so the runner fetches the same just release.
install_just() {
  local dir="${1:?usage: install-just DIR}" zip="just-$JUST_VERSION-x86_64-pc-windows-msvc.zip"
  mkdir -p "$dir"
  curl -fsSL -o "$dir/$zip" "https://github.com/casey/just/releases/download/$JUST_VERSION/$zip"
  echo "$JUST_SHA256 *$dir/$zip" | sha256sum -c -
  7z e -y -o"$dir" "$dir/$zip" just.exe >/dev/null
}

# The client's major.minor from its newest release tag, and this run as the patch, so
# every build sorts above the last one.
version() {
  local found
  found=$(git -C "$repo_root" tag --list 'aterm-android-v*' --sort=-v:refname | head -n1)
  found=${found#aterm-android-v}
  [[ "$found" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "no aterm-android release tag to take a version from"
  echo "${found%.*}.${GITHUB_RUN_NUMBER:?}"
}

# build OUT: the client bundle, then the installer. It is signed for the updater only
# when the signing key is set, so a pull request still proves the build.
build() {
  local out="${1:?usage: build OUT}" version config signed=false
  version=$(version)
  [ -z "${TAURI_SIGNING_PRIVATE_KEY:-}" ] || signed=true
  cd "$repo_root"
  # A file, because the Windows pnpm shim strips the quotes out of inline JSON.
  config=build.windows.json
  printf '{"version":"%s","bundle":{"createUpdaterArtifacts":%s}}' "$version" "$signed" >"aterm-android/$config"
  just aterm-client-install
  VITE_ATERM_APP=1 just aterm-client-build
  just aterm-android-install
  just aterm-android-plugin-test devicekey
  just aterm-android-tauri build --ci --bundles nsis --config "$config"
  mkdir -p "$out"
  local built=("$repo_root"/aterm-android/src-tauri/target/release/bundle/nsis/*-setup.exe)
  [ -f "${built[0]}" ] || fail "the build made no installer"
  cp "${built[0]}" "$out/Treehouse-$version-setup.exe"
  [ "$signed" = false ] || cp "${built[0]}.sig" "$out/Treehouse-$version-setup.exe.sig"
  echo "$version" >"$out/version"
}

# publish OUT SHA: the installer first and the feed last, so the feed never names a
# file that is not there yet.
publish() {
  local out="${1:?usage: publish OUT SHA}" sha="${2:?usage: publish OUT SHA}" repo="${GITHUB_REPOSITORY:?}"
  local version name
  version=$(cat "$out/version")
  name="Treehouse-$version-setup.exe"
  [ -f "$out/$name.sig" ] || fail "no signature, so an installed app would refuse this build. Set TAURI_SIGNING_PRIVATE_KEY"
  VERSION="$version" URL="https://github.com/$repo/releases/download/$RELEASE_TAG/$name" SIG="$out/$name.sig" python3 -c '
import json, os, pathlib
entry = {"signature": pathlib.Path(os.environ["SIG"]).read_text().strip(), "url": os.environ["URL"]}
print(json.dumps({"version": os.environ["VERSION"], "platforms": {"windows-x86_64": entry}}))
' >"$out/latest.json"
  cp "$out/$name" "$out/$FIXED_NAME"
  if ! gh release view "$RELEASE_TAG" --repo "$repo" >/dev/null 2>&1; then
    gh release create "$RELEASE_TAG" --repo "$repo" --target "$sha" --title "$RELEASE_TITLE" --notes "The newest build. An installed app updates itself from here." --prerelease --latest=false
  fi
  gh release upload "$RELEASE_TAG" "$out/$name" "$out/$FIXED_NAME" --repo "$repo" --clobber
  gh release upload "$RELEASE_TAG" "$out/latest.json" --repo "$repo" --clobber
  prune
  echo "installer: https://github.com/$repo/releases/download/$RELEASE_TAG/$FIXED_NAME"
}

prune() {
  gh release view "$RELEASE_TAG" --repo "$GITHUB_REPOSITORY" --json assets -q '.assets[].name' \
    | grep -E '^Treehouse-[0-9]+\.[0-9]+\.[0-9]+-setup\.exe$' | sort -t. -k3,3nr | tail -n "+$((KEEP + 1))" \
    | while read -r old; do gh release delete-asset "$RELEASE_TAG" "$old" --repo "$GITHUB_REPOSITORY" --yes; done
}

cmd="${1:-}"
[ $# -gt 0 ] && shift
case "$cmd" in
  install-just) install_just "$@" ;;
  build | publish | version) "$cmd" "$@" ;;
  *) fail "usage: treehouse-windows.sh install-just DIR | build OUT | publish OUT SHA | version" ;;
esac
