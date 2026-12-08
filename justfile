# Per-repo task manifest. Run `just` (or `just --list`) to see every verb.
#
# Recipes take trailing arguments directly, e.g. `just aos-role-question cloud eng-platform`,
# where the retired form routed through `ward exec <verb> -- args`.
#
# One line of comment per recipe on purpose: just reads only the LAST comment
# line above a recipe, so a wrapped description silently truncates to its tail.
#
# `ward exec` is retired, and so is the `.ward/ward.yaml` that outlived it.

set positional-arguments

# pnpm from PATH, else through corepack, which the dev-base image's Node ships.
pnpm := if `command -v pnpm || true` != "" { "pnpm" } else { "corepack pnpm" }

# Default target: list every available recipe.
default:
    @just --list --unsorted

# Canonical short agent-id generator over the dictatable alphabet (lowercase 2-letter+2-digit, e.g. `ab85`). Bare invocation prints a fresh `secrets`-backed id (`-n 5` for more); `--seed <s>` prints the deterministic contract id for a seed, `--org <org>` prints the short container token, `--emit-vectors` regenerates agent_id_vectors.json. The cross-repo naming primitive ward and umbra's Go port build against. See docs/build-output-is-not-content.md.
agent-id *ARGS:
    @uv run python -m agentic_os.agent_id "$@"

# Inventory AGENTS-family sources across the committed substrate and an infrastructure-supplied managed-repo manifest. Emits stable Markdown or JSON with repository provenance, paragraph hashes, clipping candidates, and active role/harness cascades without copying doctrine text. See docs/agents-context-inventory.md.
agents-context-inventory *ARGS:
    @uv run python -m agentic_os.agents_context_inventory "$@"

# Parse the shared kitty configuration with the installed kitty and fail on any warning it prints. Headless: `kitty --config` would open a window and never return.
kitty-config-check:
    @out="$(kitty +runpy 'from kitty.config import load_config; load_config("kitty/kitty.conf")' 2>&1)"; [ -z "$out" ] || { printf '%s\n' "$out"; exit 1; }

# Compile the standalone Go `aos` container launcher.
aos-build *ARGS:
    @go build -C aos-cli ./... "$@"

# Remove the local standalone Go `aos` build artifact.
aos-clean *ARGS:
    @go clean -C aos-cli "$@"

# Launch the full local image through `aos`, compose the platform Codex HOME, verify its container-boundary defaults, hydrate substrate, and print the in-container Codex version.
aos-container-smoke *ARGS:
    @go run -C aos-cli . --role eng-platform --layout codex --image agentic-os:aos-local acompose -- sh testdata/codex-smoke.sh "$@"

# Launch the full local image as the frontend Codex variant and verify its projected AGENTS.md briefing, selected composed skill, entry-point promotion, and role isolation.
aos-frontend-smoke *ARGS:
    @./aos-cli/aos --role frontend-eng --layout codex --image agentic-os:aos-local --auth=false --no-substrate acompose -- sh scripts/aos-frontend-smoke.sh "$@"

# Render the default standalone composed-container launch without starting Docker.
aos-dry-run *ARGS:
    @./aos-cli/aos --role eng-platform --dry-run acompose -- codex --version "$@"

# Format the standalone Go `aos` launcher.
aos-fmt *ARGS:
    @gofmt -w aos-cli "$@"

# Build the five local language images and fan them into agentic-os:aos-local for standalone `aos` smoke testing.
aos-image-build *ARGS:
    @env TAG=aos-local docker buildx bake --progress=plain --file docker/dev-base/docker-bake.hcl "$@"

# Install the standalone Go `aos` launcher into GOBIN.
aos-install *ARGS:
    @go install -C aos-cli . "$@"

# Run Go static analysis for the standalone `aos` launcher.
aos-lint *ARGS:
    @go vet -C aos-cli ./... "$@"

# Cross-compile version-stamped `aos` release binaries and checksums from the owning target manifest.
aos-release-build *ARGS:
    @sh scripts/aos-release-build.sh "$@"

# Verify `aos` release checksums, package metadata, and the native version-stamped binary.
aos-release-check *ARGS:
    @sh scripts/check-aos-release.sh "$@"

