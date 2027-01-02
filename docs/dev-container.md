# Dev container and hosted CI

The custom [dev-base image](dev-base-image.md) is being retired for two standard
environments. Kai decided this on 2026-10-25 (COI-2953): dev-base was viable only
while one machine built the image and ran the jobs that used it. Builds now move
to GitHub-hosted runners, so a multi-gigabyte image pulled by every job is the
cost to remove. Both picks below came from Jev, and the reasoning is the author's.

## CI: GitHub-hosted runner, no container image

Jobs run on plain `ubuntu-24.04`. Language versions come from each repo's own
version files through the standard setup actions, and
[`actions/setup-ci`](../actions/setup-ci/action.yml) installs what the runner
image lacks. The live example is [`.github/workflows/ci.yml`](../.github/workflows/ci.yml).

- **Runner already ships** - Go, Node, Python, Rust with rustup, .NET, Docker,
  kubectl, Helm 3, AWS CLI, GitHub CLI, git-lfs, yq and jq.
- **setup-ci adds** - `just`, `uv`, `pre-commit`, `golangci-lint`, `kdlfmt`,
  `yq` and `umbra`, each pinned with a SHA-256 value. Pick a subset with
  the `tools` input. The default is `just uv pre-commit`.
- **agent-compose** - the treehouse roster guard reads it. `scripts/ci/install-agent-compose.sh`
  installs a pinned release and its roster from the directory the public fetch-release action
  filled from the private treehouse-servers release, checked against
  [the pin](../.devcontainer/features/agentic-os-agent/agent-compose.pin).
- **Per-language setup stays in the workflow** - `actions/setup-go` with
  `go-version-file`, `actions/setup-node` with `node-version-file`, and so on.
  The repo owns its versions, not a fleet image.
- **Cache both** - `~/.cache/uv`, and `~/.cache/pre-commit` keyed on
  `.pre-commit-config.yaml`. dev-base pre-warmed hook environments. A hosted
  runner has no such cache, so the first run builds the Go and Rust hooks.

## Agent containers: the devcontainer spec

[`.devcontainer/devcontainer.json`](../.devcontainer/devcontainer.json) builds on
`mcr.microsoft.com/devcontainers/base:ubuntu-24.04` (272 MB compressed, amd64
and arm64) and layers features on it.

- **Official features** - go, node, dotnet, rust, aws-cli, github-cli, git-lfs,
  kubectl-helm-minikube and docker-outside-of-docker.
- **`agentic-os-tools`** - the same installer CI uses, as a feature.
- **`agentic-os-media`** - ffmpeg and ImageMagick.
- **`agentic-os-agent`** - `aos`, `aosguard`, agent-compose, the claude, codex,
  goose, opencode and mcporter harnesses, the Claude managed settings, and the
  guarded `git`, `rm`, `find`, `mv` and `aws` shims and the Go `kubectl`, `helm`, `ssh`, `scp`
  and `sftp` guard. It installs the pinned `aos` and `aosguard` release binaries and the
  pinned seat-guards release tarball for the first five, and builds the kube and ssh guard
  and the AOSguard skill in place from sources staged out of the checkout.
  The feature's build fails if a shim is not first on PATH or a guarded
  `git commit --no-verify` is not refused.

**agent-compose is fetched on the host.** Its release is private, so
`initializeCommand` runs [`devcontainer-fetch-agent-compose.sh`](../scripts/devcontainer-fetch-agent-compose.sh)
with the host's `gh` login, and no token enters the image. `devcontainer up` and
editors run it for you. **`devcontainer build` does not**, so run it first. CI
reads the same pin. A bump edits its version and checksums from the release's
`SHA256SUMS`.

`initializeCommand` then runs [`devcontainer-stage-agent-surface.sh`](../scripts/devcontainer-stage-agent-surface.sh),
which copies the shim sources, the AOSguard spec, its Python modules and the substrate list
from the checkout into the feature. The release bundle that once carried them is retired (COI-1977).

The user is root because `aos` replaces the entrypoint, bootstraps as root, then
drops to the uid it was given. Build where it will run, then point `aos` at the
tag, which skips its pull for any image but the default:

```
bash scripts/devcontainer-fetch-agent-compose.sh
bash scripts/devcontainer-stage-agent-surface.sh
devcontainer build --workspace-folder . --image-name aos-devcontainer:local
aos --role <role> --image aos-devcontainer:local acompose -- <command>
```

## What this gives up

- **Parity by construction** - dev-base made CI and agents share an image, so
  drift failed on a pull request (agentic-os#328). Now CI runs on the runner image
  and agents in the dev container. The replacement guard builds the dev container
  and runs the gate verb in it, on `.devcontainer/` changes and nightly.
- **Baked Rust toolchains** - dev-base installed pinned channels so runners never
  fetched them (galaxy-gen#84). The dev container installs one Rust version.
- **Hook environment cache** - an agent's first `pre-commit run` builds hooks.
- **Helm** - dev-base pinned Helm 4, the hosted runner has Helm 3.

## Pins

Every download in the tools installer carries a SHA-256 value taken from the
upstream release's own checksums. A bump is one edit to the table in
[`install.sh`](../.devcontainer/features/agentic-os-tools/install.sh). Check both
architectures without installing: `VERIFY_ONLY=1 ARCH=amd64 bash install.sh`, then
`ARCH=arm64`. `PLAN=1` prints the table.

## Not ported yet

- Composed `aos` launches, which read the baked mirror in `/opt/substrate-seed`.
- A tailscale client, pre-warmed hook environments, and the WASM tools.
- Publishing the features to a registry, so other repos can reference them.
- Deleting `docker/dev-base/`, its release train and the doctrine that names it.

## Porting a workflow

[`workflow_contract.json`](../agentic_os/workflow_contract.json) owns the runner
labels. No job uses a self-hosted runner (COI-2967, COI-3042), so the hook rejects
`kai-server` and every other label outside the hosted list. `macos-15` is the one
hosted label for public repos only, since it bills a private repo at 10x.
`hosted_scoped` names a label one job may use, `ubuntu-24.04-arm` for the seat guard build (COI-5693). The hook
reads visibility from the Actions event payload when it names this repo, else from
the GitHub REST API (a token header when `GITHUB_TOKEN` or `GH_TOKEN` is set), and
unknown reads as private, with the reason on stderr.

- **By hand** - put `actions/setup-ci` first, then `actions/setup-go` with
  `go-version-file` where the repo builds Go, a `~/.cache/pre-commit` cache, and
  `workflow_dispatch`.
- **Hook** - `github-workflow-contract` fails a tracked `.github/workflows` file with
  a label outside the contract, a runner group, a `runs-on` expression, or a scalar
  naming `forgejo.coilysiren.me`. A comment may name it.
