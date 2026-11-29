#!/bin/sh
# Cross-compile the version-stamped native AOS binaries from the target manifest.
set -eu

repo_root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
targets="$repo_root/aos-cli/release-targets.txt"
umbra_lock="$repo_root/.umbra/guardfiles/specverb.lock"
version=${AOS_RELEASE_VERSION:-$(
    git -C "$repo_root" describe --tags --exact-match --match 'aos-v*' 2>/dev/null ||
        git -C "$repo_root" rev-parse --short HEAD
)}
version=$(printf '%s' "$version" | tr -d '\r')
if [ -n "${AOS_RELEASE_DIST:-}" ]; then
    dist=$AOS_RELEASE_DIST
else
    dist="$repo_root/dist"
    rm -rf "$dist"
fi
launch_profiles="$repo_root/.agents/harness-launch-profiles.yaml"
if [ ! -s "$launch_profiles" ]; then
    echo "missing AOS launch profiles: $launch_profiles" >&2
    exit 1
fi
launch_profiles_b64=$(base64 < "$launch_profiles" | tr -d '\n')

checksum() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1"
    else
        shasum -a 256 "$1"
    fi
}

verify_checksum() {
    directory=$1
    if command -v sha256sum >/dev/null 2>&1; then
        (cd "$directory" && sha256sum -c -)
    else
        (cd "$directory" && shasum -a 256 -c -)
    fi
}

download_umbra() {
    host_os=$(go env GOOS | tr -d '\r')
    host_arch=$(go env GOARCH | tr -d '\r')
    # The driver and the lock must agree on the framework version, so the lock
    # is the only pin. A second one drifts and the older driver fails closed.
    umbra_version=$(
        sed -n 's/^[[:space:]]*"cliGuard":[[:space:]]*"v\{0,1\}\([0-9.]*\)".*/\1/p' \
            "$umbra_lock"
    )
    asset="umbra-${host_os}-${host_arch}"
    host_suffix=""
    if [ "$host_os" = "windows" ]; then
        host_suffix=".exe"
        asset="${asset}${host_suffix}"
    fi
    umbra="$release_build/umbra${host_suffix}"
    base="https://github.com/coilyco/umbra/releases/download/v${umbra_version}"
    if [ -z "$umbra_version" ]; then
        echo "$umbra_lock does not pin cliGuard" >&2
        exit 1
    fi
    curl --retry 5 --retry-all-errors --retry-delay 2 -fsSL \
        "${base}/${asset}" -o "$release_build/$asset"
    curl --retry 5 --retry-all-errors --retry-delay 2 -fsSL \
        "${base}/SHA256SUMS" -o "$release_build/SHA256SUMS"
    grep "[[:space:]]${asset}$" "$release_build/SHA256SUMS" \
        | verify_checksum "$release_build"
    mv "$release_build/$asset" "$umbra"
    chmod 0755 "$umbra"
}

build_aosguard_skill() {
    source="$release_build/aosguard-skill-source"
    host_binary="$release_build/aosguard-skill-host"
    cp -R "$repo_root/.umbra" "$source"
    "$umbra" \
        --project-root "$source/guardfiles" \
        --skills-out "$release_build/aosguard-skill" \
        build \
        --set-version "$version" \
        --out "$host_binary"
    test -s "$release_build/aosguard-skill/aosguard/SKILL.md"
    test -s "$release_build/aosguard-skill/aosguard/references/commands.yaml"
    rm -rf "$source" "$host_binary"
}

build_bundle() {
    target=$1
    goos=${target%%/*}
    goarch=${target#*/}
    suffix=""
    if [ "$goos" = "windows" ]; then
        suffix=".exe"
    fi

    bundle_root="$release_build/aos-bundle-${goos}-${goarch}"
    bundle="$dist/aos-bundle-${goos}-${goarch}.tar.gz"
    mkdir -p \
        "$bundle_root/bin" \
        "$bundle_root/share/aos/python/agentic_os" \
        "$bundle_root/share/aos/repositories"
    cp "$dist/aos-${goos}-${goarch}${suffix}" \
        "$bundle_root/bin/aos${suffix}"
    cp "$dist/aosguard-${goos}-${goarch}${suffix}" \
        "$bundle_root/bin/aosguard${suffix}"
    cp -R "$release_build/aosguard-skill" \
        "$bundle_root/share/aos/aosguard-skill"
    sh "$repo_root/scripts/guardfile-python-modules.sh" "$repo_root" |
        while IFS= read -r module; do
            cp "$module" "$bundle_root/share/aos/python/agentic_os/"
        done
    cp "$repo_root/aos-cli/repositories/substrate-repos.txt" \
        "$repo_root/aos-cli/repositories/sealed-repos.gitignore" \
        "$bundle_root/share/aos/repositories/"
    sh "$repo_root/scripts/stage-shim-src.sh" "$bundle_root/share/aos/shim-src"
    printf '%s\n' "$version" > "$bundle_root/share/aos/version.txt"
    tar -czf "$bundle" -C "$bundle_root" .
    rm -rf "$bundle_root"
    echo "$bundle"
}

