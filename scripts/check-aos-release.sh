#!/bin/sh
# Verify checksums, package metadata, and the native release binaries.
set -eu

repo_root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
dist=${AOS_RELEASE_DIST:-"$repo_root/dist"}
version=${AOS_RELEASE_VERSION:?AOS_RELEASE_VERSION is required}
bare=${version#aos-v}

# A failing check names itself, so a red release says which check broke
# instead of exiting 1 with the checksum lines as the last thing printed.
fail() {
    echo "check-aos-release: $*" >&2
    exit 1
}
must() {
    what=$1
    shift
    "$@" || fail "$what"
}
# need_match <what> <grep args>: reads stdin or a file and names itself on no match.
need_match() {
    what=$1
    shift
    grep -q "$@" || fail "$what"
}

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

# One family per released binary, counted from the owning
# target lists. aterm has its own, so it is counted apart. See docs/aos-cli.md.
count_targets() {
    awk '!/^[[:space:]]*(#|$)/ { count++ } END { print count+0 }' "$1"
}
release_families="aos aoscompose aosguard"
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
if grep -qE '(aterm|treehouse)-windows-amd64.exe' "$dist/aos.json" 2>/dev/null; then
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
    must "$app_archive does not unpack" tar -xzf "$app_archive" -C "$app_dir"
    app="$app_dir/Treehouse.app"
    must "$app_archive carries no executable Contents/MacOS/treehouse" test -x "$app/Contents/MacOS/treehouse"
    grep -F "<string>$app_identifier</string>" "$app/Contents/Info.plist" >/dev/null || {
        echo "$app_archive does not carry the bundle identifier $app_identifier" >&2
        exit 1
    }
    # macOS ends a process that opens the camera under a bundle with no usage string.
    camera_line=$(grep -F '<key>NSCameraUsageDescription</key>' "$app/Contents/Info.plist" || true)
    if [ -z "$camera_line" ]; then
        echo "$app_archive carries no NSCameraUsageDescription in Contents/Info.plist" >&2
        exit 1
    fi
    echo "$app_archive Info.plist:${camera_line}"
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

# The bundle tarballs are retired (COI-1977): one binary per asset is the whole surface.
if ls "$dist"/aos-bundle-* >/dev/null 2>&1; then
    echo "aos-bundle assets are retired but the build produced some" >&2
    exit 1
fi

must "aos.json is not valid JSON" python3 -m json.tool "$dist/aos.json" >/dev/null
if command -v ruby >/dev/null 2>&1; then
    must "aos.rb is not valid Ruby" ruby -c "$dist/aos.rb" >/dev/null
fi
need_match "aos.rb does not carry version ${bare}" -F "version \"${bare}\"" "$dist/aos.rb"
need_match "aos.json does not carry version ${bare}" -F "\"version\": \"${bare}\"" "$dist/aos.json"
need_match "aos.rb does not name aoscompose" -F '"aoscompose"' "$dist/aos.rb"
need_match "aos.json does not name aoscompose" -F '"aoscompose"' "$dist/aos.json"
need_match "aos.rb does not name aoscomposed" -F "aoscomposed" "$dist/aos.rb"
need_match "aos.json does not name aoscomposed" -F "aoscomposed" "$dist/aos.json"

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
    actual=$("$native_aos" version) || fail "$native_aos version failed"
    if [ "$actual" != "$version" ]; then
        echo "native binary reports $actual, expected $version" >&2
        exit 1
    fi
    actual=$("$native_aoscompose" version) || fail "$native_aoscompose version failed"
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
        --version) || fail "$native_aos --dry-run failed"
    printf '%s\n' "$aos_plan" | need_match "aos_plan lacks --composed" -F -- "--composed"
    printf '%s\n' "$aos_plan" | need_match "aos_plan lacks --guarded" -F -- "--guarded"
    aoscompose_plan=$("$native_aoscompose" \
        --agent codex \
        --role eng-platform \
        --image agentic-os:test \
        --auth=false \
        --dry-run \
        -- \
        --version) || fail "$native_aoscompose --dry-run failed"
    printf '%s\n' "$aoscompose_plan" | need_match "aoscompose_plan lacks --composed" -F -- "--composed"
    printf '%s\n' "$aoscompose_plan" | need_match "aoscompose_plan lacks --guarded" -F -- "--guarded"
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
            eng-platform) || fail "aoscompose --dry-run eng-platform failed"
        printf '%s\n' "$aoscompose_default_plan" | need_match "aoscompose_default_plan lacks --role eng-platform" -F -- "--role eng-platform"
        printf '%s\n' "$aoscompose_default_plan" | need_match "aoscompose_default_plan lacks --layout $platform_agent" -F -- "--layout $platform_agent"
        printf '%s\n' "$aoscompose_default_plan" | need_match "aoscompose_default_plan lacks -- $platform_agent" -F -- "-- $platform_agent"
        aoscompose_director_plan=$("$native_aoscompose" \
            --image agentic-os:test \
            --auth=false \
            --dry-run \
            prod-director) || fail "aoscompose --dry-run prod-director failed"
        printf '%s\n' "$aoscompose_director_plan" | need_match "aoscompose_director_plan lacks --role prod-director" -F -- "--role prod-director"
        printf '%s\n' "$aoscompose_director_plan" | need_match "aoscompose_director_plan lacks --layout $director_agent" -F -- "--layout $director_agent"
        printf '%s\n' "$aoscompose_director_plan" | need_match "aoscompose_director_plan lacks -- $director_agent" -F -- "-- $director_agent"
        must "aosguard --help failed" "$native_aosguard" --help >/dev/null
        "$native_aosguard" --version |
            need_match "aosguard --version is not 'aosguard version $version'" -Fx "aosguard version $version"
        must "aosguard ops aws --help failed" "$native_aosguard" ops aws --help >/dev/null
        must "treectl --help failed" "$native_treehouse" --help >/dev/null
        # treectl is the command, and its own version line says so (COI-3338).
        "$native_treehouse" --version |
            need_match "treehouse binary --version is not 'treectl version $version'" -Fx "treectl version $version"
        # The old name still runs, and says it is the old name.
        ln -s "$native_treehouse" "$smoke_dir/aterm"
        "$smoke_dir/aterm" --version 2>alias-note.txt |
            need_match "the aterm alias --version is not 'treectl version $version'" -Fx "treectl version $version"
        need_match "the aterm alias printed no 'old name of treectl' note" -F "old name of \`treectl\`" alias-note.txt

        cp "$repo_root/aterm/testdata/agent-compose" .
        cp "$repo_root/aterm/testdata/aos" .
        cp "$repo_root/aterm/testdata/roster.json" .
        cp "$repo_root/aterm/testdata/prod-director-claude-overlay.json" .
        chmod 0755 agent-compose aos
        # The roster is a live read, so a released aterm that cannot parse it
        # refuses every launch. Listing it exercises that path without a window.
        AGENT_COMPOSE_BIN="$smoke_dir/agent-compose" \
            "$native_treehouse" --list |
            need_match "treectl --list does not show prod-director" -F "prod-director"
        "$native_treehouse" \
            --expression acting \
            --task-title agentic-os-release-smoke \
            --working-directory "$smoke_dir" \
            --agent-compose-bin "$smoke_dir/agent-compose" \
            --aos-bin "$smoke_dir/aos" \
            --dry-run --json \
            prod-director claude -- --resume > launch.json ||
            fail "treectl --dry-run --json prod-director claude failed"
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
        need_match "the off-roster refusal does not say 'is not a live role'" -F "is not a live role" stale-role.txt
        # The human form is the default now, so the machine one has to be asked
        # for and the operator one has to still name the identity.
        AGENT_COMPOSE_BIN="$smoke_dir/agent-compose" \
            "$native_treehouse" --working-directory "$smoke_dir" \
            --aos-bin "$smoke_dir/aos" \
            --dry-run prod-director claude |
            need_match "the human launch plan does not name the expression" -F "expression"
        missing_status=0
        "$native_treehouse" --working-directory "$smoke_dir" \
            --agent-compose-bin "$smoke_dir/definitely-not-here" \
            --dry-run prod-director claude >/dev/null 2>&1 || missing_status=$?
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
assert plan["identity"]["seat"] == "claude"
# The stub AOS reports no shadow, so the window runs Agent Compose directly.
assert plan["shadowed"] is False
# Claude seats carry a --name between the seat and the forwarded arguments.
assert plan["child"][1:4] == ["launch", "prod-director", "claude"], plan["child"]
assert plan["child"][-1] == "--resume", plan["child"]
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
