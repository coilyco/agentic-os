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


def _repo(tmp_path: Path, css: str, pin: str = "abc", extra: str = "") -> Path:
    (tmp_path / "kit.css").write_text(css)
    (tmp_path / "pyproject.toml").write_text(
        "[tool.agentic-os.kit-tokens]\n"
        'manifest = "https://example.invalid/kit.json"\n'
        + (f'pin = "{pin}"\n' if pin else "")
        + 'files = ["kit.css"]\n'
        + extra
    )
    return tmp_path


def _serve(monkeypatch: pytest.MonkeyPatch, body: object) -> None:
    def urlopen(request: object, timeout: float) -> io.BytesIO:
        if isinstance(body, Exception):
            raise body
        return io.BytesIO(json.dumps(body).encode())

    monkeypatch.setattr(kit.urllib.request, "urlopen", urlopen)


def test_a_synced_copy_passes(monkeypatch: pytest.MonkeyPatch, tmp_path: Path) -> None:
    _serve(monkeypatch, {"hash": "abc", "tokens": TOKENS})
    assert kit.check(_repo(tmp_path, IN_SYNC)) == []


def test_a_superseded_value_is_named(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    _serve(monkeypatch, {"hash": "abc", "tokens": TOKENS})
    problems = kit.check(_repo(tmp_path, IN_SYNC.replace("#9083F9", "#8670ff")))
    assert problems == ["kit.css: --k-b-400 is #8670ff, the manifest says #9083f9"]


def test_a_retired_token_and_a_stale_pin_both_fail(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    _serve(monkeypatch, {"hash": "def", "tokens": TOKENS})
    problems = kit.check(_repo(tmp_path, IN_SYNC + ":root { --k-gone: 1px }"))
    assert problems[0] == "kit.css: --k-gone is not in the manifest"
    assert problems[1].startswith("pin abc is stale, the manifest is def.")


def test_a_missing_pin_fails_without_fetching(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    _serve(monkeypatch, AssertionError("fetched"))
    problems = kit.check(_repo(tmp_path, IN_SYNC, pin=""))
    assert problems == ["[tool.agentic-os.kit-tokens] is missing: pin"]


def test_a_file_with_nothing_to_compare_fails(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    _serve(monkeypatch, {"hash": "abc", "tokens": TOKENS})
    problems = kit.check(_repo(tmp_path, "body { color: red }"))
    assert problems == ["kit.css: no manifest token on :root, so nothing was checked"]


@pytest.mark.parametrize("body", [OSError("no route"), {"hash": "abc", "tokens": {}}])
def test_an_unreadable_manifest_never_reads_as_in_sync(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
    body: object,
) -> None:
    _serve(monkeypatch, body)
    monkeypatch.setattr(kit, "REPO_ROOT", _repo(tmp_path, IN_SYNC))
    assert kit.main([]) == 1
    assert "UNVERIFIED" in capsys.readouterr().err


def test_an_unconfigured_or_disabled_repo_is_left_alone(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    _serve(monkeypatch, AssertionError("fetched"))
    assert kit.check(tmp_path) == []
    assert kit.check(_repo(tmp_path, IN_SYNC, extra="enabled = false\n")) == []


def test_a_committed_manifest_is_read_from_the_repo(tmp_path: Path) -> None:
    repo = _repo(tmp_path, IN_SYNC)
    (repo / "kit.json").write_text(json.dumps({"hash": "abc", "tokens": TOKENS}))
    config = (repo / "pyproject.toml").read_text()
    (repo / "pyproject.toml").write_text(
        config.replace("https://example.invalid/kit.json", "kit.json")
    )
    assert kit.check(repo) == []
    (repo / "kit.json").unlink()
    with pytest.raises(kit.Unverified):
        kit.check(repo)