# Render the `aos` Homebrew formula and Scoop manifest from release binaries.
aos-release-package *ARGS:
    @sh scripts/render-aos-packaging.sh "$@"

# Ask one composed role a real question through cloud Codex or Goose with a local model, enforce a bounded run, and require the response to confirm its loaded role. Usage: `just aos-role-question cloud|local ROLE [MODEL]`.
aos-role-question *ARGS:
    @sh scripts/aos-role-question.sh "$@"

# Launch the selected agent in one standalone AOS container with composed context and the aosguard skill, then print the agent version.
aos-standalone-composition-smoke *ARGS:
    @./aos-cli/aos --agent codex --role eng-platform --image agentic-os:aos-local --auth=false -- --version "$@"

# Check per-role model profiles against the live provider model list (needs the operational-only ANTHROPIC_MODELS_API_KEY, or pass --offline).
aos-models-check *ARGS:
    @go run -C aos-cli . models check "$@"

# Run the standalone Go `aos` launcher test suite.
aos-test *ARGS:
    @go test -C aos-cli -timeout 30m ./... "$@"

# Reconcile the standalone Go `aos` launcher's module dependencies.
aos-tidy *ARGS:
    @go mod tidy -C aos-cli "$@"

# Materialize the standalone aosguard operator CLI and native generated skill from the independent .umbra snapshot.
aosguard-build *ARGS:
    @umbra --project-root .umbra/guardfiles --skills-out dist/skills build --out dist/aosguard "$@"
    @uv run python -m agentic_os.generators.generate_aosguard_skills --skills-root dist/skills

# Install the git, rm, find and mv guard stubs into a shim directory (an arbitrary path, never the live one unless rolling out by hand). See the tooling-aosguard skill's git-shim and fs-shims references.
fs-shims-install DEST:
    @sh scripts/fs-shims/install.sh "{{DEST}}"

# Install the disk-pressure guard and its launchd job into the current user's home; pass --load to bootstrap it. See docs/install.md#disk-pressure-guard.
disk-guard-install *ARGS:
    @sh scripts/disk-guard/install.sh "$HOME/.local/bin" "$HOME/Library/LaunchAgents" "$HOME/Library/Logs/disk-guard.log" "$@"

# Negative controls: every never and withhold in the .umbra root must refuse by its own text and be load-bearing (umbra docs/negative-controls.md).
guard-controls *ARGS:
    @umbra --project-root .umbra/guardfiles controls "$@"

# Refresh aosguard's vendored API snapshot and frozen umbra dependency graph with the packaged umbra driver. Pass umbra lock flags as trailing arguments.
aosguard-lock *ARGS:
    @sh scripts/aosguard-lock.sh "$@"

# Format the native AOSguard release wrapper.
aosguard-release-fmt *ARGS:
    @gofmt -w aosguard-release "$@"

# Materialize and run aosguard from the independent .umbra snapshot, passing arguments through.
aosguard-run *ARGS:
    @umbra --project-root .umbra/guardfiles run -- "$@"

# Launch one composed agent session in its own branded kitty window. Bare invocation picks a role; pass role and seat positionally, and harness arguments after `--`. `--list` prints the live roster, `--dry-run` inspects without opening a window. See docs/aterm.md.
aterm *ARGS:
    @go run -C aterm . "$@"

# Write one macOS .app launcher per live role into ~/Desktop, so a role opens from Spotlight or the Dock. `--dry-run` prints the bundles and their launcher scripts without writing. `--check` reports drift against disk and exits 7 when a bundle differs. Pass `--icon <file.icns>` to give every bundle the same icon. See docs/aterm.md.
aterm-bundles *ARGS:
    @go run -C aterm . bundles "$@"

# Compile the branded session launcher.
aterm-build *ARGS:
    @go build -C aterm ./... "$@"

# Format the branded session launcher.
aterm-fmt *ARGS:
    @gofmt -w aterm "$@"

# Run Go static analysis for the branded session launcher.
aterm-lint *ARGS:
    @go vet -C aterm ./... "$@"

