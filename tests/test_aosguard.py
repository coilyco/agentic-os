"""Static contract for the independent aosguard umbra project."""

from __future__ import annotations

import json
import os
import re
import shutil
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
PROJECT = ROOT / ".umbra" / "guardfiles"
SOURCE = PROJECT / "aosguard"


@pytest.fixture(scope="module")
def aosguard_binary(tmp_path_factory: pytest.TempPathFactory) -> Path:
    suffix = ".exe" if os.name == "nt" else ""
    binary = tmp_path_factory.mktemp("aosguard") / f"aosguard{suffix}"
    subprocess.run(
        [
            "umbra",
            "--project-root",
            str(PROJECT),
            "build",
            "--out",
            str(binary),
        ],
        cwd=ROOT,
        check=True,
        capture_output=True,
        text=True,
    )
    return binary


def _fake_aws(tmp_path: Path) -> tuple[Path, Path]:
    fake_bin = tmp_path / "bin"
    fake_bin.mkdir(exist_ok=True)
    log = tmp_path / "aws-argv"
    if os.name == "nt":
        script = fake_bin / "aws.cmd"
        body = """@echo off
echo %*>>"%AWS_FIXTURE_LOG%"
if "%AWS_FIXTURE_FAIL%"=="1" (
    echo fixture failure 1>&2
    exit /b 23
)
echo {"Version":1,"Tier":"Standard"}
"""
    else:
        script = fake_bin / "aws"
        body = """#!/bin/sh
printf '%s\\n' "$@" >> "$AWS_FIXTURE_LOG"
if [ "${AWS_FIXTURE_FAIL:-}" = 1 ]; then
    echo "fixture failure" >&2
    exit 23
fi
printf '%s\\n' '{"Version":1,"Tier":"Standard"}'
"""
    script.write_text(body, encoding="utf-8")
    script.chmod(0o755)
    return fake_bin, log


def _value_uri(tmp_path: Path) -> str:
    # aosguard reads the file, so a refusal test needs a real one to mean anything.
    path = tmp_path / "value"
    path.write_text("fixture-value", encoding="utf-8")
    return path.as_uri()


def _run_aosguard_aws(
    aosguard_binary: Path,
    tmp_path: Path,
    *args: str,
    fail_upstream: bool = False,
) -> subprocess.CompletedProcess[str]:
    fake_bin, _ = _fake_aws(tmp_path)
    env = os.environ.copy()
    env.update(
        {
            "AWS_FIXTURE_FAIL": "1" if fail_upstream else "0",
            "AWS_FIXTURE_LOG": str(tmp_path / "aws-argv"),
            "HOME": str(tmp_path / "home"),
            "PATH": f"{fake_bin}{os.pathsep}{env['PATH']}",
        }
    )
    return subprocess.run(
        [str(aosguard_binary), "ops", "aws", "ssm", *args],
        cwd=ROOT,
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )


def test_aosguard_has_one_static_binary_group() -> None:
    members = sorted(SOURCE.rglob("*.kdl"))
    assert members
    assert not list(PROJECT.glob("*.kdl"))

    wraps: set[str] = set()
    for member in members:
        text = member.read_text(encoding="utf-8")
        wraps.update(re.findall(r"(?m)^wrap\s+(\S+)", text))
        assert "wrap aos-agent " not in text
        assert "wrap aos-ward " not in text
        assert 'argv ".ward/' not in text
        assert "doc-link" not in text

    assert wraps == {"aosguard"}


def test_aosguard_dependency_lock_is_committed() -> None:
    lock = json.loads((PROJECT / "specverb.lock").read_text(encoding="utf-8"))
    cli_guard = lock["cliGuard"]
    assert re.fullmatch(r"v\d+\.\d+\.\d+", cli_guard)
    assert f"umbra {cli_guard}" in "\n".join(lock["goMod"])
    assert any(f"umbra {cli_guard} " in line for line in lock["goSum"])
    assert not list(SOURCE.glob("*.md"))


def test_aosguard_builds_a_native_skill_out_of_band() -> None:
    lock_script = (ROOT / "scripts" / "aosguard-lock.sh").read_text(
        encoding="utf-8"
    )
    justfile = (ROOT / "justfile").read_text(encoding="utf-8")
    dockerfile = (
        ROOT / "docker" / "dev-base" / "full" / "Dockerfile"
    ).read_text(encoding="utf-8")

    assert "--skills-out dist/skills" in lock_script
    assert "--skills-out dist/skills" in justfile
    assert "--skills-out /opt/agentic-os/aosguard-skill" in dockerfile


