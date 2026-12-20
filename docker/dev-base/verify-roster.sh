#!/usr/bin/env bash
# Check a rendered roster directory against itself, so a role or personality added or
# removed in agent-compose needs no edit here (COI-1813).

set -euo pipefail

roster_dir="${1:?usage: verify-roster.sh ROSTER_DIR}"
person="$roster_dir/person.json"

# Name the check, because a bare `jq -e` failure says nothing.
expect_roster() {
  local filter=$1 want=$2 got
  got="$(jq -r "$filter" "$person")"
  if [ "$got" != "$want" ]; then
    echo "roster $filter = $got, expected $want" >&2
    return 1
  fi
}
test -s "$person"
expect_roster '.source' 'roster:core'
expect_roster '(.role_order | length) > 0' true
expect_roster '(.personalities | length) > 0' true
expect_roster '(.role_order | sort) == (.roles | keys)' true
expect_roster '[.roles[].personalities[]] - (.personalities | keys) | join(",")' ''

test -s "$roster_dir/AGENTS.COMPOSE.md"
skills="$(jq -r '(.role_order[] | "role-" + .),
  (.personalities | keys[] | "personality-" + .)' "$person")"
for skill in $skills; do
  if [ ! -s "$roster_dir/.agents/skills/$skill/SKILL.md" ]; then
    echo "roster skill $skill is missing or empty" >&2
    exit 1
  fi
done
