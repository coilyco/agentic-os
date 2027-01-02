"""Exercise the standalone aos release metadata contract."""

from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

import yaml


ROOT = Path(__file__).resolve().parent.parent
TARGETS = ROOT / "aos-cli" / "release-targets.txt"
# aterm ships unix-only, on its own list (agentic-os#1264).
ATERM_TARGETS = ROOT / "aterm" / "release-targets.txt"
RELEASE_BINARIES = (
    "aos",
    "aoscompose",
    "aosguard",
    "treehouse",
)


def release_targets(manifest: Path = TARGETS) -> list[str]:
    return [
        line.strip()
        for line in manifest.read_text(encoding="utf-8").splitlines()
        if line.strip() and not line.lstrip().startswith("#")
    ]


def targets_for(program: str) -> list[str]:
    if program == "treehouse":
        return release_targets(ATERM_TARGETS)
    return release_targets()


def artifact_name(target: str, program: str = "aos") -> str:
    goos, goarch = target.split("/")
    suffix = ".exe" if goos == "windows" else ""
    return f"{program}-{goos}-{goarch}{suffix}"


def test_release_target_manifest_is_safe_and_unique() -> None:
    for manifest in (TARGETS, ATERM_TARGETS):
        targets = release_targets(manifest)

        assert targets
        assert len(targets) == len(set(targets))
        assert all(
            re.fullmatch(r"[a-z0-9_-]+/[a-z0-9_-]+", target) for target in targets
        )

    # aterm builds a kitty launch plan and kitty has no Windows build, so a
    # Windows binary would install a launcher that cannot open a window.
    aterm = release_targets(ATERM_TARGETS)
    assert set(aterm) <= set(release_targets())
    assert not [target for target in aterm if target.startswith("windows/")]


def test_packaging_covers_every_release_binary(tmp_path: Path) -> None:
    for program in RELEASE_BINARIES:
        for target in targets_for(program):
            name = artifact_name(target, program)
            (tmp_path / name).write_bytes(f"{program}:{target}".encode())
            if program == "treehouse" and target.startswith("darwin/"):
                (tmp_path / f"{name}.app.tar.gz").write_bytes(f"app:{target}".encode())

    version = "aos-v1.2.3"
    env = os.environ | {
        "AOS_RELEASE_DIST": str(tmp_path),
        "AOS_RELEASE_VERSION": version,
    }
    subprocess.run(
        ["sh", str(ROOT / "scripts" / "render-aos-packaging.sh")],
        check=True,
        cwd=ROOT,
        env=env,
    )

    formula = (tmp_path / "aos.rb").read_text(encoding="utf-8")
    manifest = json.loads((tmp_path / "aos.json").read_text(encoding="utf-8"))
    rendered = formula + json.dumps(manifest)
    for program in RELEASE_BINARIES:
        for target in targets_for(program):
            name = artifact_name(target, program)
            # The Mac formula installs the signed bundle, never the bare binary (COI-50).
            if program == "treehouse" and target.startswith("darwin/"):
                name = f"{name}.app.tar.gz"
                bare = hashlib.sha256(
                    (tmp_path / artifact_name(target, program)).read_bytes()
                ).hexdigest()
                assert bare not in rendered
            digest = hashlib.sha256((tmp_path / name).read_bytes()).hexdigest()
            assert digest in rendered

    assert manifest["version"] == version.removeprefix("aos-v")
    assert f"/releases/download/{version}/" in rendered
    # A brew or scoop install runs off the tailnet, where Forgejo does not answer.
    assert "forgejo.coilysiren.me" not in rendered
    assert f"https://github.com/coilyco/agentic-os/releases/download/{version}/" in rendered
    bins = manifest["architecture"]["64bit"]["bin"]
    assert ["aoscompose-windows-amd64.exe", "aoscompose"] in bins
    assert ["aoscompose-windows-amd64.exe", "aoscomposed"] in bins
    assert ["aosguard-windows-amd64.exe", "aosguard"] in bins
    # Nothing Windows-side may install treehouse or its names, on either surface.
    assert not [entry for entry in bins if entry[1] in ("treectl", "treehouse", "aterm")]
    assert "aterm" not in json.dumps(manifest["pre_install"])
    assert "treehouse" not in json.dumps(manifest["pre_install"])
    assert 'bin.install_symlink bin/"aoscompose" => "aoscomposed"' in formula
    assert 'bin.install_symlink prefix/"Treehouse.app/Contents/MacOS/treehouse"' in formula
    # treectl is the command. The aterm link ended with the alias window (COI-4022).
    assert 'bin.install_symlink bin/"treehouse" => "treectl"' in formula
    assert 'bin.install_symlink bin/"treehouse" => "aterm"' not in formula
    assert "/aterm --version" not in formula
    # Homebrew reads the formula as every macOS arch, and a block that names only
    # arm leaves Intel with no URL, which fails `brew tap` outright.
    macos = formula.split("on_macos do", 1)[1].split("on_linux do", 1)[0]
    assert "depends_on arch: :arm64" in macos
    assert "on_arm" not in macos and "on_intel" not in macos
    # Docker on Apple Silicon runs dev-base as linux/arm64 and pulls these (COI-118).
    linux_arm = formula.split("on_linux do", 1)[1].split("on_arm do", 1)[1]
    for program in RELEASE_BINARIES:
        assert artifact_name("linux/arm64", program) in linux_arm
    for program in RELEASE_BINARIES[1:]:
        assert f'resource("{program}")' in formula


