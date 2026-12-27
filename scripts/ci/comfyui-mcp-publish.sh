#!/usr/bin/env bash
# Push the image comfyui-mcp-boot.sh built, tagged with the full source commit.
set -euo pipefail

: "${REGISTRY_TOKEN:?}" "${GITHUB_ACTOR:?}" "${GITHUB_REPOSITORY_OWNER:?}" "${GITHUB_SHA:?}"

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
printf '%s' "${REGISTRY_TOKEN}" | docker login ghcr.io -u "${GITHUB_ACTOR}" --password-stdin
bash "${here}/mcp-image-publish.sh" comfyui-mcp:boot \
  "ghcr.io/${GITHUB_REPOSITORY_OWNER}/comfyui-mcp:${GITHUB_SHA}"
