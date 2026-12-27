import os
import subprocess

import pytest

from agentic_os.generators.generate_repo_pointer_skill import render_skill
from agentic_os.pre_commit import check_repo_pointer_skills as hook


@pytest.fixture
def repo(tmp_path, monkeypatch):
    """A git checkout holding one pointer to itself, generated for owner `old-org`."""
    for variable in [name for name in os.environ if name.startswith("GIT_")]:
        monkeypatch.delenv(variable)
    subprocess.run(["git", "init", "-q", str(tmp_path)], check=True)
    (tmp_path / "pyproject.toml").write_text(
        '[tool.agentic-os.repo-pointer-skills]\norg = "old-org"\n'
    )
    skill = tmp_path / ".agents" / "skills" / "repo-tool"
    skill.mkdir(parents=True)
    (skill / "SKILL.md").write_text(render_skill("tool", "A tool. Triggers - tool", "old-org"))
    monkeypatch.chdir(tmp_path)
    return tmp_path


def _add_remote(repo, name, url):
    subprocess.run(["git", "-C", str(repo), "remote", "add", name, url], check=True)


@pytest.mark.parametrize(
    "url", ["https://github.com/new-org/tool.git", "git@github.com:new-org/tool"]
)
def test_self_pointer_left_on_a_former_owner_fails(repo, capsys, url):
    _add_remote(repo, "origin", url)

    with pytest.raises(SystemExit):
        hook.main()

    assert "remote owner is new-org" in capsys.readouterr().err


@pytest.mark.parametrize(
    "remotes",
    [
        {},
        {"origin": "https://github.com/Old-Org/tool.git"},
        {
            "origin": "https://github.com/contributor/tool.git",
            "upstream": "https://github.com/old-org/tool.git",
        },
        {"origin": "https://github.com/new-org/something-else.git"},
        {"origin": "/srv/mirrors/new-org/tool.git"},
    ],
    ids=["no remote", "case differs", "fork with upstream", "other repo", "local path"],
)
def test_self_pointer_passes_when_no_hosted_remote_contradicts_it(repo, remotes):
    for name, url in remotes.items():
        _add_remote(repo, name, url)

    assert hook.main() == 0


def test_self_pointer_must_carry_the_banner_note_its_tree_ships(repo, capsys):
    _add_remote(repo, "origin", "https://github.com/old-org/tool.git")
    (repo / "assets").mkdir()
    (repo / "assets" / "banner.jpg").write_bytes(b"")

    with pytest.raises(SystemExit):
        hook.main()
    assert "banner note" in capsys.readouterr().err

    from agentic_os.generators.generate_repo_pointer_skill import detect_banner

    text = render_skill("tool", "A tool. Triggers - tool", "old-org", detect_banner(repo))
    (repo / ".agents" / "skills" / "repo-tool" / "SKILL.md").write_text(text)
    assert hook.main() == 0


def test_projected_pointer_keeps_its_banner_note_without_the_art(repo):
    from agentic_os.generators.generate_repo_pointer_skill import Banner

    other = repo / ".agents" / "skills" / "repo-other"
    other.mkdir()
    (other / "SKILL.md").write_text(
        render_skill("other", "Other. Triggers - other", "old-org", Banner())
    )
    assert hook.main() == 0
