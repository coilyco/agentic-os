#!/usr/bin/env bash

set -euo pipefail

TAG=dev-base-check docker buildx bake \
  --print \
  --file docker/dev-base/docker-bake.hcl >/dev/null

ubuntu_base="$(
  awk '$1 == "FROM" && $2 ~ /^ubuntu:/ { print $2; exit }' \
    docker/dev-base/Dockerfile
)"
if [ -z "$ubuntu_base" ]; then
  echo "dev-base Dockerfile has no Ubuntu parent" >&2
  exit 1
fi

language_targets="$(
  awk \
    '$1 == "FROM" && $2 ~ /^ubuntu:/ && $3 == "AS" && $4 ~ /^dev-base-lang-/ { print $4 }' \
    docker/dev-base/Dockerfile
)"
if [ -z "$language_targets" ]; then
  echo "dev-base Dockerfile has no language targets" >&2
  exit 1
fi

while IFS= read -r language_target; do
  docker buildx build \
    --check \
    --build-context aosguard-spec=.umbra \
    --build-context aosguard-python=agentic_os \
    --build-context repo-lists=aos-cli/repositories \
    --target "$language_target" \
    --file docker/dev-base/Dockerfile \
    docker/dev-base
done <<<"$language_targets"

docker buildx build \
  --check \
  --build-arg "BASE_IMAGE=${ubuntu_base}" \
  --build-arg "LANG_NODE_IMAGE=${ubuntu_base}" \
  --build-arg "LANG_GO_IMAGE=${ubuntu_base}" \
  --build-arg "LANG_DOTNET_IMAGE=${ubuntu_base}" \
  --build-arg "LANG_PYTHON_IMAGE=${ubuntu_base}" \
  --build-context aosguard-spec=.umbra \
  --build-context aosguard-python=agentic_os \
  --build-context repo-lists=aos-cli/repositories \
  --build-context fs-shims=scripts/fs-shims \
  --build-context seatguard-src=aosguard-release \
  --target dev-base-full \
  --file docker/dev-base/full/Dockerfile \
  docker/dev-base
