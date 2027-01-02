#!/usr/bin/env bash
# Agent surface for the fleet dev container. See docs/dev-container.md.
set -euo pipefail

feature_dir=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
arch=$(dpkg --print-architecture)
git_name=coilyco-ops
git_email=coilyco-ops@coilysiren.me
export DEBIAN_FRONTEND=noninteractive
export PATH="/usr/local/share/nvm/current/bin:/usr/local/go/bin:/usr/local/bin:$PATH"

require() {
  command -v "$1" >/dev/null 2>&1 || { echo "agentic-os-agent needs $1 from an earlier feature" >&2; exit 1; }
}

fetch_listed() {
  local base=$1 file=$2
  curl --retry 5 --retry-all-errors --retry-delay 2 -fsSL "$base/$file" -o "$work/$file"
  curl --retry 5 --retry-all-errors --retry-delay 2 -fsSL "$base/SHA256SUMS" -o "$work/SHA256SUMS"
  (cd "$work" && grep "[[:space:]]${file}\$" SHA256SUMS | sha256sum -c -)
}

install_packages() {
  apt-get update -o Acquire::Retries=3
  apt-get install -y --no-install-recommends build-essential ca-certificates curl file git gnupg \
    jq less openssh-client patch procps python3 python3-pip python3-venv python3-yaml redis-tools \
    ripgrep shellcheck socat unzip wget xz-utils
  rm -rf /var/lib/apt/lists/*
}

install_aos_binaries() {
  local site surface="$feature_dir/surface" name
  [ -d "$surface" ] || { echo "surface is missing, initializeCommand stages it: docs/dev-container.md" >&2; exit 1; }
  for name in aos aosguard; do
    fetch_listed "$AOSRELEASEBASE/aos-v$AOSVERSION" "$name-linux-$arch"
    install -m 0755 "$work/$name-linux-$arch" "/usr/local/bin/$name"
  done
  install -d /opt/agentic-os
  install -m 0644 "$surface/substrate-repos.txt" /opt/agentic-os/substrate-repos.txt
  site=$(python3 -c 'import site; print(site.getsitepackages()[0])')
  mkdir -p "$site"
  cp -R "$surface/python/agentic_os" "$site/agentic_os"
  python3 -c 'import agentic_os'
  aos --version
  aosguard --version
}

install_aosguard_skill() {
  local source="$work/umbra" skills=/opt/agentic-os/aosguard-skill
  cp -R "$feature_dir/surface/umbra" "$source"
  umbra --project-root "$source/guardfiles" --skills-out "$skills" build \
    --set-version "aos-v$AOSVERSION" --out "$work/aosguard-skill-host"
  test -s "$skills/aosguard/SKILL.md"
  test -s "$skills/aosguard/references/commands.yaml"
}

build_shims() {
  local src="$feature_dir/surface/shim-src" asset="seat-guards-linux-$arch.tar.gz"
  sh "$src/fs-shims/install.sh" /opt/agentic-os/shims
  curl --retry 5 --retry-all-errors --retry-delay 2 -fsSL \
    "$AOSRELEASEBASE/$SEATGUARDSRELEASE/$asset" -o "$work/$asset"
  curl --retry 5 --retry-all-errors --retry-delay 2 -fsSL \
    "$AOSRELEASEBASE/$SEATGUARDSRELEASE/$asset.sha256" -o "$work/$asset.sha256"
  (cd "$work" && sha256sum -c "$asset.sha256")
  tar -xzf "$work/$asset" -C /opt/agentic-os/shims ./git ./rm ./find ./mv ./aws
  (cd "$src/seatguard" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" \
    -o /opt/agentic-os/shims/kubectl ./seatguard)
  for tool in helm ssh scp sftp; do ln -f /opt/agentic-os/shims/kubectl "/opt/agentic-os/shims/$tool"; done
  chmod -R a+rX /opt/agentic-os/shims
}

install_agent_compose() {
  local asset="agent-compose-linux-$arch" src="$feature_dir/agent-compose" name
  for name in "$asset" agent-compose-roster.tar.gz agent-compose-bundles.tar.gz; do
    [ -f "$src/$name" ] \
      || { echo "$name is missing, initializeCommand fetches it: docs/dev-container.md" >&2; exit 1; }
    (cd "$src" && grep "[[:space:]]${name}\$" "$feature_dir/agent-compose.pin" | sha256sum -c -)
  done
  install -m 0755 "$src/$asset" /usr/local/bin/agent-compose
  ln -sf agent-compose /usr/local/bin/acompose
  install -d /usr/local/share/agent-compose
  for name in agent-compose-roster.tar.gz agent-compose-bundles.tar.gz; do
    tar -xzf "$src/$name" -C /usr/local/share/agent-compose
  done
  agent-compose version
}

install_harnesses() {
  npm install -g "@anthropic-ai/claude-code@$CLAUDEVERSION"
  timeout 5m npm install -g "mcporter@$MCPORTERVERSION"
  npm_config_cache="$work/npm-cache" timeout 10m npm install -g "opencode-ai@$OPENCODEVERSION"
  claude --version
  timeout 1m mcporter --help >/dev/null
  opencode --version
}

install_identity_and_settings() {
  git config --system user.name "$git_name"
  git config --system user.email "$git_email"
  install -d /etc/claude-code /opt/agentic-os
  install -m 0644 "$feature_dir/files/claude-managed-settings.json" /etc/claude-code/managed-settings.json
  install -m 0755 "$feature_dir"/files/session-name.sh "$feature_dir"/files/git-identity.sh \
    "$feature_dir"/files/shell-entrypoint.sh /opt/agentic-os/
}

install_uv_pythons() {
  UV_PYTHON_INSTALL_DIR=/opt/uv/python uv python install 3.13 3.12
}

open_toolchain_dirs() {
  local dir
  for dir in /go /usr/local/cargo /usr/local/rustup /opt/uv; do
    if [ -d "$dir" ]; then find "$dir" -type d -exec chmod a+rwx {} +; fi
  done
}

verify_guards() {
  local scratch tool
  for tool in git rm find mv aws; do
    [ "$(PATH="/opt/agentic-os/shims:$PATH" command -v "$tool")" = "/opt/agentic-os/shims/$tool" ] \
      || { echo "$tool is not the guarded shim" >&2; exit 1; }
    case "$(command -v "$tool")" in /opt/agentic-os/shims/*) echo "plain $tool is a shim" >&2; exit 1 ;; esac
  done
  scratch=$(mktemp -d "${TMPDIR:-/tmp}/guard-check.XXXXXX")
  (
    cd "$scratch"
    export PATH="/opt/agentic-os/shims:$PATH"
    git init -q .
    git config user.email a@b.invalid
    git config user.name t
    echo x > f
    git add f
    if git commit --no-verify -q -m x 2>refusal; then echo "commit --no-verify was not refused" >&2; exit 1; fi
    grep -q denied refusal
    git commit -q -m ok
  )
  /bin/rm -rf "$scratch"
}

for needed in npm go umbra just uv codex goose; do require "$needed"; done
work=$(mktemp -d "${TMPDIR:-/tmp}/agent-surface.XXXXXX")
trap '/bin/rm -rf "$work"' EXIT
install_packages
install_aos_binaries
install_aosguard_skill
build_shims
install_agent_compose
install_harnesses
install_identity_and_settings
install_uv_pythons
open_toolchain_dirs
verify_guards
echo "agentic-os agent surface installed"
