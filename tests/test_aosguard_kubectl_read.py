"""Which kubeconfig the aosguard kubectl read grants use (COI-4594)."""

from __future__ import annotations

import importlib.util
from pathlib import Path

import pytest

SOURCE = (
    Path(__file__).resolve().parents[1]
    / ".umbra" / "guardfiles" / "aosguard" / "kubectl_read.py"
)
_spec = importlib.util.spec_from_file_location("kubectl_read", SOURCE)
kubectl_read = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(kubectl_read)


def read_config(home: Path, context: str) -> str:
    path = home / ".kube" / "aosguard-read" / f"{context}.yaml"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("{}", encoding="utf-8")
    return str(path)


@pytest.mark.parametrize(
    "args",
    [
        ["get", "pods", "--context", "one"],
        ["get", "pods", "--context=one"],
        ["get", "pods", "--context", "other", "--context", "one"],
    ],
)
def test_a_context_with_a_read_kubeconfig_is_read_with_it(tmp_path: Path, args: list[str]) -> None:
    expected = read_config(tmp_path, "one")
    env = kubectl_read.read_environment(args, {"AOS_NATIVE_CANONICAL_HOME": str(tmp_path)})
    assert env["KUBECONFIG"] == expected


@pytest.mark.parametrize(
    "args",
    [["get", "pods", "--context", "other"], ["get", "pods"], ["get", "--context", "../one"]],
)
def test_any_other_context_keeps_the_callers_kubeconfig(tmp_path: Path, args: list[str]) -> None:
    read_config(tmp_path, "one")
    env = kubectl_read.read_environment(args, {"AOS_NATIVE_CANONICAL_HOME": str(tmp_path)})
    assert "KUBECONFIG" not in env


def test_an_explicit_kubeconfig_wins(tmp_path: Path) -> None:
    read_config(tmp_path, "one")
    environ = {"AOS_NATIVE_CANONICAL_HOME": str(tmp_path), "KUBECONFIG": "/explicit"}
    assert kubectl_read.read_environment(["get", "--context", "one"], environ)["KUBECONFIG"] == "/explicit"