# Split the current aterm session's kitty window beside a command, or put it back. `pane on -- <cmd>` splits and moves the role creature clear, `pane off` restores it and closes the pane. Needs a kitty with remote control listening. See docs/aterm-pane.md.
aterm-pane *ARGS:
    @go run -C aterm . pane "$@"

# Walk the live Agent Compose roster and assert aterm still fits it: every launchable seat resolves, every unlaunchable one refuses, no shipped overlay field is discarded, and every timbre has a sample. Fails rather than skips when agent-compose is missing. See docs/aterm.md.
aterm-contract *ARGS:
    @ATERM_LIVE_ROSTER=1 go test -C aterm -run TestLive -v . "$@"

# Run the branded session launcher tests.
aterm-test *ARGS:
    @go test -C aterm ./... "$@"

# Wait until no seat sits at a prompt or has a Kai draft, naming each blocker with its age, before an aterm daemon restart. Exits 0 when clear, 1 on timeout. See docs/aterm-daemon.md.
aterm-restart-guard *ARGS:
    @python3 scripts/aterm_restart_guard.py "$@"

# Reconcile the branded session launcher's Go module metadata.
aterm-tidy *ARGS:
    @go mod tidy -C aterm "$@"

# Install the aterm web client's dependencies from its frozen pnpm-lock.yaml. See aterm-client/README.md.
aterm-client-install *ARGS:
    @cd aterm-client && {{pnpm}} install --frozen-lockfile "$@"

# Add a dependency to the aterm web client, updating its pnpm-lock.yaml. Pass -D for a dev dependency.
aterm-client-add *ARGS:
    @cd aterm-client && {{pnpm}} add "$@"

# Serve the aterm web client with hot reload on port 5173, against the mock host.
aterm-client-dev *ARGS:
    @cd aterm-client && {{pnpm}} run dev "$@"

# Type-check and lint every Svelte and TypeScript file of the aterm web client, failing on warnings.
aterm-client-check *ARGS:
    @cd aterm-client && {{pnpm}} run check "$@"

# Run the aterm web client's unit tests once.
aterm-client-test *ARGS:
    @cd aterm-client && {{pnpm}} run test "$@"

# Re-vendor the composer's emoji shortcodes from the pinned gemoji commit, checked by sha256. Only for a deliberate bump; the client never fetches them at runtime.
aterm-client-vendor-emoji:
    @uv run aterm-client/scripts/vendor_emoji.py

# Drive the real aterm client against the dev-only Mock host in a headless browser at 1280px and 320px, and assert what is on screen. Screenshots land in aterm-client/drive-*.png.
aterm-client-drive:
    @uv run aterm-client/scripts/drive.py

# Point the real aterm client at a mock daemon that breaks one hop per scenario, on real sockets, and check the connection check names that hop. Screenshots land in aterm-client/drive-hops/.
aterm-client-drive-hops:
    @uv run aterm-client/scripts/hops_drive.py

# Run Kai's Treehouse journeys through the built client and a throwaway real daemon on a bad link: loss, latency, outages and a network switch, at desktop and Android widths. Pass `--conditions clean,loss-5` or `--viewports android` to narrow it. Results land in aterm-client/badnet-out/. See the aterm-client skill's bad-network reference.
aterm-client-badnet *ARGS:
    @just aterm-client-build
    @uv run aterm-client/scripts/badnet_drive.py "$@"

# Read only: wait for a tailnet device (`--peer <its tailnet name>`) to reach this host's aterm daemon, then log its connections every second for 10 minutes, up to 3 times in 24 hours, into ~/Library/Logs/aterm-conn-watch.log. See the aterm-client skill's bad-network reference.
aterm-conn-watch *ARGS:
    @uv run scripts/aterm_conn_watch.py "$@"

# Build the aterm web client's production bundle into aterm-client/dist/. An app build (VITE_ATERM_APP set) gets the accounts, broker and pages addresses unless it sets them, empty to opt out.
aterm-client-build *ARGS:
    @cd aterm-client && if [ -n "${VITE_ATERM_APP:-}" ]; then export VITE_TREEHOUSE_ACCOUNTS_URL="${VITE_TREEHOUSE_ACCOUNTS_URL-https://accounts.coilyco.ai}" VITE_TREEHOUSE_BROKER_URL="${VITE_TREEHOUSE_BROKER_URL-https://broker.coilyco.ai}" VITE_TREEHOUSE_PAGES_URL="${VITE_TREEHOUSE_PAGES_URL-https://pages.coilyco.ai}"; fi && {{pnpm}} run build "$@"

