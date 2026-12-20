#!/bin/sh
# Verify checksums, package metadata, and the native release binaries.
set -eu

repo_root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
dist=${AOS_RELEASE_DIST:-"$repo_root/dist"}
version=${AOS_RELEASE_VERSION:?AOS_RELEASE_VERSION is required}
bare=${version#aos-v}

# The agent a role launches by default is configuration, owned by the launch
# profiles the release binaries are stamped from. Derive it, never restate it.
role_default_agent() {
    profiles="$repo_root/.agents/harness-launch-profiles.yaml"
    agent=$(awk -v role="$1" '
        $1 == role ":" { found = 1; next }
        found && $1 == "agent:" { print $2; exit }
        found && $0 ~ /^  [^ ]/ { exit }
    ' "$profiles")
    if [ -z "$agent" ]; then
        echo "$profiles declares no default agent for role $1" >&2
        exit 1
    fi
    printf '%s\n' "$agent"
}

(
    cd "$dist"
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum -c SHA256SUMS
    else
        shasum -a 256 -c SHA256SUMS
    fi
)

# One family per released binary, plus the bundle, counted from the owning
# target lists. aterm has its own, so it is counted apart. See docs/aos-cli.md.
count_targets() {
    awk '!/^[[:space:]]*(#|$)/ { count++ } END { print count+0 }' "$1"
}
release_families="aos aos-bundle aoscompose aosguard"
family_count=$(printf '%s\n' $release_families | wc -l | tr -d ' ')
target_count=$(count_targets "$repo_root/aos-cli/release-targets.txt")
aterm_target_count=$(count_targets "$repo_root/aterm/release-targets.txt")
# Each darwin aterm also ships as a signed app bundle archive.
aterm_app_count=$(awk '!/^[[:space:]]*(#|$)/ && /^darwin\// { count++ } END { print count+0 }' \
    "$repo_root/aterm/release-targets.txt")
# Each linux treehouse also ships as aterm for the alias window.
alias_count=$(awk '!/^[[:space:]]*(#|$)/ && /^linux\// { count++ } END { print count+0 }' \
    "$repo_root/aterm/release-targets.txt")
expected_count=$((target_count * family_count + aterm_target_count + aterm_app_count + alias_count))
checksum_count=$(wc -l < "$dist/SHA256SUMS" | tr -d ' ')
if [ "$expected_count" -ne "$checksum_count" ]; then
    echo "expected $expected_count checksums ($target_count targets x $family_count families:" >&2
    echo "  $release_families, plus $aterm_target_count treehouse, $aterm_app_count treehouse app and $alias_count aterm alias), found $checksum_count" >&2
    exit 1
fi
# A Windows aterm would open no window, so the artifact must not exist at all.
if [ -e "$dist/treehouse-windows-amd64.exe" ] || [ -e "$dist/aterm-windows-amd64.exe" ]; then
    echo "aterm is unix-only (agentic-os#1264) but a Windows binary was built" >&2
    exit 1
fi
# Every aterm binary must carry the client the release built, found by the
# bundle name the staged index.html points at.
client_script=$(grep -o 'index-[A-Za-z0-9_-]*\.js' "$repo_root/aterm-client/dist/index.html" | head -1)
if [ -z "$client_script" ]; then
    echo "no built client at aterm-client/dist/index.html to check the aterm binaries against" >&2
    exit 1
fi
for aterm_binary in "$dist"/treehouse-* "$dist"/aterm-*; do
    case "$aterm_binary" in *.app.tar.gz) continue ;; esac
    if ! grep -aqF "$client_script" "$aterm_binary"; then
        echo "$aterm_binary does not embed the client ($client_script)" >&2
        exit 1
    fi
done
if grep -E '(aterm|treehouse)-windows-amd64.exe' "$dist/aos.json" >/dev/null 2>&1; then
    echo "the Scoop manifest still installs aterm" >&2
    exit 1
fi

# The darwin aterm ships as a signed bundle, read back for its identifier
# and a requirement with no build hash. AOS_RELEASE_UNSIGNED=1 is never a release.
app_identifier=dev.coilyco.treehouse
for target in $(awk '!/^[[:space:]]*(#|$)/ && /^darwin\// { print }' \
    "$repo_root/aterm/release-targets.txt"); do
    goos=${target%%/*}
    goarch=${target#*/}
    app_archive="$dist/treehouse-${goos}-${goarch}.app.tar.gz"
    if [ ! -s "$app_archive" ]; then
        echo "missing the signed aterm app bundle: $app_archive" >&2
        exit 1
    fi
    app_dir=$(mktemp -d)
    tar -xzf "$app_archive" -C "$app_dir"
    app="$app_dir/Treehouse.app"
    test -x "$app/Contents/MacOS/treehouse"
    grep -F "<string>$app_identifier</string>" "$app/Contents/Info.plist" >/dev/null || {
        echo "$app_archive does not carry the bundle identifier $app_identifier" >&2
        exit 1
    }
    if [ -z "${AOS_RELEASE_UNSIGNED:-}" ]; then
        if ! command -v rcodesign >/dev/null 2>&1; then
            echo "rcodesign is required to read back the aterm app signature" >&2
            exit 1
        fi
        requirement=$(rcodesign print-signature-info "$app" | grep -F 'designated(3)' | head -1)
        case "$requirement" in
            *cdhash*) requirement="" ;;
            *"(identifier \"$app_identifier\")"*"certificate "*" = H\""*) ;;
            *) requirement="" ;;
        esac
        if [ -z "$requirement" ]; then
            echo "$app_archive designated requirement is not identifier plus certificate" >&2
            exit 1
        fi
    fi
    # On a Mac, ask the platform's own verifier as well, the one TCC trusts.
    if command -v codesign >/dev/null 2>&1; then
        codesign --verify --deep --strict "$app"
        if [ -z "${AOS_RELEASE_UNSIGNED:-}" ] &&
            codesign -d -r- "$app" 2>&1 | grep -F 'cdhash' >/dev/null; then
            echo "$app_archive pins a build hash under codesign" >&2
            exit 1
        fi
    fi
    rm -rf "$app_dir"
