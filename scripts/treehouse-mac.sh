#!/usr/bin/env bash
# Build, install and wire up the windowed Treehouse app on a Mac. The just verbs call it.
# What each step does and why: tooling-aterm-client references/desktop.md.

set -euo pipefail

repo_root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
tauri_dir="$repo_root/aterm-android/src-tauri"
app_name=Treehouse
bundle_id=dev.coilyco.treehouse.desktop
built="$tauri_dir/target/release/bundle/macos/$app_name.app"
installed="${TREEHOUSE_INSTALLED:-$HOME/Applications/$app_name.app}"
state="${TREEHOUSE_STATE:-$HOME/.local/state/treehouse-mac}"
# refresh stages each build here, and update swaps it in when the app is free.
staged="${TREEHOUSE_STAGED:-$state/staged/$app_name.app}"
# The login item the app replaces, so a Mac has one startup item and never two.
replaces="${TREEHOUSE_REPLACES:-Portfolio Director}"
replaces_path="$HOME/Applications/$replaces.app"
# COI-50's stable identity: a self-signed certificate, so the requirement pins no build.
sign_name="Coilyco Code Signing"
sign_keychain="$HOME/Library/Keychains/treehouse-signing.keychain-db"

fail() {
  echo "error: $*" >&2
  exit 1
}

[ "$(uname -s)" = Darwin ] || fail "the windowed app builds on a Mac only"

test_shell() {
  (cd "$tauri_dir" && cargo test)
}

# The Android app's client bundle, then the Tauri shell around it. The bundle lists this
# Mac's loopback daemon from the build (COI-3476).
local_host=ws://127.0.0.1:7419/
build() {
  (cd "$repo_root" && just aterm-client-install \
    && VITE_ATERM_APP=1 VITE_ATERM_LOCAL_HOST="$local_host" VITE_ATERM_LOCAL_LABEL="this Mac" just aterm-client-build \
    && just aterm-android-install)
  local version config=()
  version=$(app_version || true)
  [ -z "$version" ] || config=(--config "{\"version\":\"$version\"}")
  (cd "$repo_root/aterm-android" && pnpm exec tauri build --ci --bundles app ${config[@]+"${config[@]}"})
  [ -d "$built" ] || fail "no app at $built"
  drop_carbon "$built"
  check_bundle "$built"
  sign_app "$built"
  codesign --verify --deep --strict "$built"
  echo "built $built ${version:-with no release tag}"
  codesign -d -r- "$built" 2>&1 | grep '^designated' || true
}

# macOS warns of Intel-based apps (COI-3700). The Carbon key may count too (COI-3703).
# What the check reads and why: tooling-aterm-client references/desktop.md.
check_bundle() {
  python3 -I "$repo_root/scripts/check_app_bundle.py" "$1" \
    || fail "$1 holds what macOS may flag as an Intel-based app, see above"
}

# Tauri's bundler writes LSRequiresCarbon itself, so it is removed after bundling. Signing
# seals the plist, so this runs before sign_app.
drop_carbon() {
  local plist="$1/Contents/Info.plist"
  plutil -extract LSRequiresCarbon raw "$plist" >/dev/null 2>&1 || return 0
  plutil -remove LSRequiresCarbon "$plist"
}

