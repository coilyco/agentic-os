#!/usr/bin/env bash
# Tag one built image with its source commit and push it, unless that tag exists.
# Usage: mcp-image-publish.sh <local image> <registry image with the commit tag>
# A tag names one image (COI-1828): a rebuild at the same commit republishes it at a
# new digest, and pins that name the tag never learn. Only an absent tag is pushed.
set -euo pipefail

local_image="${1:?local image}"
image="${2:?registry image}"

if existing=$(docker manifest inspect "${image}" 2>&1); then
  digest=$(docker buildx imagetools inspect "${image}" --format '{{.Manifest.Digest}}')
  echo "==> ${image} is already published at ${digest}, so it was not pushed over." >&2
  exit 0
elif ! printf '%s' "${existing}" | grep -qiE 'no such manifest|manifest unknown'; then
  echo "could not tell whether ${image} exists: ${existing}" >&2
  exit 1
fi

docker tag "${local_image}" "${image}"
docker push "${image}"