done

for target in $(awk '!/^[[:space:]]*(#|$)/ { print }' \
    "$repo_root/aos-cli/release-targets.txt"); do
    goos=${target%%/*}
    goarch=${target#*/}
    bundle="$dist/aos-bundle-${goos}-${goarch}.tar.gz"
    tar -tzf "$bundle" | grep -Fx './share/aos/aosguard-skill/aosguard/SKILL.md' >/dev/null
    tar -tzf "$bundle" | grep -Fx './share/aos/aosguard-skill/aosguard/references/commands.yaml' >/dev/null
    sh "$repo_root/scripts/guardfile-python-modules.sh" "$repo_root" |
        while IFS= read -r module; do
            tar -tzf "$bundle" |
                grep -Fx "./share/aos/python/agentic_os/$(basename "$module")" >/dev/null
        done
    tar -tzf "$bundle" | grep -Fx './share/aos/repositories/substrate-repos.txt' >/dev/null
    tar -tzf "$bundle" | grep -Fx './share/aos/shim-src/fs-shims/git_guard.py' >/dev/null
    tar -tzf "$bundle" | grep -Fx './share/aos/shim-src/fs-shims/ssh_guard.py' >/dev/null
    tar -tzf "$bundle" | grep -Fx './share/aos/shim-src/fs-shims/kube_guard.py' >/dev/null
    tar -tzf "$bundle" | grep -Fx './share/aos/shim-src/fs-shims/aws_guard.py' >/dev/null
    tar -tzf "$bundle" | grep -Fx './share/aos/shim-src/fs-shims/refusal_span.py' >/dev/null
done

python3 -m json.tool "$dist/aos.json" >/dev/null
if command -v ruby >/dev/null 2>&1; then
    ruby -c "$dist/aos.rb" >/dev/null
