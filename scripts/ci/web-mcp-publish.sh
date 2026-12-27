#!/usr/bin/env bash
# Push the images web-mcp-boot.sh built, tagged with the full source commit.
set -euo pipefail

: "${REGISTRY_TOKEN:?}" "${GITHUB_ACTOR:?}" "${GITHUB_REPOSITORY_OWNER:?}" "${GITHUB_SHA:?}"

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
printf '%s' "${REGISTRY_TOKEN}" | docker login ghcr.io -u "${GITHUB_ACTOR}" --password-stdin
for name in web-mcp web-mcp-searxng; do
  bash "${here}/mcp-image-publish.sh" "${name}:boot" \
    "ghcr.io/${GITHUB_REPOSITORY_OWNER}/${name}:${GITHUB_SHA}"
done
