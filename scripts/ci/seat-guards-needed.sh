#!/usr/bin/env bash
# Prints yes when this release must carry this platform's seat guard tarball, else no.
# usage: seat-guards-needed.sh <this tag>. Needs gh, GH_TOKEN and full tag history.
set -euo pipefail
tag=${1:?usage: seat-guards-needed.sh <tag>}
repo=${GITHUB_REPOSITORY:?}
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$(uname -m)" in x86_64) arch=amd64 ;; *) arch=arm64 ;; esac
asset="seat-guards-$os-$arch.tar.gz"

# The newest earlier release that carries this platform's tarball, within 30 releases.
carrier=
for prev in $(git tag --list 'aos-v*' --sort=-v:refname | grep -vx "$tag" | head -30); do
  names=$(gh release view "$prev" --repo "$repo" --json assets --jq '.assets[].name' 2>/dev/null || true)
  if printf '%s\n' "$names" | grep -qx "$asset"; then carrier=$prev; break; fi
done

if [ -n "$carrier" ] && git diff --quiet "$carrier" HEAD -- scripts/seat-guards scripts/ci/seat-guards-package.sh scripts/ci/install-umbra.sh \
  aosguard-release/seatguard aosguard-release/go.mod; then
  echo no
else
  echo yes
fi
