#!/usr/bin/env bash
# Verify the complete language and operator surface on every published architecture.

set -euo pipefail

image="${IMAGE_BASE}:${TAG}"
IFS=',' read -r -a platforms <<< "${PLATFORMS:-linux/amd64,linux/arm64}"
for platform in "${platforms[@]}"; do
  platform="${platform//[[:space:]]/}"
  [ -n "$platform" ] || continue
  echo "verifying ${image} on ${platform}"
  docker run --rm --platform "$platform" --entrypoint bash "$image" \
    -euo pipefail -c '
      dpkg-query -W \
        libasound2-dev \
        libudev-dev \
        libwayland-dev \
        libxkbcommon-dev \
        pkg-config
      cargo --version
      trunk --version
      rustup target list --installed | grep -qx wasm32-unknown-unknown
      node --version
      go version
      dotnet --list-sdks
      python --version
      pipenv --version
      aosguard --version
      # A plain run gets the real tools. A seat leads its PATH with the shims, or sources
      # claude-env.sh as CLAUDE_ENV_FILE does, and gets the guards (COI-5450).
      test -z "${CLAUDE_ENV_FILE:-}"
      for t in git rm find mv aws; do
        case "$(command -v "$t")" in /opt/agentic-os/shims/*) echo "plain $t is a shim"; exit 1;; esac
        test "$(PATH="/opt/agentic-os/shims:$PATH" command -v "$t")" = "/opt/agentic-os/shims/$t"
      done
      test "$(bash -c ". /opt/agentic-os/shims/claude-env.sh; command -v find")" = /opt/agentic-os/shims/find
      test -s /opt/agentic-os/aosguard-skill/aosguard/SKILL.md
      test -s /opt/agentic-os/aosguard-skill/aosguard/references/commands.yaml
      pkg-config --exists wayland-client xkbcommon
      printf "%s\\n" \
        "#include <wayland-client.h>" \
        "#include <xkbcommon/xkbcommon.h>" \
        "int main(void) { return 0; }" \
        > /tmp/bevy-native-smoke.c
      cc /tmp/bevy-native-smoke.c \
        $(pkg-config --cflags --libs wayland-client xkbcommon) \
        -o /tmp/bevy-native-smoke
      /tmp/bevy-native-smoke
    '
done