def _go_string_slice(source: str, name: str) -> list[str]:
    match = re.search(rf"{name} = \[\]string\{{([^}}]*)\}}", source)
    assert match, f"{name} must be a Go string slice literal"
    return re.findall(r'"([^"]+)"', match.group(1))


def test_native_harness_set_is_stated_once_per_binary() -> None:
    """aos and aterm ship from one commit, so their harness sets must agree.

    The set used to be written out in six places with nothing holding them in
    step, and a missed one failed differently at each site. The shell no longer
    carries a copy at all, and these two are pinned equal here.
    """
    aos_cli = (ROOT / "aos-cli" / "composition.go").read_text(encoding="utf-8")
    aterm = (ROOT / "aterm" / "roster.go").read_text(encoding="utf-8")
    assert _go_string_slice(aos_cli, "nativeHarnesses") == _go_string_slice(
        aterm, "nativeHarnesses"
    )

    # The shell decides launch-vs-converge and hands the seat on unchecked, so
    # reintroducing a list there would silently diverge from the binaries.
    shell = (ROOT / "shell" / "common.sh").read_text(encoding="utf-8")
    assert "claude|codex|goose|opencode" not in shell


def test_release_check_family_list_matches_the_released_binaries() -> None:
    """The release train once went red on a bare artifact multiplier.

    check-aos-release.sh asserts a checksum count of targets x families. That
    total lived as a literal, so retiring a binary left it stale and the failure
    only surfaced after promote, in the release job. Pin the list here so ci.yml
    catches the drift on the pull request instead.
    """
    release_check = (ROOT / "scripts" / "check-aos-release.sh").read_text(
        encoding="utf-8"
    )
    match = re.search(r'^release_families="([^"]+)"', release_check, re.MULTILINE)
    assert match, "check-aos-release.sh must declare release_families"
    families = set(match.group(1).split())
    # aterm is counted from its own target list rather than multiplied with the
    # rest, so it sits beside release_families instead of inside it.
    assert families == set(RELEASE_BINARIES) - {"treehouse"}
    assert "aterm_target_count" in release_check

    # The builder globs every family into SHA256SUMS, aterm included. A family
    # missing there is caught by the count above only at release time.
    families |= {"treehouse"}
    builder = (ROOT / "scripts" / "aos-release-build.sh").read_text(encoding="utf-8")
    glob_line = re.search(r"^\s*for asset in ((?:\S+\*\s*)+);", builder, re.MULTILINE)
    assert glob_line, "aos-release-build.sh must glob release assets for SHA256SUMS"
    prefixes = [g.rstrip("*") for g in glob_line.group(1).split()]
    for family in sorted(families):
        assert any(
            f"{family}-".startswith(prefix) for prefix in prefixes
        ), f"{family} has no checksum glob in aos-release-build.sh: {prefixes}"


