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

# The instruction file lives in the container's home, which aos removes when the launch
# ends. Replay the same plan with the agent command swapped for a read of that file.
env -u GH_TOKEN -u GITHUB_TOKEN aos --role "$role" --agent claude --image "$image" --auth=false --dry-run \
  -- --version >"$work/plan" 2>/dev/null
python3 - "$work/plan" "$work/plan.args" <<'PY'
import shlex, sys
words = shlex.split(open(sys.argv[1]).read().strip().splitlines()[-1])
cut = len(words) - 1 - words[::-1].index("--")
words = words[:cut + 1] + ["sh", "-c", 'cat "$HOME/.claude/CLAUDE.md"']
for word in words:
    if word.startswith("type=bind,source="):
        import os
        os.makedirs(word.split("source=")[1].split(",")[0], exist_ok=True)
open(sys.argv[2], "w").write("\0".join(words))
PY
echo "--- the staged instruction file, read inside the container"
xargs -0 -a "$work/plan.args" env -u GH_TOKEN -u GITHUB_TOKEN >"$work/instruction.md" 2>"$work/instruction.err" || {
  echo "FAIL the replayed launch exited non-zero"; cat "$work/instruction.err"; failed=1; }
if grep -nF "## AOS launch notice" -A2 "$work/instruction.md" >"$work/staged"; then
  echo "PASS the staged instruction file carries the AOS launch notice heading"
  sed 's/^/  /' "$work/staged"
else
  echo "FAIL the staged instruction file carries no AOS launch notice heading"
  tail -5 "$work/instruction.err"; failed=1
fi
exit "$failed"