build_aosguard() {
    target=$1
    goos=${target%%/*}
    goarch=${target#*/}
    source="$release_build/aosguard-source-${goos}-${goarch}"
    raw="$release_build/aosguard"
    wrapper="$release_build/aosguard-release"
    out="$dist/aosguard-${goos}-${goarch}"
    if [ "$goos" = "windows" ]; then
        raw="${raw}.exe"
        out="${out}.exe"
    fi

    cp -R "$repo_root/.umbra" "$source"
    project="$source/guardfiles"
    python3 - "$project/specverb.lock" "$project/go.mod" "$project/go.sum" <<'PY'
import json
import pathlib
import sys

lock = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
pathlib.Path(sys.argv[2]).write_text("\n".join(lock["goMod"]) + "\n", encoding="utf-8")
pathlib.Path(sys.argv[3]).write_text("\n".join(lock["goSum"]) + "\n", encoding="utf-8")
PY
    "$umbra" --project-root "$project" gen --out "$project/main.go"
    # Specgen materialization decodes gzip locks before embedding. After `gen`,
    # this direct cross-build stages every decoded lock.
    find "$project" -type f -name '*.lock.json.gz' -print |
        while IFS= read -r encoded_lock; do
            decoded_lock=${encoded_lock%.gz}
            gzip -dc "$encoded_lock" > "$decoded_lock"
            mv "$decoded_lock" "$encoded_lock"
        done
    (
        cd "$project"
        GOPROXY=direct GOSUMDB=off \
            GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 \
            go build -trimpath -ldflags "-s -w -X main.Version=${version}" -o "$raw" .
    )
    cp -R "$repo_root/aosguard-release" "$wrapper"
    mkdir -p "$wrapper/payload/agentic_os"
    cp "$raw" "$wrapper/payload/aosguard"
    sh "$repo_root/scripts/guardfile-python-modules.sh" "$repo_root" |
        while IFS= read -r module; do
            cp "$module" "$wrapper/payload/agentic_os/"
        done
    (
        cd "$wrapper"
        GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 \
            go build -trimpath -ldflags "-s -w" -o "$out" .
    )
    rm -rf "$source" "$wrapper" "$raw"
    echo "$out"
}

# aterm ships on its own target list, which carries no Windows entry. See
# aterm/release-targets.txt and agentic-os#1264.
aterm_targets="$repo_root/aterm/release-targets.txt"

aterm_builds_target() {
    awk -v want="$1" '!/^[[:space:]]*(#|$)/ && $0 == want { found = 1 }
        END { exit found ? 0 : 1 }' "$aterm_targets"
}

build_aterm() {
    target=$1
    if ! aterm_builds_target "$target"; then
        return 0
    fi
    goos=${target%%/*}
    goarch=${target#*/}
    out="$dist/treehouse-${goos}-${goarch}"
    if [ -e "$out" ]; then
        echo "duplicate release output: $out" >&2
        exit 1
    fi
    (
        cd "$repo_root/aterm"
        GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 \
            go build -trimpath \
            -ldflags "-s -w -X main.version=${version}" \
            -o "$out" .
    )
    echo "$out"
    # The deploy repo's seat image fetches the old asset name, so linux keeps a
    # copy under it for the alias window (COI-3950).
    if [ "$goos" = "linux" ]; then
        cp "$out" "$dist/aterm-${goos}-${goarch}"
    fi
    # The bare darwin binary stays for the release check, but the formula
    # installs the signed bundle. See docs/aos-cli.md.
    if [ "$goos" = "darwin" ]; then
        sh "$repo_root/scripts/aterm-sign-darwin.sh" "$out" "$out.app.tar.gz"
    fi
}

mkdir -p "$dist"
# aterm embeds its web client (aterm/client_embed.go), so the client is built
# and staged before the first Go build, or the daemon serves nothing at `/`.
(cd "$repo_root" && just aterm-client-embed)
release_build=$(mktemp -d)
trap 'rm -rf "$release_build"' EXIT HUP INT TERM
download_umbra
build_aosguard_skill

while IFS= read -r target || [ -n "$target" ]; do
    target=$(printf '%s' "$target" | tr -d '\r')
    case "$target" in
        ""|\#*) continue ;;
    esac
    goos=${target%%/*}
    goarch=${target#*/}
    if [ "$goos" = "$target" ] || [ "$goarch" = "$target" ] ||
        [ -z "$goos" ] || [ -z "$goarch" ]; then
        echo "invalid release target: $target" >&2
        exit 1
    fi
    case "$goos/$goarch" in
        *[!a-z0-9/_-]*|*/*/*)
            echo "unsafe release target: $target" >&2
            exit 1
            ;;
    esac
    out="$dist/aos-${goos}-${goarch}"
    compose_out="$dist/aoscompose-${goos}-${goarch}"
    if [ "$goos" = "windows" ]; then
        out="${out}.exe"
        compose_out="${compose_out}.exe"
    fi
    if [ -e "$out" ] || [ -e "$compose_out" ]; then
        echo "duplicate release output: $out or $compose_out" >&2
        exit 1
    fi
    (
        cd "$repo_root/aos-cli"
        GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 \
            go build -trimpath \
            -ldflags "-s -w -X main.version=${version} -X main.compiledHarnessLaunchProfilesBase64=${launch_profiles_b64}" \
            -o "$out" .
    )
    cp "$out" "$compose_out"
    build_aterm "$target"
    build_aosguard "$target"
    build_bundle "$target"
    echo "$out"
    echo "$compose_out"
done < "$targets"

(
    cd "$dist"
    for asset in aos-* aoscompose-* aosguard-* treehouse-* aterm-*; do
        checksum "$asset"
    done > SHA256SUMS
)
echo "$dist/SHA256SUMS"
echo "version: $version"
