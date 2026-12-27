#!/bin/sh
set -eu

# Audit the owner's registry repos and keep the report on the run page even
# when it fails. See docs/pre-commit-hygiene.md.
report="${RUNNER_TEMP:-/tmp}/hook-coverage.txt"
status=0
just audit-pre-commit-coverage --source github --owner "$OWNER" >"$report" 2>&1 || status=$?
cat "$report"
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    { echo '```'; cat "$report"; echo '```'; } >>"$GITHUB_STEP_SUMMARY"
fi
exit "$status"