def test_release_workflow_derives_assets_from_dist() -> None:
    workflow = (
        ROOT / ".github" / "workflows" / "aos-cli-release.yml"
    ).read_text(encoding="utf-8")
    workflow_script = (ROOT / "scripts" / "ci" / "aos-cli-release.sh").read_text(
        encoding="utf-8"
    )
    builder = (ROOT / "scripts" / "aos-release-build.sh").read_text(
        encoding="utf-8"
    )

    assert "gh release upload" in workflow_script
    assert '"$dist"/*' in workflow_script
    assert "release-targets.txt" in builder
    assert "build_aosguard" in builder
    assert "aos-bundle" not in builder
    assert "build_aterm" in builder
    assert "compiledHarnessLaunchProfilesBase64" in builder
    assert "specverb.lock" in builder
    assert "aosguard-*" in builder
    assert "aterm-*" not in builder
    assert 'host_suffix=".exe"' in builder
    assert "shasum -a 256 -c -" in builder
    assert "go env GOOS | tr -d" in builder
    assert 'target=$(printf' in builder
    assert "scripts/ci/aos-cli-release.sh" in workflow
    assert "just aos-release-build" in workflow_script
    assert "just aos-release-package" in workflow_script
    assert "just aterm-test" in workflow_script
    release_check = (ROOT / "scripts" / "check-aos-release.sh").read_text(encoding="utf-8")
    assert '-Fx "aosguard version $version"' in release_check
    assert '-Fx "treectl version $version"' in release_check
    # A failing check names itself (COI-6128), so no bare grep ends the script silently.
    assert "need_match()" in release_check
    assert "aos-bundle assets are retired" in release_check
    assert "--dry-run" in release_check
    assert "agent-compose" in release_check
    assert "--aos-bin" in release_check
    assert "ops aws --help" in release_check
    assert "aterm.launch.v1" in release_check
    assert "an off-roster role should exit 3" in release_check
    assert "a missing dependency should exit 4" in release_check
    assert '"_session"' in release_check


def _path_filter_regex(pattern: str) -> re.Pattern[str]:
    """Translate a workflow `paths` glob: `**` crosses slashes, `*` does not."""
    out = []
    i = 0
    while i < len(pattern):
        if pattern.startswith("**", i):
            out.append(".*")
            i += 2
        elif pattern[i] == "*":
            out.append("[^/]*")
            i += 1
        else:
            out.append(re.escape(pattern[i]))
            i += 1
    return re.compile("".join(out))


def _tracked(path: str) -> list[str]:
    done = subprocess.run(
        ["git", "ls-files", "--", path],
        cwd=ROOT,
        check=True,
        capture_output=True,
        text=True,
    )
    return done.stdout.splitlines()


def test_release_trigger_paths_cover_what_the_builder_embeds() -> None:
    """A file the builder reads but the trigger omits ships on someone else's release.

    The launch profiles are stamped into every aos binary, yet editing them
    never started a release (COI-1810). The embedded set is derived from the
    builder, so the next input it grows is caught here rather than by a silent
    missing release. Untracked paths (the dist output) drop out via git.
    """
    builder = ROOT / "scripts" / "aos-release-build.sh"
    # `cp -R .umbra` copies the whole directory, so the whole directory is an input.
    inputs = set(
        re.findall(
            r"\$repo_root/([A-Za-z0-9_.][A-Za-z0-9_./-]*)",
            builder.read_text(encoding="utf-8"),
        )
    )
    inputs.add(builder.relative_to(ROOT).as_posix())
    embedded = {file for path in inputs for file in _tracked(path)}
    # The builder prints the agentic_os modules its guardfiles exec, and bundles those.
    modules = subprocess.run(
        ["sh", str(ROOT / "scripts" / "guardfile-python-modules.sh"), str(ROOT)],
        check=True,
        capture_output=True,
        text=True,
    ).stdout.split()
    embedded |= {Path(module).relative_to(ROOT).as_posix() for module in modules}
    assert embedded, "the builder embeds nothing, so the derivation is broken"

    workflow = yaml.safe_load(
        (ROOT / ".github" / "workflows" / "aos-cli-release.yml").read_text(
            encoding="utf-8"
        )
    )
    # YAML 1.1 reads the bare key `on` as True.
    filters = [
        _path_filter_regex(pattern)
        for pattern in (workflow.get("on") or workflow[True])["push"]["paths"]
    ]
    uncovered = sorted(
        file for file in embedded if not any(f.fullmatch(file) for f in filters)
    )
    assert not uncovered, (
        "aos-cli-release.yml paths omit files aos-release-build.sh embeds: "
        f"{uncovered}"
    )


