"""Tests for the GitHub workflow contract hook."""

from __future__ import annotations

import json
from pathlib import Path

import pytest

from agentic_os.pre_commit import check_github_workflow_contract as check
from agentic_os.workflow_contract import load_contract

CONTRACT = load_contract()
HOSTED = CONTRACT.hosted[0]
FORGEJO_LABEL = next(iter(CONTRACT.forgejo_to_github))
FORGEJO_HOST = CONTRACT.forbidden_hosts[0]


def write(path: Path, content: str) -> Path:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")
    return path


def workflow(runs_on: str = f"runs-on: {HOSTED}", step: str = "run: just check") -> str:
    return (
        "name: t\non: push\njobs:\n  gate:\n"
        f"    {runs_on}\n    steps:\n      - {step}\n"
    )


def violations(tmp_path: Path, content: str) -> list[check.Violation]:
    path = write(tmp_path / ".github/workflows/t.yml", content)
    return check.check_file(path, tmp_path)


def test_hosted_label_passes(tmp_path: Path) -> None:
    assert violations(tmp_path, workflow()) == []


def test_forgejo_label_fails_and_names_the_replacement(tmp_path: Path) -> None:
    found = violations(tmp_path, workflow(f"runs-on: {FORGEJO_LABEL}"))
    assert len(found) == 1
    assert CONTRACT.forgejo_to_github[FORGEJO_LABEL] in found[0].reason
    assert found[0].line == 5


def test_self_hosted_fails(tmp_path: Path) -> None:
    found = violations(tmp_path, workflow("runs-on: [self-hosted, linux]"))
    assert [v.reason.split("`")[1] for v in found] == ["self-hosted", "linux"]


def test_the_cluster_runner_label_fails(tmp_path: Path) -> None:
    # No job uses a self-hosted runner. The contract lists
    # only hosted labels, so kai-server is rejected.
    found = violations(tmp_path, workflow("runs-on: kai-server"))
    assert len(found) == 1
    assert "outside the contract" in found[0].reason


def test_runner_group_fails(tmp_path: Path) -> None:
    content = workflow("runs-on:\n      group: fleet\n      labels: " + HOSTED)
    found = violations(tmp_path, content)
    assert len(found) == 1
    assert "runner group" in found[0].reason


def test_label_expression_fails(tmp_path: Path) -> None:
    found = violations(tmp_path, workflow("runs-on: ${{ matrix.os }}"))
    assert len(found) == 1
    assert "expression" in found[0].reason


MAC = CONTRACT.hosted_public_only[0]


def test_macos_label_passes_in_a_public_repo(tmp_path: Path) -> None:
    path = write(tmp_path / ".github/workflows/t.yml", workflow(f"runs-on: {MAC}"))
    assert check.check_file(path, tmp_path, public=True) == []


def test_macos_label_is_refused_in_a_private_repo(tmp_path: Path) -> None:
    path = write(tmp_path / ".github/workflows/t.yml", workflow(f"runs-on: {MAC}"))
    found = check.check_file(path, tmp_path, public=False)
    assert len(found) == 1
    assert "public repos only" in found[0].reason and "10x" in found[0].reason


def test_macos_label_is_refused_when_visibility_is_unknown(tmp_path: Path) -> None:
    # No git remote here, so visibility cannot be read, and unknown reads as private.
    path = write(tmp_path / ".github/workflows/t.yml", workflow(f"runs-on: {MAC}"))
    assert len(check.check_file(path, tmp_path)) == 1


