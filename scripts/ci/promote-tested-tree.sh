#!/usr/bin/env bash
# Whether promote may release on the merged pull request's own ci run (COI-4048).
# Writes tested=true only when a successful pull_request ci run recorded this exact tree.
set -euo pipefail

: "${REPO:?REPO is required}" "${SHA:?SHA is required}"
out=${GITHUB_OUTPUT:-/dev/stdout}
tree=$(git rev-parse "${SHA}^{tree}")

answer() {
  echo "tested=$1" >>"$out"
  echo "$2"
  exit 0
}

pr=$(gh api "repos/$REPO/commits/$SHA/pulls" \
  --jq '[.[] | select(.merged_at != null)][0] | "\(.number) \(.head.sha)"' 2>/dev/null || true)
case "$pr" in
  "" | "null null") answer false "no merged pull request carries $SHA, so the gate runs" ;;
esac
read -r number head <<<"$pr"

runs=$(gh api "repos/$REPO/actions/workflows/ci.yml/runs?event=pull_request&status=success&head_sha=$head&per_page=20" \
  --jq '.workflow_runs[].id')
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
for run in $runs; do
  rm -rf "${dir:?}/tested-tree"
  gh run download "$run" --repo "$REPO" --name tested-tree --dir "$dir" >/dev/null 2>&1 || continue
  if [ "$(cat "$dir/tested-tree" 2>/dev/null)" = "$tree" ]; then
    answer true "ci run $run of #$number tested tree $tree, so promote releases on it"
  fi
done
answer false "no successful ci run of #$number tested tree $tree, so the gate runs"
