#!/bin/sh
set -eu

# Exit 2 is a failed fetch and alerts. Exit 1 is drift and only fails the run.
# See docs/repo-pointer-sweep.md.
report="${RUNNER_TEMP:-/tmp}/pointer-sweep.txt"
code=0
just sweep-repo-pointers --source github --owner "$OWNER" >"$report" 2>&1 || code=$?
cat "$report"
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    { echo '```'; cat "$report"; echo '```'; } >>"$GITHUB_STEP_SUMMARY"
fi
if [ -n "${GITHUB_OUTPUT:-}" ]; then
    echo "code=$code" >>"$GITHUB_OUTPUT"
fi
exit "$code"
