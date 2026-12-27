#!/usr/bin/env bash
# COI-118: launch a published dev-base image through a released aos with no push
# credential, and print the raw lines that show the launch notice and no entry-flag
# rejection. Runs from .github/workflows/launch-proof.yml on dispatch only.

set -euo pipefail

image=${LAUNCH_PROOF_IMAGE:?set LAUNCH_PROOF_IMAGE}
platform=${LAUNCH_PROOF_PLATFORM:-linux/amd64}
role=${LAUNCH_PROOF_ROLE:-eng-platform}
minimum=0.1094.0
work=${RUNNER_TEMP:?RUNNER_TEMP is not set}/launch-proof
mkdir -p "$work"
exec > >(tee "$work/proof.out") 2>&1
export DOCKER_DEFAULT_PLATFORM=$platform

version=$(aos version | sed 's/^aos-v//')
echo "aos $version, image $image, platform $platform"
if [ "$(printf '%s\n%s\n' "$minimum" "$version" | sort -V | head -n1)" != "$minimum" ]; then
  echo "FAIL: aos $version is older than $minimum" >&2
  exit 1
fi

docker pull "$image" >"$work/pull.log" 2>&1 || { cat "$work/pull.log"; exit 1; }
marker=$work/started
touch "$marker"

# The launch carries no push credential, so the notice must fire.
rc=0
env -u GH_TOKEN -u GITHUB_TOKEN aos --role "$role" --agent claude --image "$image" --auth=false \
  -- --version >"$work/stdout" 2>"$work/stderr" || rc=$?
echo "aos exit code $rc"
echo "--- stdout"; cat "$work/stdout"
echo "--- stderr"; cat "$work/stderr"
echo "--- assertions"

failed=0
assert() {
  local name=$1 pattern=$2 file=$3 want=$4
  if grep -nF -- "$pattern" "$file" >"$work/hit"; then found=yes; else found=no; fi
  if [ "$found" = "$want" ]; then
    echo "PASS $name"; sed 's/^/  /' "$work/hit"
  else
    echo "FAIL $name ($pattern, wanted present=$want)"; failed=1
  fi
}

assert "host stderr carries the launch notice" "aos: no Git push credential reaches this seat" "$work/stderr" yes
cat "$work/stdout" "$work/stderr" >"$work/both"
assert "no entry-flag rejection" "flag provided but not defined" "$work/both" no
assert "no --no-push-auth rejection" "no-push-auth" "$work/both" no
if [ "$rc" != 0 ]; then echo "FAIL the launch exited $rc"; failed=1; else echo "PASS the launch exited 0"; fi

home=$(sed -n 's/^aos: done *stage session home .*(\(.*\))$/\1/p' "$work/stderr" | head -n1)
echo "session home the launch staged: ${home:-not reported}"
echo "--- diagnostics"
ls -la "${home:-/nonexistent}" 2>&1 | head -20 || true
find /tmp/aos -maxdepth 4 2>&1 | head -30 || true
env -u GH_TOKEN -u GITHUB_TOKEN aos --role "$role" --agent claude --image "$image" --auth=false --dry-run \
  -- --version 2>&1 | sed 's/-e [A-Z_]*TOKEN=[^ ]*/-e <redacted>/g' | head -c 4000 || true
echo
staged=$(find "$HOME" /tmp/aos -newer "$marker" -type f -name CLAUDE.md 2>/dev/null | head -20)
echo "--- staged instruction files since the launch"; echo "$staged"
hit=""
for file in $staged; do
  if grep -nF "## AOS launch notice" "$file" >"$work/staged"; then hit=$file; break; fi
done
if [ -n "$hit" ]; then
  echo "PASS the staged instruction file carries the AOS launch notice heading ($hit)"
  sed 's/^/  /' "$work/staged"
else
  echo "FAIL no staged instruction file carries the AOS launch notice heading"; failed=1
fi
exit "$failed"