# The aterm web client's CI gate: check, test, and build, in that order.
aterm-client-gate:
    @just aterm-client-check
    @just aterm-client-test
    @just aterm-client-build

# The aterm client test bed: build the client, its build stamp pinned to `testbed`, then drive every journey at desktop and phone sizes against a mock daemon. Writes baselines on a first run, diffs on later ones. Pass Playwright args, e.g. `--project=iphone`. See the aterm-client skill's testbed reference.
aterm-client-testbed *ARGS:
    @just aterm-client-install
    @cd aterm-client && {{pnpm}} exec playwright install chromium webkit
    @ATERM_BUILD=testbed ATERM_BUILD_TIME=2026-01-01T00:00:00Z just aterm-client-build
    @ATERM_BUILD=testbed ATERM_BUILD_TIME=2026-01-01T00:00:00Z just aterm-client-build-testbed-treehouse
    @cd aterm-client && {{pnpm}} run testbed "$@"

# The iPhone lane (COI-3897): every journey on Playwright WebKit with the iPhone 15 profile, the closest stand-in for Mobile Safari until the Simulator lane lands. Pass Playwright args to narrow it.
aterm-client-testbed-ios *ARGS:
    @just aterm-client-install
    @cd aterm-client && {{pnpm}} exec playwright install webkit
    @ATERM_BUILD=testbed ATERM_BUILD_TIME=2026-01-01T00:00:00Z just aterm-client-build
    @ATERM_BUILD=testbed ATERM_BUILD_TIME=2026-01-01T00:00:00Z just aterm-client-build-testbed-treehouse
    @echo "iPhone lane: Playwright WebKit, iPhone 15 profile. Not Mobile Safari: see the aterm-client skill's ios-lane reference."
    @cd aterm-client && {{pnpm}} exec playwright test --project iphone --project iphone-landscape "$@"

# A second test bed build that names Treehouse accounts, a broker and a pages API at addresses that never resolve, so a journey answers them itself (COI-3752, COI-3897). Lands in aterm-client/dist-treehouse/.
aterm-client-build-testbed-treehouse:
    @cd aterm-client && VITE_TREEHOUSE_ACCOUNTS_URL=https://accounts.testbed.invalid VITE_TREEHOUSE_BROKER_URL=https://broker.testbed.invalid VITE_TREEHOUSE_PAGES_URL=https://pages.testbed.invalid VITE_TREEHOUSE_SIGNIN=hop {{pnpm}} run build --outDir dist-treehouse --emptyOutDir

# Install the test bed's browsers with the OS libraries they need, on a CI runner. Needs apt, so not for a Mac.
aterm-client-testbed-deps:
    @cd aterm-client && {{pnpm}} exec playwright install --with-deps chromium webkit

# Re-run only the journeys the last test bed run failed, accepting what they show as the new baselines. Needs a built client and the last run's results (COI-4175), so CI uses it right after a red compare.
aterm-client-testbed-rerun *ARGS:
    @cd aterm-client && {{pnpm}} run testbed --last-failed --update-snapshots "$@"

# CI half of the baseline proposal (COI-4175): copy the Linux baselines that differ from the checkout into aterm-client/testbed/out/proposed and list them in the job summary.
aterm-client-baselines-collect:
    @uv run aterm-client/scripts/baselines.py collect

# Lay the Linux baselines a pull request run proposed over this branch, ready to commit (COI-4175). Needs gh. Pass `--run <id>` for a dispatched update run, `--any-head` for an older commit's run.
aterm-client-baselines-pull *ARGS:
    @uv run aterm-client/scripts/baselines.py pull "$@"

# Accept what the aterm client test bed shows now as the new baselines. Review `git diff --stat aterm-client/testbed/baselines` first.
aterm-client-testbed-update *ARGS:
    @ATERM_BUILD=testbed ATERM_BUILD_TIME=2026-01-01T00:00:00Z just aterm-client-build
    @ATERM_BUILD=testbed ATERM_BUILD_TIME=2026-01-01T00:00:00Z just aterm-client-build-testbed-treehouse
    @cd aterm-client && {{pnpm}} run testbed --update-snapshots "$@"

