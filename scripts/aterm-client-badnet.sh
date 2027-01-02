#!/usr/bin/env bash
# Run the bad-network lane: the real app in jsdom against a real daemon behind a lossy
# link (COI-5890). Builds the daemon from aterm/ unless --aterm names a built one.
#
# Usage: aterm-client-badnet.sh [--conditions a,b] [--budget S] [--cap S] [--aterm BIN]
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
conditions=all budget=30 cap=150 aterm=""
while [ $# -gt 0 ]; do
    case "$1" in
        --conditions) conditions="${2:?--conditions wants a list}"; shift 2 ;;
        --budget) budget="${2:?--budget wants seconds}"; shift 2 ;;
        --cap) cap="${2:?--cap wants seconds}"; shift 2 ;;
        --aterm) aterm="${2:?--aterm wants a binary}"; shift 2 ;;
        *) echo "aterm-client-badnet: unknown argument $1" >&2; exit 2 ;;
    esac
done

if [ -z "${aterm}" ]; then
    built="$(mktemp -d)"
    trap 'rm -rf "${built}"' EXIT
    aterm="${built}/treehouse"
    go build -C "${root}/aterm" -o "${aterm}" .
fi
[ -x "${aterm}" ] || { echo "aterm-client-badnet: ${aterm} is not an executable" >&2; exit 2; }
command -v python3 >/dev/null || { echo "aterm-client-badnet: the fixture seats need python3" >&2; exit 2; }

cd "${root}/aterm-client"
ATERM_BADNET=1 ATERM_BADNET_BIN="${aterm}" ATERM_BADNET_CONDITIONS="${conditions}" \
    ATERM_BADNET_BUDGET_S="${budget}" ATERM_BADNET_CAP_S="${cap}" \
    pnpm exec vitest run --project badnet
echo "results: ${root}/aterm-client/badnet-out/results-latest.json"
