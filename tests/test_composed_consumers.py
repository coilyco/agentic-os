from __future__ import annotations

import subprocess
from pathlib import Path

import pytest

from agentic_os import composed_consumers as cc

ECHO_ROLES = """roles {
    role "eng-platform" {
        // note
        composed-skill "tooling-sirens-dowel-temporal-brand"
        composed-skill "writing-*"
        composed-skill "coding-*"
    }
}
"""


class FakeApi:
    def __init__(self, repos: dict[str, dict[str, str]]):
        self.repos_by_name = repos
        self.reads: list[str] = []

    def repos(self, owner):
        return [{"name": n, "full_name": f"{owner}/{n}", "default_branch": "main"} for n in self.repos_by_name]

    def tree(self, repo, branch):
        files = self.repos_by_name[repo.split("/")[1]]
        return {"tree": [{"type": "blob", "path": p} for p in files]}

    def file(self, repo, path, ref):
        self.reads.append(f"{repo}:{path}")
        return self.repos_by_name[repo.split("/")[1]][path]


def survey(repos):
    return cc.survey(FakeApi(repos), "org", skip="self")


def test_an_exact_name_a_consumer_still_selects_fails_with_its_line() -> None:
    selectors, provided, _ = survey({"sirens-echo": {"agent/compose/roles.kdl": ECHO_ROLES}})
    failures, _ = cc.judge({"tooling-sirens-dowel-temporal-brand"}, {"coding-go"}, selectors)
    assert failures == [
        "org/sirens-echo agent/compose/roles.kdl:4: role eng-platform selects "
        "'tooling-sirens-dowel-temporal-brand', which this change deletes. "
        "Change that selector first, or keep the source."
    ]


def test_another_catalogue_still_offering_the_name_clears_it() -> None:
    repos = {
        "sirens-echo": {"agent/compose/roles.kdl": ECHO_ROLES},
        "other": {".agents/composed/tooling-sirens-dowel-temporal-brand/COMPOSED.md": ""},
    }
    selectors, provided, _ = survey(repos)
    failures, _ = cc.judge({"tooling-sirens-dowel-temporal-brand"}, provided, selectors)
    assert failures == []


def test_a_pattern_that_keeps_a_match_is_a_note_not_a_failure() -> None:
    selectors, _, _ = survey({"sirens-echo": {"agent/compose/roles.kdl": ECHO_ROLES}})
    failures, notes = cc.judge({"coding-ansible"}, {"coding-go"}, selectors)
    assert failures == []
    assert len(notes) == 1 and "coding-ansible" in notes[0]


def test_a_pattern_left_matching_nothing_fails() -> None:
    selectors, _, _ = survey({"sirens-echo": {"agent/compose/roles.kdl": ECHO_ROLES}})
    failures, _ = cc.judge({"writing-system-improvement-vocab"}, {"coding-go"}, selectors)
    assert len(failures) == 1 and "writing-*" in failures[0] and "roles.kdl:5" in failures[0]


def test_the_survey_skips_this_repo_examples_and_archives() -> None:
    api = FakeApi(
        {
            "self": {".agents/roles.kdl": ECHO_ROLES},
            "tool": {"examples/demo/roles.kdl": ECHO_ROLES, "testdata/roles.kdl": ECHO_ROLES},
        }
    )
    selectors, _, _ = cc.survey(api, "org", skip="self")
    assert selectors == [] and api.reads == []


def test_composed_names_come_from_any_depth() -> None:
    names = cc.composed_names([".agents/composed/a/COMPOSED.md", "x/.agents/composed/b/COMPOSED.md", ".agents/composed/c/README.md"])
    assert names == {"a", "b"}


def git(root: Path, *args: str) -> None:
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", *args], cwd=root, check=True, capture_output=True)


def repo_with(tmp_path: Path, names: list[str]) -> Path:
    git(tmp_path, "init", "-q", "-b", "main")
    for name in names:
        (tmp_path / ".agents/composed" / name).mkdir(parents=True)
        (tmp_path / ".agents/composed" / name / "COMPOSED.md").write_text("x")
    git(tmp_path, "add", "-A")
    git(tmp_path, "commit", "-q", "-m", "base")
    return tmp_path


def test_removed_sources_are_the_base_names_the_tree_lost(tmp_path: Path) -> None:
    root = repo_with(tmp_path, ["keep", "gone"])
    git(root, "rm", "-rq", ".agents/composed/gone")
    assert cc.sources_at(root, "HEAD") == {"keep", "gone"}
    assert cc.sources_at(root, "HEAD") - cc.sources_now(root) == {"gone"}


def test_a_change_deleting_nothing_needs_no_token(tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys) -> None:
    root = repo_with(tmp_path, ["keep"])
    git(root, "update-ref", "refs/remotes/origin/main", "HEAD")
    monkeypatch.chdir(root)
    monkeypatch.delenv("GH_TOKEN", raising=False)
    monkeypatch.delenv("GITHUB_TOKEN", raising=False)
    assert cc.main(["--owner", "org", "--repo", "self"]) == 0
    assert "deletes no composed source" in capsys.readouterr().out


def test_a_deletion_with_no_token_fails_closed(tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys) -> None:
    root = repo_with(tmp_path, ["keep", "gone"])
    git(root, "update-ref", "refs/remotes/origin/main", "HEAD")
    git(root, "rm", "-rq", ".agents/composed/gone")
    monkeypatch.chdir(root)
    monkeypatch.delenv("GH_TOKEN", raising=False)
    monkeypatch.delenv("GITHUB_TOKEN", raising=False)
    assert cc.main(["--owner", "org", "--repo", "self"]) == 1
    assert "no GH_TOKEN" in capsys.readouterr().err
