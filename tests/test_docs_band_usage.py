"""Tests for agentic_os.docs_band_usage: the band a repo fits, from the hook's own selection."""
from __future__ import annotations

from pathlib import Path

import yaml

import agentic_os.config as config
import agentic_os.docs_band_usage as usage


def write(path: Path, lines: int, width: int = 10) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("\n".join("x" * width for _ in range(lines)) + "\n", encoding="utf-8")


def ratify(tmp_path: Path, monkeypatch, band: str) -> None:
    contract = tmp_path.parent / f"{tmp_path.name}_policy.yaml"
    contract.write_text(yaml.safe_dump({"repos": {tmp_path.name: {"band": band}}}), encoding="utf-8")
    monkeypatch.setattr(config, "_RATIFIED_PATH", contract)
    config._RATIFIED_CACHE.clear()


def test_small_repo_fits_micro_when_few_short_docs(tmp_path: Path, monkeypatch) -> None:
    for n in range(3):
        write(tmp_path / "docs" / f"d{n}.md", 20)
    ratify(tmp_path, monkeypatch, "small")
    result = usage.measure(tmp_path)
    assert (result.docs, result.max_lines, result.fits, result.ratified) == (3, 20, "micro", "small")


def test_many_docs_need_small_and_a_long_doc_needs_large(tmp_path: Path, monkeypatch) -> None:
    for n in range(8):
        write(tmp_path / "docs" / f"d{n}.md", 10)
    ratify(tmp_path, monkeypatch, "large")
    assert usage.measure(tmp_path).fits == "small"
    write(tmp_path / "docs" / "long.md", 90)
    assert usage.measure(tmp_path).fits == "large"


def test_agents_and_readme_do_not_count_against_the_band(tmp_path: Path, monkeypatch) -> None:
    write(tmp_path / "AGENTS.md", 150)
    write(tmp_path / "README.md", 150)
    write(tmp_path / "docs" / "a.md", 5)
    ratify(tmp_path, monkeypatch, "micro")
    result = usage.measure(tmp_path)
    assert (result.max_lines, result.fits) == (5, "micro")


def test_close_when_slightly_over_the_lower_band(tmp_path: Path, monkeypatch) -> None:
    write(tmp_path / "docs" / "a.md", 44)
    ratify(tmp_path, monkeypatch, "large")
    result = usage.measure(tmp_path)
    assert (result.fits, result.close) == ("large", True)
    assert result.ratios_to_lower["lines"] == 1.1


def test_far_over_the_lower_band_is_not_close(tmp_path: Path, monkeypatch) -> None:
    write(tmp_path / "docs" / "a.md", 100)
    ratify(tmp_path, monkeypatch, "large")
    assert usage.measure(tmp_path).close is False


def test_measure_restores_the_repo_root(tmp_path: Path, monkeypatch) -> None:
    before = (usage.layout.REPO_ROOT, config.REPO_ROOT)
    ratify(tmp_path, monkeypatch, "small")
    usage.measure(tmp_path)
    assert (usage.layout.REPO_ROOT, config.REPO_ROOT) == before