fi
grep -F "version \"${bare}\"" "$dist/aos.rb" >/dev/null
grep -F "\"version\": \"${bare}\"" "$dist/aos.json" >/dev/null
grep -F '"aoscompose"' "$dist/aos.rb" >/dev/null
grep -F '"aoscompose"' "$dist/aos.json" >/dev/null
grep -F "aoscomposed" "$dist/aos.rb" >/dev/null
grep -F "aoscomposed" "$dist/aos.json" >/dev/null

case "$(uname -s)/$(uname -m)" in
    Darwin/arm64)
        native_aos="$dist/aos-darwin-arm64"
        native_aoscompose="$dist/aoscompose-darwin-arm64"
        native_aosguard="$dist/aosguard-darwin-arm64"
        native_treehouse="$dist/treehouse-darwin-arm64"
        ;;
    Linux/x86_64)
        native_aos="$dist/aos-linux-amd64"
        native_aoscompose="$dist/aoscompose-linux-amd64"
        native_aosguard="$dist/aosguard-linux-amd64"
        native_treehouse="$dist/treehouse-linux-amd64"
        ;;
    Linux/aarch64 | Linux/arm64)
        native_aos="$dist/aos-linux-arm64"
        native_aoscompose="$dist/aoscompose-linux-arm64"
        native_aosguard="$dist/aosguard-linux-arm64"
        native_treehouse="$dist/treehouse-linux-arm64"
        ;;
    *)
        native_aos=""
        native_aoscompose=""
        native_aosguard=""
        native_treehouse=""
        ;;