def test_native_release_wrapper_embeds_the_actions_bridge() -> None:
    wrapper = ROOT / "aosguard-release" / "main.go"
    text = wrapper.read_text(encoding="utf-8")

    assert "//go:embed payload/aosguard payload/agentic_os/*" in text
    assert "PYTHONPATH=" in text
    build = (ROOT / "scripts" / "aos-release-build.sh").read_text(encoding="utf-8")
    generate = build.index('"$umbra" --project-root "$project" gen')
    decode = build.index("find \"$project\" -type f -name '*.lock.json.gz'")
    compile_binary = build.index('go build -trimpath -ldflags "-s -w -X main.Version=')
    assert generate < decode < compile_binary
    # Derived from the guardfiles rather than hand-listed, because a hand-listed
    # copy once shipped a verb's surface with no payload: agentic-os#6836.
    assert "scripts/guardfile-python-modules.sh" in build


def test_aws_put_parameter_creates_and_overwrites_without_value_disclosure(
    aosguard_binary: Path,
    tmp_path: Path,
) -> None:
    value_file = tmp_path / "value"
    secret = "fixture-value-must-not-print"
    value_file.write_text(secret, encoding="utf-8")
    value_uri = value_file.as_uri()

    created = _run_aosguard_aws(
        aosguard_binary,
        tmp_path,
        "put-parameter",
        "--name",
        "/fixture/example",
        "--value",
        value_uri,
        "--type",
        "SecureString",
    )
    overwritten = _run_aosguard_aws(
        aosguard_binary,
        tmp_path,
        "put-parameter",
        "--name",
        "/fixture/example",
        "--value",
        value_uri,
        "--type",
        "SecureString",
        "--overwrite",
    )

    assert created.returncode == 0, created.stderr
    assert overwritten.returncode == 0, overwritten.stderr
    assert secret not in created.stdout + created.stderr
    assert secret not in overwritten.stdout + overwritten.stderr
    assert "--overwrite" in (tmp_path / "aws-argv").read_text(encoding="utf-8")


@pytest.mark.parametrize(
    "args",
    [
        (
            "put-parameter",
            "--name",
            "/fixture/example",
            "--value",
            "file:///tmp/value",
            "--type",
            "String",
        ),
        (
            "put-parameter",
            "--name",
            "/fixture/example",
            "--value",
            "file:///tmp/value",
        ),
    ],
)
def test_aws_put_parameter_requires_securestring(
    aosguard_binary: Path,
    tmp_path: Path,
    args: tuple[str, ...],
) -> None:
    proc = _run_aosguard_aws(aosguard_binary, tmp_path, *args)

    assert proc.returncode != 0
    assert "denied:" in proc.stderr
    assert "fail-closed" in proc.stderr
    # Name the rule, because both cases were denied by the name and file-source
    # rules until those left the guardfile, and stayed green on this one.
    assert "type" in proc.stderr
    assert not (tmp_path / "aws-argv").exists()


@pytest.mark.parametrize(
    "extra", [(), ("--key-id", "alias/admin-only"), ("--key-id=alias/admin-only",)]
)
def test_aws_put_admin_parameter_writes_securestring_under_the_admin_key(
    aosguard_binary: Path,
    tmp_path: Path,
    extra: tuple[str, ...],
) -> None:
    proc = _run_aosguard_aws(
        aosguard_binary,
        tmp_path,
        "put-admin-parameter",
        "--name",
        "/fixture/example",
        "--value",
        _value_uri(tmp_path),
        *extra,
    )

    assert proc.returncode == 0, proc.stderr
    argv = (tmp_path / "aws-argv").read_text(encoding="utf-8")
    assert "put-parameter" in argv
    assert "put-admin-parameter" not in argv
    assert "SecureString" in argv
    assert "alias/admin-only" in argv


@pytest.mark.parametrize(
    "args",
    [
        ("put-admin-parameter", "--key-id", "alias/aws/ssm"),
        ("put-admin-parameter", "--key-id=alias/aws/ssm"),
        ("put-admin-parameter", "--key-id", "alias/admin-only", "--key-id", "alias/aws/ssm"),
        ("put-admin-parameter", "--key", "alias/aws/ssm"),
        ("put-admin-parameter", "--type", "String"),
        ("put-parameter", "--type", "SecureString", "--key-id", "alias/admin-only"),
    ],
)
def test_aws_admin_key_is_the_only_key_a_write_can_name(
    aosguard_binary: Path,
    tmp_path: Path,
    args: tuple[str, ...],
) -> None:
    proc = _run_aosguard_aws(
        aosguard_binary,
        tmp_path,
        *args,
        "--name",
        "/fixture/example",
        "--value",
        _value_uri(tmp_path),
    )

    assert proc.returncode != 0
    assert not (tmp_path / "aws-argv").exists()


