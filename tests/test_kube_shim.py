"""Tests for the kube guard stubs.

Each case runs the installed stub in front of a fake kubectl and helm. The fake
answers `config view` with the real client's resolution, over kubeconfigs that
point nowhere, and otherwise only says it ran. Every name here is invented.
"""

from __future__ import annotations

import os
import shutil
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
INSTALL = ROOT / "scripts" / "fs-shims" / "install.sh"
REAL_KUBECTL = shutil.which("kubectl", path="/usr/local/bin:/usr/bin:/bin")

CONFIG = """role keeper
path ~/.kube/config
path ~/admin.yaml
context boss-context
user boss
"""
FAKE = """#!/bin/sh
if [ "$1 $2" = "config view" ]; then
    exec {kubectl} "$@"
fi
echo "RAN ${{0##*/}} $*"
"""


def kubeconfig(path, context, user):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(
        f"apiVersion: v1\nkind: Config\ncurrent-context: {context}\n"
        "clusters:\n- name: c\n  cluster: {server: 'https://cluster.invalid'}\n"
        f"contexts:\n- name: {context}\n  context: {{cluster: c, user: {user}}}\n"
        f"users:\n- name: {user}\n  user: {{token: fake}}\n"
    )
    return path


@pytest.fixture
def seat(tmp_path):
    """Run one call as a seat of a role, with the guard's config in its HOME."""
    shims, fake, home = tmp_path / "shims", tmp_path / "bin", tmp_path / "home"
    subprocess.run(["sh", str(INSTALL), str(shims)], check=True, capture_output=True)
    fake.mkdir()
    for tool in ("kubectl", "helm"):
        (fake / tool).write_text(FAKE.format(kubectl=REAL_KUBECTL or "/bin/false"))
        (fake / tool).chmod(0o755)
    config = home / ".config" / "agentic-os" / "kube-guard.txt"
    config.parent.mkdir(parents=True)
    config.write_text(CONFIG)
    kubeconfig(home / ".kube" / "config", "admin-ctx", "boss")
    kubeconfig(home / "admin.yaml", "admin-ctx", "boss")
    kubeconfig(tmp_path / "read.yaml", "shared-name", "reader")
    kubeconfig(tmp_path / "local.yaml", "kind-local", "kind-local")
    # A copy under another name keeps the admin user.
    kubeconfig(tmp_path / "copied.yaml", "innocent", "boss")
    (tmp_path / "linked.yaml").symlink_to(home / "admin.yaml")

    def run(argv, role="builder", kubeconfig_env="read.yaml", extra=None):
        env = {"PATH": f"{shims}:{fake}:/usr/bin:/bin", "HOME": str(home)}
        if kubeconfig_env is not None:
            env["KUBECONFIG"] = os.pathsep.join(
                str(tmp_path / part) for part in kubeconfig_env.split(":")
            )
        if role:
            env["AGENT_GIT_ATTRIBUTION_ROLE"] = role
        env.update(extra or {})
        return subprocess.run(
            [str(shims / argv[0]), *argv[1:]],
            env=env,
            capture_output=True,
            text=True,
            cwd=tmp_path,
        )

    run.config, run.home, run.shims, run.fake = config, home, shims, fake
    return run


REFUSED = [
    (["kubectl", "--kubeconfig", "home/admin.yaml", "get", "pods"], {}),
    (["kubectl", "--kubeconfig=home/admin.yaml", "get", "pods"], {}),
    (["kubectl", "get", "pods", "--kubeconfig", "linked.yaml"], {}),
    (["helm", "--kubeconfig", "home/admin.yaml", "list"], {}),
    (["kubectl", "get", "pods"], {"kubeconfig_env": "home/admin.yaml"}),
    (["kubectl", "get", "pods"], {"kubeconfig_env": "read.yaml:home/admin.yaml"}),
    (["helm", "list"], {"kubeconfig_env": "home/admin.yaml"}),
    # No KUBECONFIG at all falls to the default file.
    (["kubectl", "get", "pods"], {"kubeconfig_env": None}),
    (["kubectl", "--context", "boss-context", "get", "pods"], {}),
    (["helm", "--kube-context=boss-context", "list"], {}),
    (["helm", "list"], {"extra": {"HELM_KUBECONTEXT": "boss-context"}}),
    (["kubectl", "--user", "boss", "get", "pods"], {}),
]

ALLOWED = [
    (["kubectl", "get", "pods"], {}),
    (["helm", "list"], {}),
    (["kubectl", "--context", "shared-name", "get", "pods"], {}),
    (["kubectl", "get", "pods"], {"kubeconfig_env": "local.yaml"}),
    (["kubectl", "--kubeconfig", "local.yaml", "delete", "pod", "p"], {}),
    # What follows `--` belongs to the command run inside the pod.
    (["kubectl", "exec", "p", "--", "tool", "--kubeconfig", "home/admin.yaml"], {}),
]


def call_id(value):
    return " ".join(value) if isinstance(value, list) else ""


@pytest.mark.parametrize(("argv", "how"), REFUSED, ids=call_id)
def test_an_admin_credential_is_refused(seat, argv, how):
    done = seat(argv, **how)
    assert done.returncode == 2, done.stdout
    assert "refused by umbra kube guard" in done.stderr
    assert "RAN" not in done.stdout


@pytest.mark.parametrize(("argv", "how"), ALLOWED, ids=call_id)
def test_a_read_or_local_credential_passes(seat, argv, how):
    done = seat(argv, **how)
    assert done.returncode == 0, done.stderr
    assert done.stdout == f"RAN {argv[0]} {' '.join(argv[1:])}\n"


@pytest.mark.skipif(not REAL_KUBECTL, reason="no kubectl to resolve the user")
@pytest.mark.parametrize("tool", ["kubectl", "helm"])
def test_a_copied_admin_file_is_refused_by_its_user(seat, tool):
    done = seat([tool, "--kubeconfig", "copied.yaml", "list"])
    assert done.returncode == 2
    assert "admin user boss" in done.stderr


@pytest.mark.parametrize(("argv", "how"), REFUSED[:5], ids=call_id)
def test_a_listed_role_keeps_admin(seat, argv, how):
    assert seat(argv, role="keeper", **how).returncode == 0


def test_an_unset_role_is_not_listed(seat):
    assert seat(["kubectl", "get", "pods"], role=None, kubeconfig_env=None).returncode == 2


def test_no_config_refuses_nothing(seat):
    seat.config.unlink()
    assert seat(["kubectl", "get", "pods"], kubeconfig_env=None).returncode == 0


def test_an_unreadable_config_refuses_every_call(seat):
    seat.config.unlink()
    seat.config.symlink_to(seat.home / "gone")
    assert seat(["kubectl", "get", "pods"]).returncode == 2


def test_two_installs_do_not_find_each_other(seat, tmp_path):
    second = tmp_path / "second"
    subprocess.run(["sh", str(INSTALL), str(second)], check=True, capture_output=True)
    path = f"{seat.shims}:{second}:{seat.fake}:/usr/bin:/bin"
    done = seat(["kubectl", "get", "pods"], extra={"PATH": path})
    assert done.stdout == "RAN kubectl get pods\n"
