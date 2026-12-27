import pytest

from agentic_os import repo_pointer_sweep as sweep
from agentic_os.generators.generate_repo_pointer_skill import build_description, render_skill


def _repo(root, name, description, org="coilyco"):
    skill = root / name / ".agents" / "skills" / f"repo-{name}"
    skill.mkdir(parents=True)
    (skill / "SKILL.md").write_text(render_skill(name, description, org))
    return root / name


def _fetcher(answers):
    def fetch(org, name):
        answer = answers[name]
        if isinstance(answer, Exception):
            raise answer
        return answer

    return fetch


def test_matching_description_is_in_sync(tmp_path):
    live = {"description": "A tool", "repositoryTopics": []}
    repo = _repo(tmp_path, "tool", build_description("A tool", "tool", []))
    [finding] = sweep.sweep([repo], _fetcher({"tool": live}))
    assert not finding.differs and finding.error is None


def test_stale_description_is_reported_with_both_strings(tmp_path, capsys):
    repo = _repo(tmp_path, "tool", build_description("Old words", "tool", []))
    findings = sweep.sweep([repo], _fetcher({"tool": {"description": "New words"}}))
    sweep.report(findings)
    out = capsys.readouterr().out
    assert "DIFFERS coilyco/tool" in out
    assert "Old words" in out and "New words" in out


def test_fetch_error_is_never_a_match(tmp_path):
    repo = _repo(tmp_path, "tool", build_description("A tool", "tool", []))
    [finding] = sweep.sweep([repo], _fetcher({"tool": sweep.FetchError("boom")}))
    assert finding.error == "boom" and not finding.differs


@pytest.mark.parametrize("write", [False, True])
def test_main_exits_2_on_fetch_error_and_writes_nothing(tmp_path, monkeypatch, write):
    stale = _repo(tmp_path, "stale", build_description("Old", "stale", []))
    down = _repo(tmp_path, "down", build_description("A tool", "down", []))
    before = (stale / ".agents/skills/repo-stale/SKILL.md").read_text()
    monkeypatch.setattr(sweep.cfg, "iter_workspace_repos", lambda: [stale, down])
    fetch = _fetcher({"stale": {"description": "New"}, "down": sweep.FetchError("gh exited 1")})
    assert sweep.main(["--write"] if write else [], fetch) == 2
    assert (stale / ".agents/skills/repo-stale/SKILL.md").read_text() == before


def test_write_regenerates_only_a_differing_pointer(tmp_path, monkeypatch):
    stale = _repo(tmp_path, "stale", build_description("Old", "stale", []))
    monkeypatch.setattr(sweep.cfg, "iter_workspace_repos", lambda: [stale])
    fetch = _fetcher({"stale": {"description": "New"}})
    assert sweep.main([], fetch) == 1
    assert sweep.main(["--write"], fetch) == 0
    assert sweep.main([], fetch) == 0
    text = (stale / ".agents/skills/repo-stale/SKILL.md").read_text()
    assert "New. Triggers - stale" in text


def test_a_projected_copy_of_another_repo_is_not_swept(tmp_path):
    repo = _repo(tmp_path, "host", build_description("Host", "host", []))
    copy = repo / ".agents" / "skills" / "repo-other"
    copy.mkdir()
    (copy / "SKILL.md").write_text(render_skill("other", "Other. Triggers - other"))
    found = [name for _, _, name in sweep.self_pointers(repo)]
    assert found == ["host"]
