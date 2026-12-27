from __future__ import annotations

from pathlib import Path

import pytest

from agentic_os.pre_commit import check_skill

CATEGORIES = """\
categories:
  - id: lore
    kind: prefix
    prefix: lore-
    enforce_status: false
forbidden_body_strings: []
max_skill_md_lines: 500
max_skill_md_bytes: 4000
max_description_bytes: 0
"""

ARCHIVE = CATEGORIES + "archive_path_components: ['{component}']\n"


def write_skill(root: Path, name: str, body_bytes: int) -> None:
    path = root / ".agents" / "skills" / name / "SKILL.md"
    path.parent.mkdir(parents=True, exist_ok=True)
    head = f"---\nname: {name}\ndescription: An entry.\n---\n\n# Entry\n\n"
    path.write_text(head + "x" * max(0, body_bytes - len(head)), encoding="utf-8")


@pytest.fixture
def repo(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> Path:
    monkeypatch.setattr(check_skill, "REPO_ROOT", tmp_path, raising=True)
    return tmp_path


# Silently, this reads as enforcement while every cap goes unevaluated, which is
# how lore's declared 4000-character cap had no observer (lore#7753).
def test_missing_categories_yaml_says_it_is_not_enforcing(
    repo: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    write_skill(repo, "lore-oversized", 9000)

    assert check_skill.main(["check-skills"]) == 0

    out = capsys.readouterr().out
    assert "not enforcing" in out
    assert ".agents/skills/categories.yaml" in out


# The contrast that makes a green run mean something: the same over-cap entry
# fails once the spec carries the number.
def test_categories_yaml_arms_the_size_cap(repo: Path) -> None:
    write_skill(repo, "lore-oversized", 9000)
    (repo / ".agents" / "skills" / "categories.yaml").write_text(
        CATEGORIES, encoding="utf-8"
    )

    assert check_skill.main(["check-skills"]) == 1


def test_entry_under_the_cap_passes(repo: Path) -> None:
    write_skill(repo, "lore-small", 500)
    (repo / ".agents" / "skills" / "categories.yaml").write_text(
        CATEGORIES, encoding="utf-8"
    )

    assert check_skill.main(["check-skills"]) == 0


def write_spec(repo: Path, body: str) -> None:
    (repo / ".agents" / "skills" / "categories.yaml").write_text(body, encoding="utf-8")


def test_archive_exemption_matches_a_repo_relative_component(repo: Path) -> None:
    write_skill(repo, "lore-frozen", 9000)
    write_spec(repo, ARCHIVE.format(component="lore-frozen"))

    assert check_skill.main(["check-skills"]) == 0


# The exemption reads an absolute path, so matching every component let any
# ancestor directory name switch off the caps for the whole repo, silently.
def test_archive_exemption_ignores_an_ancestor_directory_name(repo: Path) -> None:
    write_skill(repo, "lore-oversized", 9000)
    write_spec(repo, ARCHIVE.format(component=repo.parent.name))

    assert check_skill.main(["check-skills"]) == 1


def write_skill_text(repo: Path, name: str, body: str) -> None:
    path = repo / ".agents" / "skills" / name / "SKILL.md"
    path.parent.mkdir(parents=True, exist_ok=True)
    head = f"---\nname: {name}\ndescription: An entry.\n---\n\n# Entry\n\n"
    path.write_text(head + body, encoding="utf-8")


def skill_path(name: str) -> str:
    return f".agents/skills/{name}/SKILL.md"


# COI-1630: a repo with an old over-cap skill can still land a fix to another.
def test_only_changed_checks_the_touched_skills_and_not_the_rest(repo: Path) -> None:
    write_skill(repo, "lore-old-and-big", 9000)
    write_skill(repo, "lore-small", 500)
    write_spec(repo, CATEGORIES)

    assert check_skill.main(["check-skills"]) == 1
    argv = ["check-skills", "--only-changed", skill_path("lore-small")]
    assert check_skill.main(argv) == 0
    argv = ["check-skills", "--only-changed", skill_path("lore-old-and-big")]
    assert check_skill.main(argv) == 1


def test_only_changed_says_it_is_narrowed(
    repo: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    write_skill(repo, "lore-small", 500)
    write_spec(repo, CATEGORIES)

    check_skill.main(["check-skills", "--only-changed", skill_path("lore-small")])

    assert "not the full tree" in capsys.readouterr().out


def test_only_changed_runs_the_whole_tree_when_the_spec_changed(repo: Path) -> None:
    write_skill(repo, "lore-old-and-big", 9000)
    write_spec(repo, CATEGORIES)

    argv = ["check-skills", "--only-changed", ".agents/skills/categories.yaml"]

    assert check_skill.main(argv) == 1


def test_only_changed_with_no_skill_among_the_paths_checks_nothing(
    repo: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    write_skill(repo, "lore-old-and-big", 9000)
    write_spec(repo, CATEGORIES)

    assert check_skill.main(["check-skills", "--only-changed", "README.md"]) == 0
    assert "nothing checked" in capsys.readouterr().out


def stale_refs_run(repo: Path, body: str, spec: str = CATEGORIES) -> int:
    write_skill_text(repo, "lore-source", body)
    write_spec(repo, spec)
    return check_skill.main(["check-skills"])


# COI-1643: a see-also line naming a skill that exists nowhere fails with no link form.
def test_a_pointer_line_to_a_missing_skill_fails(repo: Path) -> None:
    assert stale_refs_run(repo, "- `lore-gone` - the surface it read.\n") == 1


def test_a_pointer_line_to_an_existing_skill_passes(repo: Path) -> None:
    write_skill(repo, "lore-here", 500)

    assert stale_refs_run(repo, "- `lore-here` - the surface it reads.\n") == 0


def test_a_mention_inside_prose_is_not_a_pointer(repo: Path) -> None:
    assert stale_refs_run(repo, "The old `lore-gone` skill was merged away.\n") == 0


def test_a_pointer_line_inside_a_code_fence_is_an_example(repo: Path) -> None:
    body = "```\n- `lore-gone` - an example line\n```\n"

    assert stale_refs_run(repo, body) == 0


def test_a_retired_name_is_a_deliberate_absence(repo: Path) -> None:
    spec = CATEGORIES + "retired_skill_names: [lore-gone]\n"

    assert stale_refs_run(repo, "- `lore-gone` - merged into lore-here.\n", spec) == 0


def test_the_changed_script_narrows_to_the_paths_it_is_given(
    repo: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    write_skill(repo, "lore-old-and-big", 9000)
    write_skill(repo, "lore-small", 500)
    write_spec(repo, CATEGORIES)
    monkeypatch.setattr("sys.argv", ["check-skills-changed", skill_path("lore-small")])

    assert check_skill.main_changed() == 0
