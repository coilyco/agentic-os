#!/usr/bin/env bash
# Build the comfyui-mcp image and boot it under the pod's restrictions, with no ComfyUI.
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
name="comfyui-mcp-boot"

cleanup() {
  docker rm -f "${name}" >/dev/null 2>&1 || true
}
trap cleanup EXIT
cleanup

docker build -q -t comfyui-mcp:boot "${root}/comfyui-mcp"
docker run -d --name "${name}" --read-only --tmpfs /tmp --cap-drop ALL \
  --security-opt no-new-privileges -e COMFYUI_MCP_UPSTREAM=127.0.0.1:9 \
  -e COMFYUI_MCP_PORT=tcp://10.0.0.1:8080 comfyui-mcp:boot >/dev/null

# The probe speaks MCP from inside, so it proves the tools list and not only a listener.
# COMFYUI_MCP_PORT is what a Kubernetes Service named comfyui-mcp injects, and is ignored.
if ! docker exec -i "${name}" python - < "${root}/comfyui-mcp/probe.py"; then
  docker logs "${name}"
  exit 1
fi