esac
if [ -n "$native_aos" ]; then
    actual=$("$native_aos" version)
    if [ "$actual" != "$version" ]; then
        echo "native binary reports $actual, expected $version" >&2
        exit 1
    fi
    actual=$("$native_aoscompose" version)
    if [ "$actual" != "$version" ]; then
        echo "native aoscompose binary reports $actual, expected $version" >&2
        exit 1
    fi
    aos_plan=$("$native_aos" \
        --agent codex \
        --role eng-platform \
        --image agentic-os:test \
        --auth=false \
        --dry-run \
        -- \
        --version)
    printf '%s\n' "$aos_plan" | grep -F -- "--composed" >/dev/null
    printf '%s\n' "$aos_plan" | grep -F -- "--guarded" >/dev/null
    aoscompose_plan=$("$native_aoscompose" \
        --agent codex \
        --role eng-platform \
        --image agentic-os:test \
        --auth=false \
        --dry-run \
        -- \
        --version)
    printf '%s\n' "$aoscompose_plan" | grep -F -- "--composed" >/dev/null
    printf '%s\n' "$aoscompose_plan" | grep -F -- "--guarded" >/dev/null
    smoke_dir=$(mktemp -d)
    trap 'rm -rf "$smoke_dir"' EXIT HUP INT TERM
    # The launch profiles own which agent a role defaults to, so read the
    # expected agent from them rather than restating it here.
    platform_agent=$(role_default_agent eng-platform)
    director_agent=$(role_default_agent prod-director)
    (
        cd "$smoke_dir"
        aoscompose_default_plan=$("$native_aoscompose" \
            --image agentic-os:test \
            --auth=false \
            --dry-run \
            eng-platform)
        printf '%s\n' "$aoscompose_default_plan" | grep -F -- "--role eng-platform" >/dev/null
        printf '%s\n' "$aoscompose_default_plan" | grep -F -- "--layout $platform_agent" >/dev/null
        printf '%s\n' "$aoscompose_default_plan" | grep -F -- "-- $platform_agent" >/dev/null
        aoscompose_director_plan=$("$native_aoscompose" \
            --image agentic-os:test \
            --auth=false \
            --dry-run \
            prod-director)
        printf '%s\n' "$aoscompose_director_plan" | grep -F -- "--role prod-director" >/dev/null
        printf '%s\n' "$aoscompose_director_plan" | grep -F -- "--layout $director_agent" >/dev/null
        printf '%s\n' "$aoscompose_director_plan" | grep -F -- "-- $director_agent" >/dev/null
        "$native_aosguard" --help >/dev/null
        "$native_aosguard" --version | grep -Fx "aosguard version $version" >/dev/null
        "$native_aosguard" ops aws --help >/dev/null
        "$native_treehouse" --help >/dev/null
        "$native_treehouse" --version |
            grep -Fx "treehouse version $version" >/dev/null
        # The old name still runs, and says it is the old name.
        ln -s "$native_treehouse" "$smoke_dir/aterm"
        "$smoke_dir/aterm" --version 2>alias-note.txt |
            grep -Fx "treehouse version $version" >/dev/null
        grep -F "old name of \`treehouse\`" alias-note.txt >/dev/null

        cp "$repo_root/aterm/testdata/agent-compose" .
        cp "$repo_root/aterm/testdata/aos" .
        cp "$repo_root/aterm/testdata/roster.json" .
        cp "$repo_root/aterm/testdata/prod-director-codex-overlay.json" .
        chmod 0755 agent-compose aos
        # The roster is a live read, so a released aterm that cannot parse it
        # refuses every launch. Listing it exercises that path without a window.
        AGENT_COMPOSE_BIN="$smoke_dir/agent-compose" \
            "$native_treehouse" --list | grep -F "prod-director" >/dev/null
        "$native_treehouse" \
            --expression acting \
            --task-title agentic-os-release-smoke \
            --working-directory "$smoke_dir" \
            --agent-compose-bin "$smoke_dir/agent-compose" \
            --aos-bin "$smoke_dir/aos" \
            --dry-run --json \
            prod-director codex -- --resume > launch.json
        # A role that left the roster must be refused, and the refusal has to
        # name the roster rather than fail for some unrelated reason.
        stale_status=0
        AGENT_COMPOSE_BIN="$smoke_dir/agent-compose" \
            "$native_treehouse" --working-directory "$smoke_dir" \
            --dry-run engineer codex >stale-role.txt 2>&1 || stale_status=$?
        if [ "$stale_status" -ne 3 ]; then
            echo "an off-roster role should exit 3, got $stale_status" >&2
            exit 1
        fi
        grep -F "is not a live role" stale-role.txt >/dev/null
        # The human form is the default now, so the machine one has to be asked
        # for and the operator one has to still name the identity.
        AGENT_COMPOSE_BIN="$smoke_dir/agent-compose" \
            "$native_treehouse" --working-directory "$smoke_dir" \
            --aos-bin "$smoke_dir/aos" \
            --dry-run prod-director codex | grep -F "expression" >/dev/null
        missing_status=0
        "$native_treehouse" --working-directory "$smoke_dir" \
            --agent-compose-bin "$smoke_dir/definitely-not-here" \
            --dry-run prod-director codex >/dev/null 2>&1 || missing_status=$?
        if [ "$missing_status" -ne 4 ]; then
            echo "a missing dependency should exit 4, got $missing_status" >&2
            exit 1
        fi
        python3 - "$smoke_dir/launch.json" "$smoke_dir" "$native_treehouse" <<'PY'
import json
import pathlib
import sys

plan = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
assert plan["format"] == "aterm.launch.v1", plan["format"]
assert plan["working_directory"] == sys.argv[2]
assert plan["executable"] == "kitty"
assert plan["identity"]["role"] == "prod-director"
assert plan["identity"]["seat"] == "codex"
# The stub AOS reports no shadow, so the window runs Agent Compose directly.
assert plan["shadowed"] is False
assert plan["child"][-4:] == ["launch", "prod-director", "codex", "--resume"], plan["child"]
# The terminal runs the session stage, which keeps a failing launch on screen.
# kitty takes the program as trailing arguments, so the stage is the tail.
stage = plan["arguments"].index(sys.argv[3])
assert plan["arguments"][stage + 1] == "_session"
# The brand has to survive into the terminal's own flags, and so does the
# window size a session opens at.
joined = " ".join(plan["arguments"])
for key in ("background=", "cursor=", "selection_background=", "selection_foreground=",
            "font_size=", "--start-as"):
    assert key in joined, (key, plan["arguments"])
PY
    )
fi

echo "verified aos, aoscompose, aosguard, and treehouse release $version"
