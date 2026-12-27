"""The registry both fleet tools read: which repos owe the hook suite coverage."""
from __future__ import annotations

import json
import subprocess

import pytest

from agentic_os import hook_registry


def _runner(answers: dict[str, object]):
    def run(argv: list[str]) -> subprocess.CompletedProcess:
        owner = argv[3]
        answer = answers[owner]
        if isinstance(answer, str):
            return subprocess.CompletedProcess(argv, 1, "", answer)
        return subprocess.CompletedProcess(argv, 0, json.dumps(answer), "")

    return run


def test_registry_spans_every_owner_sorted() -> None:
    run = _runner({"b-org": [{"name": "zed"}], "a-org": [{"name": "alpha"}]})
    repos = hook_registry.registry_repos(["b-org", "a-org"], run)
    assert [r.key for r in repos] == ["a-org/alpha", "b-org/zed"]


def test_registry_leaves_out_human_workdirs() -> None:
    run = _runner({"o": [{"name": "app"}, {"name": "app-workdir"}]})
    assert [r.name for r in hook_registry.registry_repos(["o"], run)] == ["app"]


def test_a_retired_owner_reads_as_empty() -> None:
    run = _runner({"gone": "GraphQL: Could not resolve to an Organization", "o": [{"name": "x"}]})
    assert [r.key for r in hook_registry.registry_repos(["gone", "o"], run)] == ["o/x"]


def test_any_other_gh_failure_is_an_error_not_an_empty_fleet() -> None:
    run = _runner({"o": "HTTP 502"})
    with pytest.raises(hook_registry.RegistryError, match="HTTP 502"):
        hook_registry.registry_repos(["o"], run)


def test_missing_checkouts_match_on_origin_owner_and_name_case_blind() -> None:
    registry = [hook_registry.RegistryRepo("Org", "a"), hook_registry.RegistryRepo("Org", "b")]
    gap = hook_registry.missing_checkouts(registry, {"org/a"})
    assert [r.key for r in gap] == ["Org/b"]
