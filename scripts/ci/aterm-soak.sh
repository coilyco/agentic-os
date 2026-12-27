#!/usr/bin/env bash
# The aterm soak: the whole package, or only what SOAK_RUN matches (COI-4400).
set -euo pipefail

if [ -z "${SOAK_RUN:-}" ]; then
  exec just aterm-test
fi
exec just aterm-test -race -v -timeout 300m -run "$SOAK_RUN" \
  -count="$ATERM_TEST_COUNT" ${SOAK_CPU:+-cpu "$SOAK_CPU"}