def test_visibility_is_only_looked_up_for_a_macos_label(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    def boom(_root: Path) -> bool:
        raise AssertionError("looked up visibility without a macOS label")

    monkeypatch.setattr(check, "repo_is_public", boom)
    assert violations(tmp_path, workflow()) == []


SCOPED_LABEL, SCOPED = next(iter(CONTRACT.hosted_scoped.items()))
SCOPED_FILE, SCOPED_JOB = SCOPED["jobs"][0].split(":")


def scoped_workflow(job: str) -> str:
    return f"name: t\non: push\njobs:\n  {job}:\n    runs-on: {SCOPED_LABEL}\n    steps:\n      - run: x\n"


def test_a_scoped_label_passes_in_its_own_job_of_a_public_repo(tmp_path: Path) -> None:
    path = write(tmp_path / ".github/workflows" / SCOPED_FILE, scoped_workflow(SCOPED_JOB))
    assert check.check_file(path, tmp_path, public=True) == []


def test_a_scoped_label_is_refused_in_any_other_job(tmp_path: Path) -> None:
    path = write(tmp_path / ".github/workflows" / SCOPED_FILE, scoped_workflow("other"))
    found = check.check_file(path, tmp_path, public=True)
    assert len(found) == 1 and SCOPED["jobs"][0] in found[0].reason


def test_a_scoped_label_is_refused_in_any_other_workflow(tmp_path: Path) -> None:
    path = write(tmp_path / ".github/workflows/t.yml", scoped_workflow(SCOPED_JOB))
    assert len(check.check_file(path, tmp_path, public=True)) == 1


def test_a_scoped_label_is_refused_in_a_private_repo(tmp_path: Path) -> None:
    path = write(tmp_path / ".github/workflows" / SCOPED_FILE, scoped_workflow(SCOPED_JOB))
    found = check.check_file(path, tmp_path, public=False)
    assert len(found) == 1 and "public repos only" in found[0].reason


def test_forgejo_host_in_a_step_fails(tmp_path: Path) -> None:
    found = violations(tmp_path, workflow(step=f"run: curl https://{FORGEJO_HOST}/x"))
    assert len(found) == 1
    assert FORGEJO_HOST in found[0].reason


def test_forgejo_host_in_an_image_fails(tmp_path: Path) -> None:
    content = workflow().replace(
        "    steps:", f"    container: {FORGEJO_HOST}/o/img:release\n    steps:"
    )
    assert len(violations(tmp_path, content)) == 1


def test_forgejo_host_in_a_comment_passes(tmp_path: Path) -> None:
    content = f"# ported from {FORGEJO_HOST}\n" + workflow()
    assert violations(tmp_path, content) == []


def test_reusable_workflow_job_without_runs_on_passes(tmp_path: Path) -> None:
    content = "name: t\non: push\njobs:\n  call:\n    uses: ./.github/workflows/x.yml\n"
    assert violations(tmp_path, content) == []


def test_forgejo_tree_is_not_checked(tmp_path: Path) -> None:
    write(tmp_path / ".forgejo/workflows/t.yml", workflow(f"runs-on: {FORGEJO_LABEL}"))
    assert check.main([str(tmp_path / ".forgejo/workflows/t.yml")]) == 0


def test_main_exit_codes(tmp_path: Path, capsys: pytest.CaptureFixture[str]) -> None:
    good = write(tmp_path / ".github/workflows/good.yml", workflow())
    bad = write(
        tmp_path / ".github/workflows/bad.yml", workflow(f"runs-on: {FORGEJO_LABEL}")
    )
    assert check.main([str(good)]) == 0
    assert check.main([str(bad)]) == 1
    assert "bad.yml:5:14" in capsys.readouterr().err


def test_invalid_yaml_is_a_violation(tmp_path: Path) -> None:
    assert len(violations(tmp_path, "jobs: [unclosed\n")) == 1


class _Response:
    def __init__(self, body: str) -> None:
        self.body = body

    def __enter__(self) -> "_Response":
        return self

    def __exit__(self, *_exc: object) -> None:
        return None

    def read(self) -> bytes:
        return self.body.encode()


def _git_origin(monkeypatch: pytest.MonkeyPatch) -> None:
    def run(_cmd: list[str], **_kw: object) -> object:
        return type("Done", (), {"stdout": "https://github.com/o/r.git\n"})()

    monkeypatch.setattr(check.subprocess, "run", run)
    monkeypatch.delenv("GITHUB_EVENT_PATH", raising=False)


@pytest.mark.parametrize(
    ("answer", "expected"),
    [('{"private": false}', True), ('{"private": true}', False), ("{}", False)],
)
def test_repo_is_public_reads_github_and_defaults_to_private(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, answer: str, expected: bool
) -> None:
    _git_origin(monkeypatch)
    monkeypatch.setattr(
        check.urllib.request, "urlopen", lambda *_a, **_k: _Response(answer)
    )
    assert check.repo_is_public(tmp_path) is expected


def test_repo_is_public_is_false_when_github_does_not_answer(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    _git_origin(monkeypatch)

    def refuse(*_a: object, **_k: object) -> object:
        raise OSError("404 for a private repo, or no network")

    monkeypatch.setattr(check.urllib.request, "urlopen", refuse)
    assert check.repo_is_public(tmp_path) is False


def test_repo_is_public_sends_a_token_when_one_is_set(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    _git_origin(monkeypatch)
    monkeypatch.setenv("GITHUB_TOKEN", "t")
    seen: list[str | None] = []

    def urlopen(request: object, **_k: object) -> _Response:
        seen.append(request.get_header("Authorization"))  # type: ignore[attr-defined]
        return _Response('{"private": false}')

    monkeypatch.setattr(check.urllib.request, "urlopen", urlopen)
    assert check.repo_is_public(tmp_path) is True
    assert seen == ["Bearer t"]


def _event(tmp_path: Path, monkeypatch: pytest.MonkeyPatch, repo: object) -> None:
    path = tmp_path / "event.json"
    path.write_text(json.dumps({"repository": repo}))
    monkeypatch.setenv("GITHUB_EVENT_PATH", str(path))


def _no_network(monkeypatch: pytest.MonkeyPatch) -> None:
    def boom(*_a: object, **_k: object) -> object:
        raise AssertionError("looked up visibility over the network")

    monkeypatch.setattr(check.urllib.request, "urlopen", boom)


@pytest.mark.parametrize(("private", "expected"), [(False, True), (True, False)])
def test_repo_is_public_reads_the_event_payload_before_the_network(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, private: bool, expected: bool
) -> None:
    _git_origin(monkeypatch)
    _event(tmp_path, monkeypatch, {"full_name": "O/R", "private": private})
    _no_network(monkeypatch)
    assert check.repo_is_public(tmp_path) is expected


def test_an_event_payload_for_another_repo_is_ignored(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    _git_origin(monkeypatch)
    _event(tmp_path, monkeypatch, {"full_name": "other/repo", "private": True})
    monkeypatch.setattr(
        check.urllib.request, "urlopen", lambda *_a, **_k: _Response('{"private": false}')
    )
    assert check.repo_is_public(tmp_path) is True


def test_an_unreadable_event_payload_falls_back_to_the_api(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    _git_origin(monkeypatch)
    monkeypatch.setenv("GITHUB_EVENT_PATH", str(tmp_path / "missing.json"))
    monkeypatch.setattr(
        check.urllib.request, "urlopen", lambda *_a, **_k: _Response('{"private": false}')
    )
    assert check.repo_is_public(tmp_path) is True


def test_a_failed_lookup_says_why_on_stderr(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    _git_origin(monkeypatch)

    def refuse(*_a: object, **_k: object) -> object:
        raise OSError("HTTP Error 403: rate limit exceeded")

    monkeypatch.setattr(check.urllib.request, "urlopen", refuse)
    assert check.repo_is_public(tmp_path) is False
    assert "403" in capsys.readouterr().err
