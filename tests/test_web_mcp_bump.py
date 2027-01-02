from __future__ import annotations

import datetime as dt
import importlib.util
import json
import pathlib
import subprocess

import pytest

ROOT = pathlib.Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("web_mcp_bump", ROOT / "scripts" / "web_mcp_bump.py")
assert spec and spec.loader
bump = importlib.util.module_from_spec(spec)
spec.loader.exec_module(bump)

OLD, NEW = "a" * 64, "b" * 64
DOCKERFILE = f"# base\nFROM mcr.microsoft.com/playwright/python:v1.2.0-noble@sha256:{OLD}\nRUN true\n"
PYPROJECT = 'dependencies = [\n    "playwright==1.2.0",\n]\n'
NOW = dt.datetime(2030, 1, 10, tzinfo=dt.timezone.utc)
URL = "https://example.invalid/pull/7"


def released(day: int, yanked: bool = False) -> list[dict]:
    return [{"upload_time_iso_8601": f"2030-01-{day:02d}T00:00:00Z", "yanked": yanked}]


def test_the_newest_release_is_final_live_and_old_enough() -> None:
    releases = {
        "1.9.0": released(1),
        "1.10.0": released(2),
        "1.11.0": released(9),
        "1.12.0": released(1, yanked=True),
        "1.13.0rc1": released(1),
        "1.14.0": [],
    }

    assert bump.newest_release({"releases": releases}, NOW, 3) == "1.10.0"
    assert bump.newest_release({"releases": releases}, NOW, 0) == "1.11.0"


def test_the_image_and_the_pin_move_together() -> None:
    dockerfile, pyproject = bump.rewrite(DOCKERFILE, PYPROJECT, "1.3.0", NEW)

    assert bump.pinned(dockerfile, pyproject) == ("1.3.0", "noble")
    assert f"v1.3.0-noble@sha256:{NEW}\nRUN true\n" in dockerfile


def test_a_disagreeing_image_and_pin_refuse() -> None:
    with pytest.raises(SystemExit, match="disagree"):
        bump.pinned(DOCKERFILE, PYPROJECT.replace("1.2.0", "1.3.0"))


def check(workflow: str, conclusion: str = "SUCCESS", status: str = "COMPLETED") -> dict:
    return {"workflowName": workflow, "name": "gate", "status": status, "conclusion": conclusion}


def test_green_needs_both_gates_and_nothing_red() -> None:
    both = [check("web-mcp"), check("ci")]

    assert bump.verdict(both) == "green"
    assert bump.verdict([check("ci")]) == "pending"
    assert bump.verdict([check("web-mcp", "SKIPPED"), check("ci")]) == "pending"
    assert bump.verdict([*both, check("other", "", "IN_PROGRESS")]) == "pending"
    assert bump.verdict([*both, check("other", "FAILURE")]) == "red"
    assert bump.verdict([*both, check("other", "CANCELLED")]) == "red"


class GitHub:
    """Answers the commands `land` runs, and records them."""

    def __init__(self, state: str | None = None, rollup=None, refusals: int = 0, branch: bool = False):
        self.state, self.refusals, self.branch = state, refusals, branch
        self.rollup = [check("web-mcp"), check("ci")] if rollup is None else rollup
        self.ran: list[str] = []

    def __call__(self, *command: str) -> str:
        verb = " ".join(command[:3])
        self.ran.append(verb)
        if verb == "gh pr list":
            return json.dumps([] if self.state is None else [{"number": 7, "state": self.state, "url": URL}])
        if verb == "git ls-remote --heads":
            return "abc\n" if self.branch else ""
        if verb == "gh pr create":
            self.state = "OPEN"
        if verb == "gh pr view":
            return json.dumps({"statusCheckRollup": self.rollup})
        if verb == "gh pr merge" and self.refusals:
            self.refusals -= 1
            raise subprocess.CalledProcessError(1, command, stderr="head branch is behind")
        return ""


def land(github: GitHub) -> tuple[str, list[str]]:
    prepared: list[str] = []
    result = bump.land("bot/x", "t", "b", lambda: prepared.append("pushed"), run=github, sleep=lambda _: None)
    return result, prepared


def test_a_new_version_is_pushed_opened_and_merged() -> None:
    github = GitHub()

    assert land(github) == (f"merged: {URL}", ["pushed"])
    assert "gh pr create" in github.ran


def test_a_branch_left_by_an_earlier_run_is_not_rebuilt() -> None:
    assert land(GitHub(branch=True))[1] == []


def test_a_closed_pull_request_rejects_the_version() -> None:
    github = GitHub(state="CLOSED")

    assert land(github) == (f"left: {URL} is closed", [])
    assert "gh pr merge" not in github.ran


def test_a_red_pull_request_is_never_merged() -> None:
    github = GitHub(state="OPEN", rollup=[check("web-mcp", "FAILURE"), check("ci")])

    with pytest.raises(SystemExit, match="is red"):
        land(github)
    assert "gh pr merge" not in github.ran


def test_a_refused_command_prints_its_stderr(capsys: pytest.CaptureFixture[str]) -> None:
    with pytest.raises(subprocess.CalledProcessError):
        bump.sh("sh", "-c", "echo Resource not accessible by integration >&2; exit 1")

    assert "Resource not accessible by integration" in capsys.readouterr().err


def test_a_branch_behind_main_is_updated_and_retried() -> None:
    github = GitHub(state="OPEN", refusals=1)

    assert land(github)[0] == f"merged: {URL}"
    assert github.ran.count("gh pr update-branch") == 1


SEARXNG = f"# note\nFROM searxng/searxng:2030.01.02-abc123@sha256:{OLD}\nUSER 977\n"


def tag(name: str, day: int, digest: str = NEW) -> dict:
    return {"name": name, "digest": f"sha256:{digest}", "tag_last_pushed": f"2030-01-{day:02d}T12:00:00Z"}


def test_the_newest_searxng_tag_is_dated_and_old_enough() -> None:
    payload = {
        "results": [
            tag("latest", 9),
            tag("2030.01.09-ddd444", 9),
            tag("2030.01.06-ccc333", 6, "c" * 64),
            tag("2030.01.03-bbb222", 3),
            {"name": "2030.01.05-eee555", "tag_last_pushed": "2030-01-05T00:00:00Z"},
        ]
    }

    assert bump.newest_searxng(payload, NOW, 3) == ("2030.01.06-ccc333", "c" * 64)
    assert bump.newest_searxng(payload, NOW, 30) is None


def test_the_searxng_base_moves_and_only_it() -> None:
    assert bump.searxng_pinned(SEARXNG) == "2030.01.02-abc123"

    moved = bump.rewrite_searxng(SEARXNG, "2030.01.06-ccc333", NEW)

    assert f"FROM searxng/searxng:2030.01.06-ccc333@sha256:{NEW}\n" in moved
    assert moved.replace(f"2030.01.06-ccc333@sha256:{NEW}", f"2030.01.02-abc123@sha256:{OLD}") == SEARXNG


def test_two_searxng_bases_refuse() -> None:
    with pytest.raises(SystemExit, match="one SearXNG base image"):
        bump.searxng_pinned(SEARXNG + SEARXNG)