def test_release_builds_the_client_before_the_go_binary() -> None:
    """aterm embeds its web client, so a release stages it first and re-releases on a client change (COI-2582)."""
    builder = (ROOT / "scripts" / "aos-release-build.sh").read_text(encoding="utf-8")
    # The go builds sit in functions, so the first call site is the target loop.
    assert builder.index("just aterm-client-embed") < builder.index("while IFS= read -r target")

    gate = (ROOT / "scripts" / "ci" / "aos-cli-release.sh").read_text(encoding="utf-8")
    assert gate.index("just aterm-client-embed") < gate.index("ATERM_REQUIRE_EMBEDDED_CLIENT=1 just aterm-test")

    workflow = yaml.safe_load(
        (ROOT / ".github" / "workflows" / "aos-cli-release.yml").read_text(encoding="utf-8")
    )
    filters = [
        _path_filter_regex(pattern)
        for pattern in (workflow.get("on") or workflow[True])["push"]["paths"]
    ]
    client_files = _tracked("aterm-client/package.json")
    assert client_files and all(any(f.fullmatch(file) for f in filters) for file in client_files), (
        "a client-only change must start a release, or it never reaches the binary"
    )


def test_umbra_pin_is_owned_by_the_dependency_lock() -> None:
    lock = json.loads(
        (ROOT / ".umbra" / "guardfiles" / "specverb.lock").read_text(
            encoding="utf-8"
        )
    )
    pinned = lock["cliGuard"].removeprefix("v")
    builder = (ROOT / "scripts" / "aos-release-build.sh").read_text(encoding="utf-8")
    dockerfile = (ROOT / "docker" / "dev-base" / "full" / "Dockerfile").read_text(
        encoding="utf-8"
    )

    assert not (ROOT / "aos-cli" / "release.env").exists()
    assert '"cliGuard"' in builder
    assert "UMBRA_VERSION" not in builder
    assert f"ARG UMBRA_VERSION={pinned}\n" in dockerfile


def _remote(tmp_path: Path, repo: str, path: str, text: str) -> Path:
    """A bare repo standing in for a GitHub tap or bucket, with one file on main."""
    seed = tmp_path / "seed" / repo
    seed.mkdir(parents=True)
    (seed / path).parent.mkdir(parents=True, exist_ok=True)
    (seed / path).write_text(text, encoding="utf-8")
    ident = ["-c", "user.name=seed", "-c", "user.email=seed@example.invalid"]
    for args in (["init", "-q", "-b", "main"], ["add", "."], [*ident, "commit", "-qm", "seed"]):
        subprocess.run(["git", *args], cwd=seed, check=True, capture_output=True)
    bare = tmp_path / "remotes" / f"{repo}.git"
    bare.parent.mkdir(parents=True, exist_ok=True)
    subprocess.run(["git", "clone", "-q", "--bare", str(seed), str(bare)], check=True)
    return bare


def _bump(tmp_path: Path, verb: str, **env: str) -> subprocess.CompletedProcess[str]:
    dist = tmp_path / "dist"
    dist.mkdir(exist_ok=True)
    (dist / "aos.rb").write_text("formula 2\n", encoding="utf-8")
    (dist / "aos.json").write_text('{"version": "2"}\n', encoding="utf-8")
    return subprocess.run(
        ["bash", str(ROOT / "scripts" / "ci" / "aos-cli-release.sh"), verb],
        cwd=tmp_path,
        env=os.environ
        | {
            "AOS_RELEASE_DIST": str(dist),
            "RELEASE_GIT_BASE": f"file://{tmp_path / 'remotes'}",
            "RELEASE_GIT_TOKEN": "not-a-real-token",
            "TAG": "aos-v1.2.3",
        }
        | env,
        capture_output=True,
        text=True,
        check=False,
    )


def _main_log(bare: Path) -> list[str]:
    done = subprocess.run(
        ["git", "log", "--format=%an|%s", "main"],
        cwd=bare,
        check=True,
        capture_output=True,
        text=True,
    )
    return done.stdout.splitlines()


