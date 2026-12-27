"""The shard runner runs every aterm test exactly once, and one failing shard fails the run."""
from __future__ import annotations

import importlib.util
import re
import stat
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parent.parent


def _load():
    spec = importlib.util.spec_from_file_location("aterm_test_shards", ROOT / "scripts" / "aterm_test_shards.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def test_the_race_detector_is_built_in_only_when_asked(monkeypatch) -> None:
    runner = _load()

    monkeypatch.delenv("ATERM_TEST_RACE", raising=False)
    assert runner.race_flags() == []
    monkeypatch.setenv("ATERM_TEST_RACE", "1")
    assert runner.race_flags() == ["-race"]


def test_every_name_is_matched_by_exactly_one_shard() -> None:
    runner = _load()
    names = [f"Test{i}" for i in range(23)]

    patterns = [runner.pattern(shard) for shard in runner.split(names, 4)]

    for name in names:
        assert sum(bool(re.match(p, name)) for p in patterns) == 1, name


def test_more_shards_than_names_leaves_none_empty() -> None:
    runner = _load()

    assert runner.split(["TestA", "TestB"], 4) == [["TestA"], ["TestB"]]


def test_benchmarks_are_not_dealt_to_a_shard() -> None:
    runner = _load()

    assert runner.runnable("TestA\nBenchmarkB\nFuzzC\nExampleD\n") == ["TestA", "FuzzC", "ExampleD"]


def test_a_failing_shard_fails_the_run_and_prints_its_output(tmp_path: Path, capsys) -> None:
    runner = _load()
    binary = tmp_path / "fake.test"
    binary.write_text('#!/bin/sh\ncase "$*" in *TestBad*) echo "bad_test.go:1: broke"; exit 1;; esac\n')
    binary.chmod(binary.stat().st_mode | stat.S_IXUSR)

    code = runner.run_shards(str(binary), [["TestGood"], ["TestBad"]], tmp_path)

    out = capsys.readouterr().out
    assert code == 1
    assert "bad_test.go:1: broke" in out
    assert "FAIL shard 2/2" in out
    assert "ok   shard 1/2" in out


def test_each_repeat_adds_to_the_binary_timeout() -> None:
    runner = _load()

    assert runner.binary_flags(20)[1:] == ["-test.timeout=200m", "-test.count=20"]


def test_one_named_shard_runs_alone(monkeypatch) -> None:
    runner = _load()
    shards = [["TestA"], ["TestB"]]

    monkeypatch.delenv("ATERM_TEST_SHARD", raising=False)
    assert runner.chosen(shards) == shards
    monkeypatch.setenv("ATERM_TEST_SHARD", "2")
    assert runner.chosen(shards) == [["TestB"]]


@pytest.mark.parametrize("value", ["0", "3"])
def test_a_shard_that_is_not_there_fails_the_run(monkeypatch, value: str) -> None:
    runner = _load()
    monkeypatch.setenv("ATERM_TEST_SHARD", value)

    with pytest.raises(SystemExit):
        runner.chosen([["TestA"], ["TestB"]])