# The version the app shows is the client's: the newest aterm-android release tag, or
# TREEHOUSE_VERSION where the tree carries no tags. Nothing prints when neither is there.
app_version() {
  local found=${TREEHOUSE_VERSION:-}
  [ -n "$found" ] || found=$(git -C "$repo_root" tag --list 'aterm-android-v*' --sort=-v:refname 2>/dev/null | head -n1)
  found=${found#aterm-android-v}
  printf '%s' "$found" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' && printf '%s' "$found"
}

identity_present() {
  [ -f "$sign_keychain" ] && security find-identity -p codesigning "$sign_keychain" | grep -Fq "$sign_name"
}

# Tauri leaves a linker signature that seals no Info.plist, so sign again under the bundle
# id. Ad-hoc is a new identity per build to macOS, and its privacy grants do not survive.
sign_app() {
  if [ -n "${TREEHOUSE_SIGN_IDENTITY:-}" ]; then
    codesign --force --deep --options runtime --sign "$TREEHOUSE_SIGN_IDENTITY" --identifier "$bundle_id" "$1"
  elif identity_present; then
    sign_from_keychain "$1"
  elif [ -n "${TREEHOUSE_SIGN_ADHOC:-}" ]; then
    codesign --force --deep --options runtime --sign - --identifier "$bundle_id" "$1"
  else
    fail "no signing identity. Run the sign-setup verb, or set TREEHOUSE_SIGN_ADHOC=1 for a throwaway build"
  fi
  require_runtime "$1"
}

# A build whose signature lost the flag must not install, whatever signed it.
require_runtime() {
  local info
  info=$(codesign -dvv "$1" 2>&1) || fail "$1 has no readable signature"
  grep -Eq 'flags=0x[0-9a-f]+\([^)]*runtime' <<<"$info" || fail "$1 is signed without the hardened runtime"
}

# codesign finds an untrusted self-signed identity only through the search list, and a
# --keychain path alone says no identity found. The list is put back when it is done.
sign_from_keychain() {
  local listed=() line status=0
  while IFS= read -r line; do
    line=${line#*\"}
    listed+=("${line%\"*}")
  done < <(security list-keychains -d user)
  security unlock-keychain -p "" "$sign_keychain"
  security list-keychains -d user -s ${listed[@]+"${listed[@]}"} "$sign_keychain"
  codesign --force --deep --options runtime --sign "$sign_name" --identifier "$bundle_id" "$1" || status=$?
  security list-keychains -d user -s ${listed[@]+"${listed[@]}"}
  return "$status"
}

# Reads the certificate and key from SSM once into a keychain of their own, so an
# unattended build needs no AWS session. Mode 600 files, gone on exit, never echoed.
sign_setup() {
  if identity_present; then echo "sign-setup: unchanged"; return; fi
  command -v aosguard >/dev/null || fail "aosguard is not on PATH"
  (
    umask 077
    work=$(mktemp -d)
    trap 'rm -rf "$work"' EXIT
    for part in cert key; do
      aosguard ops aws ssm get-parameter --name "/coilysiren/codesign/aterm-$part" --with-decryption \
        --query Parameter.Value --output text > "$work/$part.pem" || fail "could not read the $part from SSM"
    done
    TREEHOUSE_P12_PASS=$(openssl rand -hex 16)
    export TREEHOUSE_P12_PASS
    openssl pkcs12 -export -inkey "$work/key.pem" -in "$work/cert.pem" -name "$sign_name" \
      -passout env:TREEHOUSE_P12_PASS -out "$work/id.p12"
    [ -f "$sign_keychain" ] || security create-keychain -p "" "$sign_keychain"
    security set-keychain-settings "$sign_keychain"
    security unlock-keychain -p "" "$sign_keychain"
    security import "$work/id.p12" -k "$sign_keychain" -P "$TREEHOUSE_P12_PASS" -T /usr/bin/codesign >/dev/null
    security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "" "$sign_keychain" >/dev/null
  )
  identity_present || fail "the identity is not in $sign_keychain after the import"
  echo "sign-setup: imported $sign_name"
}

install() {
  [ -d "$built" ] || fail "no build at $built, run the build verb first"
  # A running copy holds its files, and ditto over it would swap the binary under it.
  ! running_pid >/dev/null || fail "$app_name is running, quit it first"
  replace_with "$built"
  echo "installed $installed"
}

replace_with() {
  mkdir -p "$(dirname "$installed")"
  [ ! -e "$installed" ] || rm -rf "$installed"
  ditto "$1" "$installed"
}

running_pid() {
  pgrep -f "$installed/Contents/MacOS" | head -n1 | grep .
}

# stage copies the build where update finds it. The copy lands whole or not at all.
stage() {
  [ -d "$built" ] || fail "no build at $built, run the build verb first"
  mkdir -p "$(dirname "$staged")"
  rm -rf "$staged.tmp"
  ditto "$built" "$staged.tmp"
  rm -rf "$staged"
  mv "$staged.tmp" "$staged"
  echo "staged $staged"
}

# A banner on this Mac. The LaunchAgent has no session token, so it cannot message a seat.
tell_owner() {
  osascript -e 'on run argv' -e 'display notification (item 1 of argv) with title (item 2 of argv)' \
    -e 'end run' "$1" "$app_name" >/dev/null || echo "refresh: the notification was not shown" >&2
}

# Build the exported source and stage the result.
build_and_stage() {
  TREEHOUSE_VERSION="${2#aterm-android-v}" bash "$1/scripts/treehouse-mac.sh" build \
    && bash "$1/scripts/treehouse-mac.sh" stage
}

# The old target/ is set aside, not deleted, and put back if the clean build fails too.
build_from_clean() {
  local target="$1/aterm-android/src-tauri/target"
  [ ! -d "$target" ] || mv "$target" "$target.prev"
  if build_and_stage "$1" "$2"; then
    rm -rf "$target.prev"
    return 0
  fi
  restore_target "$target"
  return 1
}

restore_target() {
  [ ! -d "$1.prev" ] || { rm -rf "$1" && mv "$1.prev" "$1"; }
}

# refresh builds and stages the app when its source or release tag moved on the ref
# (COI-3899). A failed build is tried again, never marked for good (COI-4467).
refresh() {
  local repo="${TREEHOUSE_REPO:-}" ref="${TREEHOUSE_REF:-origin/main}" src="$state/src"
  local stamp="$state/built" lock="$state/refresh.lock" want tag work
  local retry_after="${TREEHOUSE_RETRY_AFTER:-3600}" failed="" ok="" age
  [ -n "$repo" ] || fail "set TREEHOUSE_REPO to the agentic-os checkout to build from"
  mkdir -p "$state"
  if ! mkdir "$lock" 2>/dev/null; then
    [ -n "$(find "$lock" -maxdepth 0 -mmin +120)" ] || { echo "refresh: another refresh is running"; return 75; }
    rm -rf "$lock" && mkdir "$lock"
  fi
  trap "rm -rf $(printf %q "$lock")" EXIT
  git -C "$repo" fetch --quiet --tags origin || echo "refresh: fetch failed, building from what $repo has" >&2
  tag=$(git -C "$repo" tag --list 'aterm-android-v*' --sort=-v:refname | head -n1)
  want="$(git -C "$repo" rev-parse "$ref:aterm-android" "$ref:aterm-client" "$ref:scripts/treehouse-mac.sh" | tr '\n' ' ')${tag:-untagged}"
  if [ "$(cat "$stamp" 2>/dev/null)" = "$want" ] && { [ -d "$staged" ] || [ -d "$installed" ]; }; then
    echo "refresh: current"
    return 0
  fi
  if [ "$(cat "$stamp.failed" 2>/dev/null)" = "$want" ]; then
    failed=1
    age=$(($(date +%s) - $(/usr/bin/stat -f %m "$stamp.failed")))
    if [ "$age" -lt "$retry_after" ]; then
      echo "refresh: skipped, this source failed to build ${age}s ago and is tried again after ${retry_after}s"
      return 0
    fi
  fi
  work=$(mktemp -d)
  git -C "$repo" archive "$ref" | tar -x -C "$work"
  mkdir -p "$src"
  # A run that died during a clean build left the old target/ aside.
  restore_target "$src/aterm-android/src-tauri/target"
  # Cargo keeps target/ and reruns a plugin's build script only for a newer permissions/
  # folder, so what that script wrote there has to survive the sync too (COI-4467).
  rsync -a --delete --exclude node_modules --exclude target --exclude dist \
    --exclude permissions/autogenerated --exclude permissions/schemas "$work/" "$src/"
  rm -rf "$work"
  if build_and_stage "$src" "$tag"; then
    ok=1
  elif [ -z "$failed" ]; then
    echo "refresh: the build failed, trying once more from a clean target" >&2
    ! build_from_clean "$src" "$tag" || ok=1
  fi
  if [ -z "$ok" ]; then
    printf '%s' "$want" >"$stamp.failed"
    tell_owner "The app update failed to build and is tried again in $((retry_after / 60)) minutes. Log: $state/update.log"
    fail "refresh: the build failed, and this source is tried again after ${retry_after}s"
  fi
  printf '%s' "$want" >"$stamp"
  rm -f "$stamp.failed"
  echo "refresh: built and staged $want"
}

# The LaunchAgent's run: build what moved, then swap it in if the app is free.
keep_current() {
  local rc=0
  (refresh) || rc=$?
  [ "$rc" = 0 ] || [ "$rc" = 75 ] || echo "refresh: exit $rc, still trying the staged build" >&2
  update
}

# The leaf certificate a bundle is signed by, adhoc, or unsigned.
signer() {
  local info
  info=$(codesign -dvv "$1" 2>&1) || { echo unsigned; return; }
  case "$info" in
    *"Signature=adhoc"*) echo adhoc ;;
    *) printf '%s\n' "$info" | sed -n 's/^Authority=//p' | head -n1 ;;
  esac
}

