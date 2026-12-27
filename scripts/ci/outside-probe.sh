#!/usr/bin/env bash
# Prints status and time per try, never the address a name resolved to (COI-6054).
set -u
init='{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"outside-probe","version":"0"}}}'
fmt='%{http_code} connect=%{time_connect}s total=%{time_total}s'
for url in "$@"; do
  for i in 1 2 3; do
    if [[ "$url" == */mcp ]]; then
      out=$(curl -s -o /dev/null -m 10 -w "$fmt" -X POST -H 'Content-Type: application/json' \
        -H 'Accept: application/json, text/event-stream' -d "$init" "$url" || true)
    else
      out=$(curl -s -o /dev/null -m 10 -w "$fmt" "$url" || true)
    fi
    echo "$(date -u +%H:%M:%SZ) $url try $i: $out"
  done
done
