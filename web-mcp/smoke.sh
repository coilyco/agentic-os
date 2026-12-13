#!/usr/bin/env bash
# Run the pod shape in local Docker and probe it, then remove it.
# With a guardfile path, mcp-beaver fronts the server as it does when deployed.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
guardfile="${1:-}"
beaver_image="${MCP_BEAVER_IMAGE:-ghcr.io/coilyco/mcp-beaver:c67160c80976bdd562c8ec6664229c09b69dded3}"
port="${WEB_MCP_SMOKE_PORT:-18080}"
pod="web-mcp-smoke"

cleanup() {
  docker rm -f "${pod}-beaver" "${pod}-server" "${pod}" >/dev/null 2>&1 || true
}
trap cleanup EXIT
cleanup

docker build -q -t web-mcp:smoke "${here}"
docker build -q -t web-mcp-searxng:smoke "${here}/searxng"

# SearXNG holds the network namespace, so it is the only one publishing ports.
docker run -d --name "${pod}" -p "127.0.0.1:${port}:8080" -p "127.0.0.1:$((port + 1)):8000" \
  web-mcp-searxng:smoke >/dev/null
# The second published port reaches the server only when it binds beyond loopback.
docker run -d --name "${pod}-server" --network "container:${pod}" --shm-size=512m \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges \
  --security-opt seccomp="${here}/seccomp/chromium.json" \
  -e WEB_MCP_LISTEN_HOST="$([[ -n "${guardfile}" ]] && echo 127.0.0.1 || echo 0.0.0.0)" \
  web-mcp:smoke >/dev/null

target="http://127.0.0.1:$((port + 1))/mcp"
if [[ -n "${guardfile}" ]]; then
  # mcp-beaver publishes amd64 only, so an arm64 host emulates it.
  docker run -d --name "${pod}-beaver" --network "container:${pod}" --platform linux/amd64 \
    -v "$(cd "$(dirname "${guardfile}")" && pwd)/$(basename "${guardfile}"):/spec/web.mcp.kdl:ro" \
    "${beaver_image}" serve-upstream /spec/web.mcp.kdl --connect-timeout 2m --http :8080 >/dev/null
  target="http://127.0.0.1:${port}/mcp"
fi

for _ in $(seq 60); do
  curl -fsS -o /dev/null "${target%/mcp}/healthz" 2>/dev/null && break
  sleep 1
done

status=0
(cd "${here}" && uv run -q python probe.py "${target}") || status=$?
if [[ "${status}" != 0 ]]; then
  docker logs --tail 40 "${pod}-server" || true
  docker logs --tail 20 "${pod}" || true
  docker logs --tail 20 "${pod}-beaver" || true
fi
exit "${status}"