def test_aws_put_parameter_preserves_failure_without_disclosing_value(
    aosguard_binary: Path,
    tmp_path: Path,
) -> None:
    value_file = tmp_path / "value"
    secret = "fixture-value-must-not-print"
    value_file.write_text(secret, encoding="utf-8")

    proc = _run_aosguard_aws(
        aosguard_binary,
        tmp_path,
        "put-parameter",
        "--name",
        "/fixture/example",
        "--value",
        value_file.as_uri(),
        "--type",
        "SecureString",
        fail_upstream=True,
    )

    assert proc.returncode != 0
    assert "fixture failure" in proc.stderr
    assert secret not in proc.stdout + proc.stderr


def test_aosguard_brew_update_is_sealed_and_top_level() -> None:
    text = (SOURCE / "update.kdl").read_text(encoding="utf-8")

    assert "wrap aosguard update" in text
    assert "wrap aosguard ops" not in text
    assert 'argv "-I"' in text
    assert 'embed "brew_update.py"' in text
    assert "sealed" in text
    assert (SOURCE / "brew_update.py").is_file()


def test_aosguard_launcher_unit_tests_pass() -> None:
    done = subprocess.run(
        ["go", "test", "./kubectlread/"],
        cwd=ROOT / "aosguard-release",
        capture_output=True,
        text=True,
        check=False,
    )
    assert done.returncode == 0, done.stdout + done.stderr


@pytest.mark.skipif(os.name == "nt", reason="the fake payload is a shell script")
def test_aosguard_launcher_removes_its_payload_when_the_command_fails(tmp_path: Path) -> None:
    launcher_source = tmp_path / "launcher"
    shutil.copytree(ROOT / "aosguard-release", launcher_source)
    payload = launcher_source / "payload"
    (payload / "agentic_os").mkdir(parents=True, exist_ok=True)
    (payload / "aosguard").write_text("#!/bin/sh\nexit 3\n", encoding="utf-8")
    (payload / "agentic_os" / "__init__.py").write_text("", encoding="utf-8")
    launcher = tmp_path / "aosguard-launcher"
    subprocess.run(["go", "build", "-o", str(launcher), "."], cwd=launcher_source, check=True)
    scratch = tmp_path / "scratch"
    scratch.mkdir()

    done = subprocess.run([str(launcher)], env={**os.environ, "TMPDIR": str(scratch)}, check=False)

    assert done.returncode == 3
    assert list(scratch.iterdir()) == []


@pytest.mark.skipif(os.name == "nt", reason="the fake kubectl is a shell script")
def test_released_aosguard_kubectl_reads_and_writes_use_their_own_kubeconfig(
    aosguard_binary: Path, tmp_path: Path
) -> None:
    launcher_source = tmp_path / "launcher"
    shutil.copytree(ROOT / "aosguard-release", launcher_source)
    payload = launcher_source / "payload"
    (payload / "agentic_os").mkdir(parents=True)
    shutil.copy(aosguard_binary, payload / "aosguard")
    shutil.copy(ROOT / "agentic_os" / "__init__.py", payload / "agentic_os")
    launcher = tmp_path / "aosguard-launcher"
    subprocess.run(["go", "build", "-o", str(launcher), "."], cwd=launcher_source, check=True)

    fake_bin = tmp_path / "bin"
    fake_bin.mkdir()
    kubectl = fake_bin / "kubectl"
    kubectl.write_text('#!/bin/sh\necho "config=${KUBECONFIG:-none}"\n', encoding="utf-8")
    kubectl.chmod(0o755)
    read_config = tmp_path / ".kube" / "aosguard-read" / "kai-server.yaml"
    read_config.parent.mkdir(parents=True)
    read_config.write_text("{}", encoding="utf-8")
    env = {key: value for key, value in os.environ.items() if key != "KUBECONFIG"}
    env.update(
        AOS_NATIVE_CANONICAL_HOME=str(tmp_path),
        HOME=str(tmp_path),
        PATH=f"{fake_bin}{os.pathsep}{env['PATH']}",
    )

    def run(*args: str) -> str:
        command = [str(launcher), "ops", "kubectl", *args, "--context", "kai-server"]
        done = subprocess.run(command, env=env, capture_output=True, text=True, check=True)
        return done.stdout.strip()

    assert run("get", "pods") == f"config={read_config}"
    assert run("apply", "-f", "x.yml") == "config=none"


