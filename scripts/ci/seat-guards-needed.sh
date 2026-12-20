#!/usr/bin/env bash
# Prints yes when this release must carry the seat guard tarballs, else no.
# usage: seat-guards-needed.sh <this tag>. Needs gh, GH_TOKEN and full tag history.
set -euo pipefail
tag=${1:?usage: seat-guards-needed.sh <tag>}
repo=${GITHUB_REPOSITORY:?}
prev=$(git tag --list 'aos-v*' --sort=-v:refname | grep -vx "$tag" | head -1 || true)
[ -n "$prev" ] || { echo yes; exit 0; }
has=$(gh release view "$prev" --repo "$repo" --json assets --jq '[.assets[].name|select(startswith("seat-guards-"))]|length')
if [ "$has" -gt 0 ] && git diff --quiet "$prev" HEAD -- scripts/seat-guards scripts/ci/seat-guards-package.sh; then
  echo no
else
  echo yes
fi
