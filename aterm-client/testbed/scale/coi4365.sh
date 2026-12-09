#!/usr/bin/env bash
# Temporary (COI-4365). `build` puts main beside this head, `measure` compares them.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
case "$1" in
  build)
    git fetch --depth=1 origin 7f0dc2d53b2da48b3c77435596a35ac79fdce318
    git worktree add ../main-src FETCH_HEAD
    (cd ../main-src && just aterm-client-install && ATERM_BUILD=testbed just aterm-client-build)
    cp -R ../main-src/aterm-client/dist aterm-client/dist-main
    ATERM_BUILD=testbed just aterm-client-build
    ATERM_BUILD=testbed just aterm-client-build-testbed-treehouse
    ;;
  measure)
    cd aterm-client
    pnpm() { corepack pnpm "$@"; }
    diag=(pnpm exec playwright test seat-scale-diag --project=desktop-1440 --workers=1
      --reporter=line --output=testbed/out/diag)
    PHASE=quiet "${diag[@]}"
    ATERM_TESTBED_LANE=behavior pnpm exec playwright test --grep-invert "@quirk|diag" \
      --workers=3 --max-failures=0 --reporter=line >/tmp/load.log 2>&1 &
    load=$!
    sleep 45
    PHASE=loaded "${diag[@]}"
    if kill -0 "$load" 2>/dev/null; then echo "load still running when measuring ended"; else echo "load ended early"; fi
    kill "$load" 2>/dev/null || true
    ;;
esac