# Open the last test bed run's report, with each failing step's baseline, new screenshot and diff.
aterm-client-testbed-report:
    @cd aterm-client && {{pnpm}} exec playwright show-report testbed/out/report

# The visual review pass (COI-4128): build the client at REF (a release tag, default the newest aos-v*), shoot every state at 390, 820 and 1440 wide on the mock daemon, and build the gallery page in aterm-client/testbed/review/out/gallery/. Not the gate. See the aterm-client skill's review-pass reference.
aterm-client-review REF="" *ARGS:
    @just aterm-client-install
    @cd aterm-client && {{pnpm}} exec playwright install chromium
    @uv run aterm-client/scripts/review_build.py "{{REF}}"
    @cd aterm-client && rm -rf testbed/review/out/gallery && ATERM_TESTBED_DIST="$PWD/testbed/review/out/dist" {{pnpm}} exec playwright test -c testbed/review/playwright.config.ts {{ARGS}} || true
    @uv run aterm-client/scripts/review_gallery.py --version "$(cat aterm-client/testbed/review/out/dist/REVIEW_REF)" --commit "$(cat aterm-client/testbed/review/out/dist/REVIEW_COMMIT)"

# Measure the aterm client at growing seat counts, e.g. `just aterm-client-scale 25,100,200`. SCALE_RUNS repeats each, SCALE_LIVE=<daemon page> reads a real daemon. Not the gate.
aterm-client-scale COUNTS="25,100":
    @just aterm-client-build
    @cd aterm-client && SCALE_COUNTS={{COUNTS}} {{pnpm}} exec playwright test -c testbed/scale/playwright.config.ts

# Read only: the real client, built at DIST (an absolute aterm-client/dist path), through the live daemon's seats, with heap and long tasks per seat. Never types. Not the gate.
aterm-client-scale-live DIST:
    @cd aterm-client && SCALE_LIVE_DIST="{{DIST}}" {{pnpm}} exec playwright test -c testbed/scale/playwright.config.ts -g "through a client build"

# Serve the built client from the mock daemon on a port, to look at a journey's screen by hand.
aterm-client-testbed-serve *ARGS:
    @just aterm-client-build
    @cd aterm-client && {{pnpm}} run testbed:serve "$@"

# Build the aterm web client and copy it into aterm/clientdist/, where the next `go build` of aterm embeds it. A release does this before the Go build. See docs/aterm-daemon.md.
aterm-client-embed:
    @just aterm-client-install
    @just aterm-client-build
    @mkdir -p aterm/clientdist && find aterm/clientdist -mindepth 1 ! -name .gitkeep -delete && cp -R aterm-client/dist/. aterm/clientdist/ && echo "staged aterm-client/dist in aterm/clientdist"

# Build the aterm web client and sync it into ATERM_CLIENT_DIR, which a daemon serves instead of its embedded client (dev override, nothing reads it by default).
aterm-client-install-dir:
    @just aterm-client-build
    @dir="${ATERM_CLIENT_DIR:?set ATERM_CLIENT_DIR, the daemon serves its embedded client unless it is set}"; mkdir -p "$dir" && rsync -a --delete aterm-client/dist/ "$dir/" && echo "installed to $dir"

# Install the aterm Android app's Tauri CLI from its frozen pnpm-lock.yaml. See docs/aterm-android.md.
aterm-android-install *ARGS:
    @cd aterm-android && {{pnpm}} install --frozen-lockfile "$@"

# Run the pinned Tauri CLI inside the aterm Android project, for example `just aterm-android-tauri info`.
aterm-android-tauri *ARGS:
    @cd aterm-android && {{pnpm}} exec tauri "$@"

# Re-resolve aterm-android/src-tauri/Cargo.lock after a dependency pin changes, then commit it.
aterm-android-lock:
    @cd aterm-android/src-tauri && cargo generate-lockfile