@pytest.mark.skipif(os.name == "nt", reason="the fake tailscale is a shell script")
@pytest.mark.parametrize("installed_in", ["usr-bin", "usr-local-bin", None])
def test_aosguard_tailscale_finds_the_client_on_path_wherever_it_is_installed(
    aosguard_binary: Path, tmp_path: Path, installed_in: str | None
) -> None:
    """COI-6056: kserv installs tailscale in /usr/bin, the dev-base image in /usr/local/bin."""
    search = [tmp_path / "usr-bin", tmp_path / "usr-local-bin"]
    for directory in search:
        directory.mkdir()
    if installed_in is not None:
        client = tmp_path / installed_in / "tailscale"
        client.write_text('#!/bin/sh\necho "{\\"Peer\\":{}}"\n', encoding="utf-8")
        client.chmod(0o755)
    env = {**os.environ, "HOME": str(tmp_path), "PATH": os.pathsep.join(map(str, search))}
    command = [str(aosguard_binary), "ops", "tailscale", "status", "--json"]
    done = subprocess.run(command, env=env, capture_output=True, text=True, check=False)
    if installed_in is None:
        assert done.returncode != 0
        assert "tailscale" in done.stderr
        assert "executable file not found" in done.stderr
    else:
        assert done.returncode == 0, done.stderr
        assert json.loads(done.stdout) == {"Peer": {}}


def _run_cluster_tool(
    aosguard_binary: Path, tmp_path: Path, *args: str
) -> tuple[subprocess.CompletedProcess[str], bool]:
    fake_bin = tmp_path / "bin"
    fake_bin.mkdir(exist_ok=True)
    reached = tmp_path / "reached"
    reached.unlink(missing_ok=True)
    for tool in ("kubectl", "helm"):
        (fake_bin / tool).write_text(f'#!/bin/sh\n: > "{reached}"\n', encoding="utf-8")
        (fake_bin / tool).chmod(0o755)
    env = os.environ.copy()
    env.update(
        HOME=str(tmp_path),
        KUBECONFIG=os.devnull,
        PATH=f"{fake_bin}{os.pathsep}{env['PATH']}",
    )
    command = [str(aosguard_binary), "ops", *args]
    done = subprocess.run(command, env=env, capture_output=True, text=True, check=False)
    return done, reached.exists()


def _granted_leaves(aosguard_binary: Path, *path: str) -> list[tuple[str, ...]]:
    """The verbs the built binary says it grants, so a new grant is covered too."""
    done = subprocess.run(
        [str(aosguard_binary), "ops", *path, "--help"],
        capture_output=True,
        text=True,
        check=True,
    )
    listing = done.stdout.partition("COMMANDS:\n")[2].partition("\nOPTIONS:")[0]
    leaves: list[tuple[str, ...]] = []
    for name, summary in re.findall(r"^ {3}(\S+) +(.+)$", listing, flags=re.M):
        if summary.startswith("exec:"):
            leaves.append((*path, name))
        elif summary.endswith("operations"):
            leaves.extend(_granted_leaves(aosguard_binary, *path, name))
    return leaves


@pytest.mark.skipif(os.name == "nt", reason="the fake tools are shell scripts")
@pytest.mark.parametrize(
    ("tool", "selector", "redirects"),
    [
        (
            "kubectl",
            "--context",
            (("--kubeconfig=x",), ("--server=x",), ("-s", "x"), ("-sx",), ("--cluster=x",)),
        ),
        ("helm", "--kube-context", (("--kubeconfig=x",), ("--kube-apiserver=x",))),
    ],
)
def test_no_granted_verb_lets_a_flag_redirect_a_pinned_call(
    aosguard_binary: Path,
    tmp_path: Path,
    tool: str,
    selector: str,
    redirects: tuple[tuple[str, ...], ...],
) -> None:
    leaves = _granted_leaves(aosguard_binary, tool)
    assert leaves

    got_through = []
    for leaf in leaves:
        for redirect in redirects:
            args = (*leaf, selector, "kai-server", *redirect)
            done, reached = _run_cluster_tool(aosguard_binary, tmp_path, *args)
            if reached or done.returncode == 0:
                got_through.append(" ".join(args))

    assert got_through == []


@pytest.mark.skipif(os.name == "nt", reason="the fake tools are shell scripts")
@pytest.mark.parametrize(
    "args",
    [
        ("kubectl", "get", "pods", "--context", "kai-server", "-n", "x", "-o", "json"),
        ("kubectl", "apply", "--context", "kai-server", "--server-side", "-f", "x.yml"),
        ("helm", "list", "--kube-context", "kai-server", "-A"),
    ],
)
def test_the_redirect_refusals_leave_ordinary_cluster_calls_alone(
    aosguard_binary: Path,
    tmp_path: Path,
    args: tuple[str, ...],
) -> None:
    done, reached = _run_cluster_tool(aosguard_binary, tmp_path, *args)

    assert done.returncode == 0, done.stderr
    assert reached