idle_seconds() {
  ioreg -c IOHIDSystem | awk '/HIDIdleTime/ {print int($NF / 1000000000); exit}'
}

front_pid() {
  lsappinfo info -only pid "$(lsappinfo front)" 2>/dev/null | sed -n 's/.*pid *= *\([0-9][0-9]*\).*/\1/p' | head -n1
}

# update swaps the staged build in under the same signer (COI-50), quitting an open app
# only when idle and not in front. Exit 75 means a later run. Why: desktop.md.
update() {
  local idle_after="${TREEHOUSE_IDLE_AFTER:-600}" pid idle waited=0
  [ -d "$staged" ] || { echo "update: nothing staged"; return 0; }
  if [ -d "$installed" ] && diff -rq "$staged" "$installed" >/dev/null 2>&1; then
    echo "update: current"
    return 0
  fi
  codesign --verify --deep --strict "$staged" || fail "the staged build at $staged fails its signature check"
  if [ -d "$installed" ] && [ "$(signer "$staged")" != "$(signer "$installed")" ]; then
    fail "the staged build is signed by $(signer "$staged"), the installed one by $(signer "$installed"), so macOS grants would not carry over"
  fi
  if pid=$(running_pid); then
    idle=$(idle_seconds || true)
    if [ "${idle:-0}" -lt "$idle_after" ]; then
      echo "update: waiting, $app_name is open and input was ${idle:-?}s ago, under ${idle_after}s"
      return 75
    fi
    if [ "$(front_pid)" = "$pid" ]; then
      echo "update: waiting, $app_name is the app in front"
      return 75
    fi
    kill -TERM "$pid"
    while kill -0 "$pid" 2>/dev/null; do
      [ "$waited" -lt 20 ] || { echo "update: waiting, $app_name did not quit within 20s"; return 75; }
      sleep 1
      waited=$((waited + 1))
    done
    replace_with "$staged"
    [ "${TREEHOUSE_RELAUNCH:-1}" = 0 ] || open -g "$installed"
    echo "update: installed $(app_plist_version "$installed") and relaunched"
  else
    replace_with "$staged"
    echo "update: installed $(app_plist_version "$installed")"
  fi
}

