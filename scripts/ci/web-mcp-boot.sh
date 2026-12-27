#!/usr/bin/env bash
# Build both web-mcp images and boot them under the pod's restrictions.
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
pod="web-mcp-boot"
port="${WEB_MCP_BOOT_PORT:-18090}"

cleanup() {
  docker rm -f "${pod}-server" "${pod}" >/dev/null 2>&1 || true
}
trap cleanup EXIT
cleanup

docker build -q -t web-mcp:boot "${root}/web-mcp"
docker build -q -t web-mcp-searxng:boot "${root}/web-mcp/searxng"

docker run -d --name "${pod}" -p "127.0.0.1:${port}:8000" web-mcp-searxng:boot >/dev/null
docker run -d --name "${pod}-server" --network "container:${pod}" \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges \
  --security-opt seccomp="${root}/web-mcp/seccomp/chromium.json" \
  -e WEB_MCP_LISTEN_HOST=0.0.0.0 -e WEB_MCP_PORT=tcp://10.0.0.1:8080 web-mcp:boot >/dev/null

# The server launches Chromium before it listens, so this covers the browser too.
# WEB_MCP_PORT is what a Kubernetes Service named web-mcp injects, and is ignored.
if ! curl -fsS --retry 60 --retry-delay 1 --retry-all-errors "http://127.0.0.1:${port}/healthz"; then
  docker logs "${pod}-server"
  exit 1
fi
echo

# Engines may refuse a CI runner, so this asks only that the JSON API answers.
docker exec "${pod}-server" python -c 'import json, urllib.request as r
url = "http://127.0.0.1:8888/search?q=boot&format=json"
for attempt in range(60):
    try:
        print("search API:", sorted(json.load(r.urlopen(url, timeout=30))))
        break
    except OSError:
        __import__("time").sleep(1)
else:
    raise SystemExit("search API never answered")'
