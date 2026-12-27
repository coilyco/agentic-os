from __future__ import annotations

import io
import json
from pathlib import Path

import pytest

from agentic_os.pre_commit import check_kit_tokens as kit

TOKENS = {
    "--k-b-400": "#9083f9",
    "--k-s-1": "0.25rem",
    "--k-shadow": "clamp(1px, 2vw, 4px)",
}
IN_SYNC = """
:root {
  /* --k-b-400: #000000; a comment is not a declaration */
  --k-b-400: #9083F9;
  --k-s-1: .25rem;
  --k-ink: var(--k-b-400);
  --own-token: red;
}
:root[data-ground="dark"] { --k-b-400: #111111; }
"""


def _repo(
    tmp_path: Path,
    css: str,
    pin: str = "abc",
    extra: str = "",
    manifest: object = None,
    path: str = "kit.json",
    sha: str = "a1b2c3d",
) -> Path:
    (tmp_path / "kit.css").write_text(css)
    (tmp_path / "kit.json").write_text(
        json.dumps(manifest or {"hash": "abc", "tokens": TOKENS})
    )
    (tmp_path / "pyproject.toml").write_text(
        "[tool.agentic-os.kit-tokens]\n"
        f'manifest = "{path}"\n'
        'source = "https://example.invalid/kit.json"\n'
        + (f'source-sha = "{sha}"\n' if sha else "")
        + (f'pin = "{pin}"\n' if pin else "")
        + 'files = ["kit.css"]\n'
        + extra
    )
    return tmp_path


@pytest.fixture(autouse=True)
def _offline(monkeypatch: pytest.MonkeyPatch) -> None:
    _serve(monkeypatch, AssertionError("pre-commit reached the network"))


def _serve(monkeypatch: pytest.MonkeyPatch, body: object) -> None:
    def urlopen(request: object, timeout: float) -> io.BytesIO:
        if isinstance(body, Exception):
            raise body
        return io.BytesIO(json.dumps(body).encode())

    monkeypatch.setattr(kit.urllib.request, "urlopen", urlopen)


def test_a_synced_copy_passes_with_no_network(tmp_path: Path) -> None:
    assert kit.check(_repo(tmp_path, IN_SYNC)) == []


def test_a_superseded_value_is_named(tmp_path: Path) -> None:
    problems = kit.check(_repo(tmp_path, IN_SYNC.replace("#9083F9", "#8670ff")))
    assert problems == ["kit.css: --k-b-400 is #8670ff, the manifest says #9083f9"]


def test_a_retired_token_and_a_stale_pin_both_fail(tmp_path: Path) -> None:
    repo = _repo(tmp_path, IN_SYNC + ":root { --k-gone: 1px }", pin="old")
    problems = kit.check(repo)
    assert problems[0] == "kit.css: --k-gone is not in the manifest"
    assert problems[1].startswith("pin old is stale, the committed manifest is abc.")


@pytest.mark.parametrize("missing", ["pin", "source-sha"])
def test_a_missing_key_fails(tmp_path: Path, missing: str) -> None:
    repo = _repo(tmp_path, IN_SYNC, **({"pin": ""} if missing == "pin" else {"sha": ""}))
    assert kit.check(repo) == [f"[tool.agentic-os.kit-tokens] is missing: {missing}"]


def test_a_url_manifest_is_refused_without_fetching(tmp_path: Path) -> None:
    repo = _repo(tmp_path, IN_SYNC, path="https://example.invalid/kit.json")
    (problem,) = kit.check(repo)
    assert "makes no network call" in problem


def test_a_file_with_nothing_to_compare_fails(tmp_path: Path) -> None:
    problems = kit.check(_repo(tmp_path, "body { color: red }"))
    assert problems == ["kit.css: no manifest token on :root, so nothing was checked"]


@pytest.mark.parametrize("manifest", [None, {"hash": "abc", "tokens": {}}])
def test_an_unreadable_manifest_never_reads_as_in_sync(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
    manifest: object,
) -> None:
    repo = _repo(tmp_path, IN_SYNC, manifest=manifest)
    if manifest is None:
        (repo / "kit.json").unlink()
    monkeypatch.setattr(kit, "REPO_ROOT", repo)
    assert kit.main([]) == 1
    assert "UNVERIFIED" in capsys.readouterr().err


def test_an_unconfigured_or_disabled_repo_is_left_alone(tmp_path: Path) -> None:
    assert kit.check(tmp_path) == []
    assert kit.check(_repo(tmp_path, IN_SYNC, extra="enabled = false\n")) == []


def test_live_passes_when_the_published_manifest_matches(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    _serve(monkeypatch, {"hash": "abc", "tokens": TOKENS})
    assert kit.check_live(_repo(tmp_path, IN_SYNC)) == []


def test_live_names_the_drift_and_the_pinned_sha(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    _serve(monkeypatch, {"hash": "def", "tokens": {**TOKENS, "--k-s-1": "0.5rem"}})
    (problem,) = kit.check_live(_repo(tmp_path, IN_SYNC))
    assert "is def, the committed copy is abc (kit source a1b2c3d)" in problem
    assert "1 tokens differ: --k-s-1" in problem


def test_live_unreachable_is_unverified_not_in_sync(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
) -> None:
    _serve(monkeypatch, OSError("no route"))
    monkeypatch.setattr(kit, "REPO_ROOT", _repo(tmp_path, IN_SYNC))
    assert kit.main(["--live"]) == 1
    assert "UNVERIFIED" in capsys.readouterr().err