app_plist_version() {
  plutil -extract CFBundleShortVersionString raw "$1/Contents/Info.plist" 2>/dev/null || echo unknown
}

login_items() {
  osascript -e 'tell application "System Events" to get the name of every login item'
}

has_item() {
  login_items | tr ',' '\n' | sed 's/^ *//' | grep -Fxq "$1"
}

remove_item() {
  osascript -e "tell application \"System Events\" to delete (every login item whose name is \"$1\")" >/dev/null
}

add_item() {
  osascript -e "tell application \"System Events\" to make login item at end with properties {path:\"$1\", hidden:false}" >/dev/null
}

# on adds Treehouse before it removes the old item, and puts back what it can if the
# removal fails, so a failed run leaves one startup item and never two or none.
login() {
  case "${1:-status}" in
    on)
      [ -d "$installed" ] || fail "$installed is not installed, run the install verb first"
      login_items >/dev/null || fail "System Events refused the login item list"
      if has_item "$app_name" && ! has_item "$replaces"; then
        echo "login: unchanged"
      else
        has_item "$app_name" || add_item "$installed"
        if has_item "$replaces" && ! remove_item "$replaces"; then
          remove_item "$app_name" || true
          fail "could not remove the $replaces login item, so $app_name was taken off again"
        fi
        echo "login: changed"
      fi
      ;;
    off)
      [ ! -d "$replaces_path" ] || has_item "$replaces" || add_item "$replaces_path"
      remove_item "$app_name"
      ;;
    status) ;;
    *) fail "login takes on, off or status" ;;
  esac
  login_items
}

# Read at launch. Off by default: tooling-aterm-client references/kept-session.md.
switch_file="${TREEHOUSE_SWITCH:-$HOME/Library/Application Support/$bundle_id/enclave-sign-in}"

enclave_sign_in() {
  case "$HOME" in
    */aos/native/*) fail "HOME is a session shadow ($HOME), so the app would not see the switch. Run with the real HOME" ;;
  esac
  case "${1:-status}" in
    on)
      mkdir -p "$(dirname "$switch_file")"
      : >"$switch_file"
      ;;
    off) rm -f "$switch_file" ;;
    status) ;;
    *) fail "enclave-sign-in takes on, off or status" ;;
  esac
  if [ -e "$switch_file" ]; then echo "enclave-sign-in: on"; else echo "enclave-sign-in: off"; fi
  [ "${1:-status}" = status ] || echo "it applies when Treehouse next launches"
}

case "${1:-}" in
  test) test_shell ;;
  build) build ;;
  version) app_version ;;
  arch) check_bundle "${2:-$built}" ;;
  sign-setup) sign_setup ;;
  install) install ;;
  stage) stage ;;
  update) update ;;
  refresh) refresh ;;
  keep-current) keep_current ;;
  login) shift; login "${1:-status}" ;;
  enclave-sign-in) shift; enclave_sign_in "${1:-status}" ;;
  *) fail "usage: treehouse-mac.sh test|build|version|arch [app]|sign-setup|install|stage|update|refresh|keep-current|login [on|off|status]|enclave-sign-in [on|off|status]" ;;
esac