# Run one Treehouse app plugin's Rust tests on this machine, for example `just aterm-android-plugin-test push`.
aterm-android-plugin-test NAME:
    @cd "aterm-android/plugins/tauri-plugin-{{NAME}}" && cargo test

# Install the JDK, Android SDK, NDK and Rust target the aterm APK build needs. Run as root, as the CI container does.
aterm-android-toolchain:
    @bash scripts/ci/aterm-android.sh toolchain

# Build the unsigned aterm APK at OUT for a major.minor.patch VERSION, with the client bundle built for the app.
aterm-android-build VERSION OUT:
    @bash scripts/ci/aterm-android.sh build "{{VERSION}}" "{{OUT}}"

# Sign the unsigned APK IN to OUT with ATERM_ANDROID_KEYSTORE_B64 and ATERM_ANDROID_KEYSTORE_PASSWORD, or a throwaway key when unset, then verify it.
aterm-android-sign IN OUT:
    @bash scripts/ci/aterm-android.sh sign "{{IN}}" "{{OUT}}"

# Drive the one Android emulator running the real Treehouse app: acquire, up, install, open, tap, tap-selector, keyboard, shot, devtools, release. See the aterm-client skill's android-emulator reference.
aterm-android-emulator *ARGS:
    @uv run scripts/aterm_android_emulator.py "$@"

# Spawn fixture seats (up), list them (status) or close them (down) on a TEST aterm daemon named by ATERM_DAEMON_SOCKET. Refuses the default socket.
aterm-fixture-seats *ARGS:
    @uv run scripts/aterm_fixture_seats.py "$@"

# Regenerate the Treehouse icons (Android launcher, Tauri source, web client) from the website's mark-exports/treehouse directory TREEHOUSE_DIR.
aterm-android-icons TREEHOUSE_DIR:
    @bash scripts/aterm-android-icons.sh "{{TREEHOUSE_DIR}}"

# Run the windowed Treehouse app's Rust tests on a Mac. See .agents/skills/tooling-aterm-client/references/desktop.md.
treehouse-mac-test:
    @bash scripts/treehouse-mac.sh test

# Build the windowed Treehouse app for this Mac from the same client the Android app ships.
treehouse-mac-build:
    @bash scripts/treehouse-mac.sh build

# Fail when the built Treehouse.app, or the bundle given, holds a Mach-O with an Intel slice and no arm64 slice, or an LSRequiresCarbon key.
treehouse-mac-arch *BUNDLE:
    @bash scripts/treehouse-mac.sh arch "$@"

# Copy the built Treehouse.app into ~/Applications. Quit a running copy first.
treehouse-mac-install:
    @bash scripts/treehouse-mac.sh install

# Copy the built Treehouse.app to the staging path the update verb swaps in from.
treehouse-mac-stage:
    @bash scripts/treehouse-mac.sh stage

# Swap the staged Treehouse.app in, quitting an open one only after 10 idle minutes. Exit 75 means later.
treehouse-mac-update:
    @bash scripts/treehouse-mac.sh update

# Build and stage the Treehouse app when its source or release tag moved on TREEHOUSE_REPO's origin/main.
treehouse-mac-refresh:
    @bash scripts/treehouse-mac.sh refresh

# Import the app's stable signing identity from SSM into its own keychain, once. Needs AWS access.
treehouse-mac-sign-setup:
    @bash scripts/treehouse-mac.sh sign-setup

# Show, set (on) or undo (off) Treehouse as this Mac's login item, replacing Portfolio Director so there is one.
treehouse-mac-login ACTION="status":
    @bash scripts/treehouse-mac.sh login "{{ACTION}}"

# Build the aterm web client for a hosted deployment: ATERM_CLIENT_BASE sets the base path, hosts are added per device and none are baked in.
aterm-client-build-hosted:
    @cd aterm-client && ATERM_CLIENT_BASE="${ATERM_CLIENT_BASE:?set ATERM_CLIENT_BASE to the base path of the deployment, e.g. /aterm/}" VITE_ATERM_HOSTED=1 {{pnpm}} run build

# Refresh the aterm web client's creature art from this repo's aterm icons (macOS: iconutil and ImageMagick).
aterm-client-sync-creatures:
    @bash aterm-client/scripts/sync-creatures.sh

