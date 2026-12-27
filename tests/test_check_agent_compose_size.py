"""Tests for the agent-compose-size validator."""
from __future__ import annotations

from pathlib import Path

from agentic_os.pre_commit import check_agent_compose_size as size


def write(path: Path, content: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


def test_no_sources_is_clean(tmp_path: Path) -> None:
    write(tmp_path / "AGENTS.md", "not a source\n")
    assert size.find_violations(tmp_path) == []


def test_under_budget_clean(tmp_path: Path) -> None:
    write(tmp_path / "repo" / "AGENTS.COMPOSE.md", "x" * 100)
    assert size.find_violations(tmp_path) == []


def test_per_source_cap(tmp_path: Path) -> None:
    write(tmp_path / "repo" / "AGENTS.COMPOSE.md", "x" * (size.DEFAULT_MAX_SOURCE_CHARS + 1))
    violations = size.find_violations(tmp_path)
    assert any("per-source cap" in v for v in violations)


def test_aggregate_budget(tmp_path: Path) -> None:
    # Two files each under the per-source cap but together over the total budget.
    half = size.DEFAULT_MAX_SOURCE_CHARS - 10
    write(tmp_path / "a" / "AGENTS.COMPOSE.md", "x" * half)
    write(tmp_path / "b" / "AGENTS.COMPOSE.md", "y" * half)
    write(tmp_path / "c" / "AGENTS.COMPOSE.md", "z" * half)
    write(tmp_path / "d" / "AGENTS.COMPOSE.md", "w" * half)
    violations = size.find_violations(tmp_path)
    assert any("budget" in v for v in violations)
    assert not any("per-source cap" in v for v in violations)


def test_config_overrides(tmp_path: Path) -> None:
    write(tmp_path / "repo" / "AGENTS.COMPOSE.md", "x" * 200)
    write(
        tmp_path / "pyproject.toml",
        "[tool.agentic-os.agent-compose-size]\nmax_source_chars = 50\n",
    )
    assert any("per-source cap" in v for v in size.find_violations(tmp_path))


def test_skips_dot_dirs(tmp_path: Path) -> None:
    write(tmp_path / ".git" / "AGENTS.COMPOSE.md", "x" * (size.DEFAULT_MAX_SOURCE_CHARS + 1))
    assert size.find_violations(tmp_path) == []


def test_composed_total_counts_imports(tmp_path: Path) -> None:
    imported = tmp_path / "base" / "AGENTS.md"
    write(imported, "i" * 60)
    nested = tmp_path / "nested.md"
    write(nested, "n" * 30)
    write(tmp_path / "AGENTS.md", "@nested.md\n" + "r" * 20)
    entry = tmp_path / "home" / "CLAUDE.md"
    write(entry, f"@{imported}\n@../AGENTS.md\n```\n@{tmp_path / 'ignored.md'}\n```\n")
    write(tmp_path / "ignored.md", "x" * 1000)
    files = size.composed_files(entry)
    assert sorted(p.name for p, _ in files) == ["AGENTS.md", "AGENTS.md", "CLAUDE.md", "nested.md"]
    total = sum(n for _, n in files)
    assert total == len(entry.read_text()) + 60 + len("@nested.md\n") + 20 + 30


def test_composed_over_limit_fails(tmp_path: Path, monkeypatch) -> None:
    imported = tmp_path / "AGENTS.md"
    write(imported, "x" * 90)
    entry = tmp_path / "CLAUDE.md"
    write(entry, f"@{imported}\n")
    monkeypatch.setenv("AGENT_COMPOSE_GLOBAL", str(entry))
    write(
        tmp_path / "pyproject.toml",
        "[tool.agentic-os.agent-compose-size]\nmax_composed_chars = 80\n",
    )
    violations = size.composed_violations(tmp_path)
    assert len(violations) == 1 and "@ imports total" in violations[0]


def test_composed_follows_symlinked_global(tmp_path: Path, monkeypatch) -> None:
    target = tmp_path / "compose" / "COMPOSED.md"
    write(target, "@../AGENTS.md\n")
    write(tmp_path / "AGENTS.md", "y" * 500)
    link = tmp_path / "home" / "CLAUDE.md"
    link.parent.mkdir()
    link.symlink_to(target)
    monkeypatch.setenv("AGENT_COMPOSE_GLOBAL", str(link))
    write(
        tmp_path / "pyproject.toml",
        "[tool.agentic-os.agent-compose-size]\nmax_composed_chars = 400\n",
    )
    assert size.composed_violations(tmp_path)


def test_missing_composed_global_is_not_measured(tmp_path: Path, monkeypatch) -> None:
    monkeypatch.setenv("AGENT_COMPOSE_GLOBAL", str(tmp_path / "absent.md"))
    assert size.composed_violations(tmp_path) == []
