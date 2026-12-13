#!/usr/bin/env bash
# Push the images web-mcp-boot.sh built, tagged with the full source commit.
set -euo pipefail

: "${REGISTRY_TOKEN:?}" "${GITHUB_ACTOR:?}" "${GITHUB_REPOSITORY_OWNER:?}" "${GITHUB_SHA:?}"

printf '%s' "${REGISTRY_TOKEN}" | docker login ghcr.io -u "${GITHUB_ACTOR}" --password-stdin
for name in web-mcp web-mcp-searxng; do
  image="ghcr.io/${GITHUB_REPOSITORY_OWNER}/${name}:${GITHUB_SHA}"
  docker tag "${name}:boot" "${image}"
  docker push "${image}"
done