# Roll out the canonical pre-commit hook block to every consumer repo under ~/projects/<org>/* (all org dirs). Idempotent.
apply-agentic-os-hooks *ARGS:
    @uv run python scripts/apply-agentic-os-hooks.py "$@"

# Inject or refresh the managed workspace-pointer block in each managed repo's AGENTS.md. Org-aware, idempotent. --dry-run to preview.
apply-agents-pointer *ARGS:
    @uv run python scripts/apply-agents-pointer.py "$@"

# Inject or refresh the managed git-workflow block in each repo's AGENTS.md from its declared lane and `[tool.agentic-os.git-workflow] body`. Idempotent. --repo <name> for one, --dry-run to preview.
apply-git-workflow *ARGS:
    @uv run python scripts/apply-git-workflow.py "$@"

# Converge public-safe Claude Code preferences without clobbering local settings.
apply-base-claude-settings *ARGS:
    @python3 scripts/apply-base-claude-settings.py "$@"

# Repoint this host's shell entry symlinks (~/.zshrc, ~/.bashrc, gpg-ssm) and the git settings naming them (gpg.program) at the canonical agentic-os files. Idempotent; pass -- --check to fail on drift. Refuses to run from a native-session checkout.
apply-shell-links *ARGS:
    @uv run python scripts/apply-shell-links.py "$@"

# Audit every repo under ~/projects/<org>/* for presence of the canonical agentic-os hook block.
audit-pre-commit-coverage *ARGS:
    @uv run python scripts/audit-pre-commit-coverage.py "$@"

# Lint ~/.aws/config (or $AWS_CONFIG_FILE) for the [profile default] trap the AWS SDK silently ignores, which surfaces later as a cryptic NoRegion from SSM/S3. No-op when the file is absent. A machine-env check, not repo content, so it is ward-fenced rather than a commit-path hook.
aws-config *ARGS:
    @uv run python -m agentic_os.pre_commit.check_aws_config "$@"

# Report installed harness load points or capture one harness-neutral role bundle with `--role ROLE --snapshot FILE`; add repeatable `--additional-provider ID=PATH` inputs or `--compare FILE` for a deterministic component delta. `--immediate REPO` / `--peripheral REPO` walk working-dir/reference clones as reachable tiers. On-demand by design, not a pre-commit hook. See docs/context-budget.md.
context-budget *ARGS:
    @uv run python -m agentic_os.pre_commit.check_context_budget "$@"

# Build the parallel Ubuntu language payloads and full fan-in locally, loading agentic-os:dev-base-local. Language outputs remain cache-only build artifacts.
dev-base-build *ARGS:
    @env TAG=dev-base-local docker buildx bake --progress=plain --file docker/dev-base/docker-bake.hcl "$@"

# Run Docker buildx static checks against every language payload and the full fan-in image without building or publishing layers.
dev-base-check *ARGS:
    @bash scripts/dev-base-check.sh "$@"

# Render the managed AGENTS.md workspace-pointer block for an org (--org) or the cwd repo. Single source of truth for the block shape.
gen-agents-pointer *ARGS:
    @uv run python -m agentic_os.generators.generate_agents_pointer "$@"

# Regenerate docs/catalog-caps-reference.md from the code-comments / documentation-layout validator constants. Run after changing a cap constant; check-caps-reference-drift fails on staleness. Docs and skills point at this render instead of restating a number.
gen-caps-reference *ARGS:
    @uv run python -m agentic_os.generators.generate_caps_reference "$@"

# Generate a repo-<name> pointer skill from repository metadata. Pipe `gh repo view coilyco/<name> --json description,repositoryTopics` into it with `<name> --from-json -`, or pass --description/--topic. See docs/features-agents.md.
gen-repo-pointer-skill *ARGS:
    @uv run python -m agentic_os.generators.generate_repo_pointer_skill "$@"

# Regenerate agentic_os/seed_skills_data.py from seed: frontmatter on the composed coding-<lang> sources. Run after editing a seed block; check-seed-skills-drift fails on staleness. See docs/skill-discipline-authoring.md.
gen-seed-skills *ARGS:
    @uv run python -m agentic_os.generators.generate_seed_skills "$@"

