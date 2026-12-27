#!/usr/bin/env bash
# Prove a published dev-base image keeps a plain PATH, and that a seat shell leads
# with the guard shims. IMAGE comes from the step. Mode is plain or seat (COI-5450).
# Each mode prints the raw lines it read and fails the job on a mismatch.

set -euo pipefail

: "${IMAGE:?IMAGE is required}"
mode=${1:?usage: dev-base-shims-proof.sh plain|seat}
shims=/opt/agentic-os/shims

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

docker pull --quiet "$IMAGE" >/dev/null
echo "image: $(docker image inspect --format '{{index .RepoDigests 0}}' "$IMAGE")"

case "$mode" in
plain)
  tools=(git rm find mv aws)
  out=$(docker run --rm "$IMAGE" sh -c 'echo $PATH; for t in git rm find mv aws; do command -v $t; done; echo "[${CLAUDE_ENV_FILE:-}]"')
  ;;
seat)
  tools=(git rm find mv aws kubectl helm ssh)
  out=$(docker run --rm "$IMAGE" bash -c '. /opt/agentic-os/shims/claude-env.sh; echo $PATH; for t in git rm find mv aws kubectl helm ssh; do command -v $t; done')
  ;;
*) fail "unknown mode $mode" ;;
esac

echo "--- raw output ($mode)"
printf '%s\n' "$out"
echo "---"

mapfile -t lines <<<"$out"
want=$((${#tools[@]} + 1))
[ "$mode" = plain ] && want=$((want + 1))
[ "${#lines[@]}" -eq "$want" ] || fail "read ${#lines[@]} lines, want $want, so a tool did not resolve"

for i in "${!tools[@]}"; do
  tool=${tools[$i]}
  path=${lines[$((i + 1))]}
  if [ "$mode" = plain ]; then
    case "$path" in
    "$shims"/*) fail "plain $tool is a shim: $path" ;;
    /*) ;;
    *) fail "plain $tool did not resolve to an absolute path: $path" ;;
    esac
  else
    [ "$path" = "$shims/$tool" ] || fail "seat $tool resolves to $path, want $shims/$tool"
  fi
done

if [ "$mode" = plain ]; then
  case "${lines[0]}" in *"$shims"*) fail "plain PATH holds $shims" ;; esac
  [ "${lines[$((want - 1))]}" = "[]" ] || fail "CLAUDE_ENV_FILE is not empty: ${lines[$((want - 1))]}"
else
  case "${lines[0]}" in *"$shims"*) ;; *) fail "seat PATH lacks $shims" ;; esac
fi
echo "ok: $mode"