def test_the_tap_bump_commits_the_rendered_formula(tmp_path: Path) -> None:
    bare = _remote(tmp_path, "homebrew-tap", "Formula/aos.rb", "formula 1\n")
    done = _bump(tmp_path, "update-homebrew")

    assert done.returncode == 0, done.stderr
    assert _main_log(bare)[0] == "coilyco-ops|chore(aos): bump formula to aos-v1.2.3 [skip ci]"
    shown = subprocess.run(
        ["git", "show", "main:Formula/aos.rb"], cwd=bare, check=True, capture_output=True, text=True
    )
    assert shown.stdout == "formula 2\n"


def test_the_bucket_bump_writes_the_manifest_under_bucket(tmp_path: Path) -> None:
    bare = _remote(tmp_path, "scoop-bucket", "bucket/aos.json", "{}\n")
    done = _bump(tmp_path, "update-scoop")

    assert done.returncode == 0, done.stderr
    assert _main_log(bare)[0].endswith("bump manifest to aos-v1.2.3 [skip ci]")


def test_a_bump_that_changes_nothing_adds_no_commit(tmp_path: Path) -> None:
    bare = _remote(tmp_path, "homebrew-tap", "Formula/aos.rb", "formula 2\n")
    done = _bump(tmp_path, "update-homebrew")

    assert done.returncode == 0, done.stderr
    assert len(_main_log(bare)) == 1


def test_a_bump_without_a_token_fails_instead_of_skipping(tmp_path: Path) -> None:
    _remote(tmp_path, "homebrew-tap", "Formula/aos.rb", "formula 1\n")
    done = _bump(tmp_path, "update-homebrew", RELEASE_GIT_TOKEN="")

    assert done.returncode != 0
    assert "RELEASE_GIT_TOKEN" in done.stderr


def test_every_release_secret_is_synced_from_ssm() -> None:
    """A secret the release reads but nothing syncs is a signing step that fails mid-release (COI-50).

    The names come from the workflow and the sync script's own mapping, so
    neither is restated here. An org-level secret counts only when the script
    syncs it to this repo with selected visibility (COI-3302). A fleet secret
    counts because the script writes it to every workflow repo.
    """
    import importlib.util

    spec = importlib.util.spec_from_file_location(
        "sync_actions_secrets", ROOT / "scripts" / "sync-actions-secrets.py"
    )
    assert spec and spec.loader
    sync = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(sync)

    workflow = (ROOT / ".github" / "workflows" / "aos-cli-release.yml").read_text(
        encoding="utf-8"
    )
    used = set(re.findall(r"secrets\.([A-Z0-9_]+)", workflow)) - {"GITHUB_TOKEN"}
    assert "TREEHOUSE_CODESIGN_CERT_PEM" in used, "the release must pass the signing pair"
    repo = sync.slug("agentic-os")
    synced = set(sync.MAPPING[repo]) | set(sync.FLEET_SECRETS) | sync.org_secret_names(repo)
    assert used <= synced, f"read by the release, synced from nowhere: {sorted(used - synced)}"


def test_the_signing_step_fails_closed_without_the_certificate(tmp_path: Path) -> None:
    """An unsigned bundle ships looking fine and re-prompts on every release."""
    binary = tmp_path / "aterm-darwin-arm64"
    binary.write_bytes(b"not a real binary")
    env = {k: v for k, v in os.environ.items() if not k.startswith("TREEHOUSE_CODESIGN")}
    env.pop("AOS_RELEASE_UNSIGNED", None)
    done = subprocess.run(
        ["sh", str(ROOT / "scripts" / "aterm-sign-darwin.sh"), str(binary), str(tmp_path / "out.tar.gz")],
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )
    assert done.returncode != 0
    assert "TREEHOUSE_CODESIGN_CERT_PEM" in done.stderr
    assert not (tmp_path / "out.tar.gz").exists()


def test_the_release_signs_darwin_and_checks_the_signature() -> None:
    builder = (ROOT / "scripts" / "aos-release-build.sh").read_text(encoding="utf-8")
    assert "aterm-sign-darwin.sh" in builder
    release_check = (ROOT / "scripts" / "check-aos-release.sh").read_text(encoding="utf-8")
    assert "dev.coilyco.treehouse" in release_check
    assert "aterm_app_count" in release_check
    # The sign script reads its output back, because rcodesign exits 0 on a
    # bundle whose executable it never found.
    signer = (ROOT / "scripts" / "aterm-sign-darwin.sh").read_text(encoding="utf-8")
    assert "print-signature-info" in signer