# Run all pre-commit hooks against all files in the current repo.
pre-commit-all *ARGS:
    @pre-commit run --all-files "$@"

# Bump every third-party hook repo in .pre-commit-config.yaml to its latest tagged rev. Local hooks are unaffected (no rev).
pre-commit-autoupdate *ARGS:
    @pre-commit autoupdate "$@"

# Run only the code-comments hook across all files. Check comment-cap discipline at author time instead of waiting for the full commit gate.
pre-commit-code-comments *ARGS:
    @pre-commit run code-comments --all-files "$@"

# Run only the documentation-layout hook across all files. Check doc placement/size at author time instead of waiting for the full commit gate.
pre-commit-documentation-layout *ARGS:
    @pre-commit run documentation-layout --all-files "$@"

# Run only the issue-reference-guard hook across all files. Check issue-reference cleanup at author time instead of waiting for the full commit gate.
pre-commit-issue-reference-guard *ARGS:
    @pre-commit run issue-reference-guard --all-files --hook-stage manual "$@"

# Run only the ruff-check hook across all files. Check-only (no --fix).
pre-commit-ruff *ARGS:
    @pre-commit run ruff-check --all-files "$@"

# Run only the shellcheck hook across all shell files. Check-only.
pre-commit-shellcheck *ARGS:
    @pre-commit run shellcheck --all-files "$@"

# Run only the shellcheck hook against paths passed as trailing arguments, for focused validation when unrelated platform-specific files block the all-files hook.
pre-commit-shellcheck-files *ARGS:
    @pre-commit run shellcheck --files "$@"

# Resolve guard, umbra, or AOS to the immutable generated tag at its production release branch, exiting non-zero when none is there.
prod-install-ref *ARGS:
    @python3 -m agentic_os.prod_install_ref "$@"

# Hand-cut an aos-precommit release: bump pyproject + FALLBACK_REV floor, create a signed aos-precommit-v* tag, and push. --bump major|minor|patch to override; --dry-run to preview.
release *ARGS:
    @uv run python scripts/release.py "$@"

# Run the exact repository CI gate, bootstrapping the pinned umbra release before pytest and the full pre-commit suite.
repo-test-gate *ARGS:
    @bash scripts/ci/repo-test-gate.sh "$@"

# Validate SSM parameter paths against the /<org>/<repo>/<tier>/<tail> schema. `just ssm-path /coilysiren/backend/write/ts-authkey [more...]`, or `--stdin` for one path per line. A CLI validator (paths arrive as args, not repo files), so it is ward-fenced rather than a commit-path hook. See docs/aos-cli.md.
ssm-path *ARGS:
    @uv run python -m agentic_os.pre_commit.check_ssm_path "$@"

# Read-only sweep: run the documentation-layout check across every workspace git repo and report passing/failing/disabled plus per-repo violation detail.
sweep-documentation-layout *ARGS:
    @uv run python scripts/sweep-documentation-layout.py "$@"

# Run the full pre-commit hook set (pre-commit run --all-files) across every workspace git repo and report per-repo Passed/Failed plus failing hook ids. Reverts autofix mutations so trees stay clean.
sweep-precommit *ARGS:
    @uv run python scripts/sweep-precommit.py "$@"

# Sync GitHub Actions secrets from their SSM sources of truth: the coilyco-ops App id and key, the Sentry fleet DSN on every workflow repo, a few per-repo keys, and the org-level coilyco-read pair. Values flow SSM -> `gh secret set` in-process, never disk or argv. `--dry-run` previews the plan, `--check` lists the secret names GitHub holds, `--repo` and `--secret` narrow it. See docs/aos-cli.md.
sync-actions-secrets *ARGS:
    @uv run python scripts/sync-actions-secrets.py "$@"

# Run the agentic_os Python test suite (pytest).
test *ARGS:
    @uv run pytest "$@"

# On Windows, update every installed app from the Flight Deck Scoop bucket. Ward self-updates through its audited path; pass -- -WhatIf to preview.
update-flight-deck-scoop *ARGS:
    @pwsh -NoProfile -File scripts/update-flight-deck-scoop.ps1 "$@"
