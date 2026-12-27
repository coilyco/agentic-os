#!/usr/bin/env bash
# Install a released aos the way a host fetches one: the release asset, its checksum
# line, then a binary on PATH. RELEASE empty takes the newest carrying the host's arch.
# The host runs this binary, so it follows the host, never the image platform, which an
# arm64 image on an amd64 host reaches through binfmt inside the container.

set -euo pipefail

case "$(uname -m)" in aarch64 | arm64) arch=arm64 ;; *) arch=amd64 ;; esac
asset=aos-linux-$arch
release=${RELEASE:-}
if [ -z "$release" ]; then
  for tag in $(gh release list --repo coilyco/agentic-os --limit 30 --json tagName --jq '.[].tagName' | grep '^aos-v'); do
    if gh release view "$tag" --repo coilyco/agentic-os --json assets --jq '.assets[].name' | grep -qx "$asset"; then
      release=$tag
      break
    fi
  done
fi
[ -n "$release" ] || { echo "no aos release carries $asset" >&2; exit 1; }
echo "installing $release $asset"
mkdir -p "$RUNNER_TEMP/aos-dl" "$RUNNER_TEMP/aos-bin"
gh release download "$release" --repo coilyco/agentic-os --pattern "$asset" --pattern SHA256SUMS --dir "$RUNNER_TEMP/aos-dl"
(cd "$RUNNER_TEMP/aos-dl" && grep "[[:space:]]$asset\$" SHA256SUMS | sha256sum -c -)
install -m 0755 "$RUNNER_TEMP/aos-dl/$asset" "$RUNNER_TEMP/aos-bin/aos"
echo "$RUNNER_TEMP/aos-bin" >> "$GITHUB_PATH"
