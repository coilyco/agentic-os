#!/usr/bin/env bash
# Drives mcp-image-publish.sh against a stub docker, so the skip rule is checked
# without a daemon or a registry. COI-1828
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/mcp-image-publish-test.XXXXXX")"
trap 'rm -rf "${work}"' EXIT
mkdir "${work}/bin"

# The stub answers the tag lookup as MANIFEST says: absent, present or error.
cat >"${work}/bin/docker" <<'STUB'
#!/usr/bin/env bash
case "$1" in
  tag) echo tag >>"${STUB_DIR}/tags" ;;
  push) echo push >>"${STUB_DIR}/pushes" ;;
  manifest)
    case "${MANIFEST}" in
      present) exit 0 ;;
      error) echo "Get ghcr.io: unauthorized" >&2; exit 1 ;;
      *) echo "no such manifest: ghcr.io/coilyco/x:tag" >&2; exit 1 ;;
    esac
    ;;
  buildx) echo "sha256:feedface" ;;
esac
STUB
chmod +x "${work}/bin/docker"

run() {
  rm -f "${work}/tags" "${work}/pushes"
  MANIFEST="$1" PATH="${work}/bin:${PATH}" STUB_DIR="${work}" \
    bash "${here}/mcp-image-publish.sh" x:boot ghcr.io/coilyco/x:tag >"${work}/out" 2>&1
}

run absent
[ -f "${work}/pushes" ] || { echo "an absent tag was not pushed" >&2; exit 1; }

run present
[ ! -f "${work}/pushes" ] || { echo "an existing tag was pushed over" >&2; exit 1; }
grep -q 'already published at sha256:feedface' "${work}/out" \
  || { echo "the skip did not name the digest" >&2; exit 1; }

if run error; then echo "a registry error was read as an absent tag" >&2; exit 1; fi
[ ! -f "${work}/pushes" ] || { echo "a registry error still pushed" >&2; exit 1; }

echo "mcp-image-publish skip rules hold"
