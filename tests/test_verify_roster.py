"""The dev-base roster check, run against fixture roster directories."""

from __future__ import annotations

import json
import shutil
import subprocess
from pathlib import Path

import pytest


SCRIPT = Path(__file__).resolve().parent.parent / "docker/dev-base/verify-roster.sh"

pytestmark = pytest.mark.skipif(shutil.which("jq") is None, reason="needs jq")


def _roster(root: Path, roles: tuple[str, ...], traits: tuple[str, ...]) -> Path:
    person = {
        "source": "roster:core",
        "role_order": list(roles),
        "roles": {role: {"personalities": list(traits[:1])} for role in roles},
        "personalities": {trait: {} for trait in traits},
    }
    (root / "person.json").write_text(json.dumps(person), encoding="utf-8")
    (root / "AGENTS.COMPOSE.md").write_text("roster\n", encoding="utf-8")
    names = [f"role-{r}" for r in roles] + [f"personality-{t}" for t in traits]
    for name in names:
        skill = root / ".agents/skills" / name
        skill.mkdir(parents=True)
        (skill / "SKILL.md").write_text("skill\n", encoding="utf-8")
    return root


def _verify(root: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        ["bash", str(SCRIPT), str(root)], capture_output=True, text=True, check=False
    )


@pytest.mark.parametrize("count", [1, 3, 25])
def test_any_roster_size_passes(tmp_path: Path, count: int) -> None:
    roles = tuple(f"r{n}" for n in range(count))
    proc = _verify(_roster(tmp_path, roles, ("calm", "keen")))

    assert proc.returncode == 0, proc.stderr


def _edit(root: Path, **changes: object) -> None:
    person = json.loads((root / "person.json").read_text(encoding="utf-8"))
    person.update(changes)
    (root / "person.json").write_text(json.dumps(person), encoding="utf-8")


BROKEN = {
    "empty file": lambda root: (root / "person.json").write_text(""),
    "cut off": lambda root: (root / "person.json").write_text('{"source": "ro'),
    "other source": lambda root: _edit(root, source="roster:other"),
    "no roles": lambda root: _edit(root, role_order=[], roles={}),
    "no personalities": lambda root: _edit(root, personalities={}),
    "role lost": lambda root: _edit(root, roles={"a": {"personalities": []}}),
    "unknown personality": lambda root: _edit(root, personalities={"other": {}}),
    "no briefing": lambda root: (root / "AGENTS.COMPOSE.md").unlink(),
    "role skill missing": lambda root: shutil.rmtree(root / ".agents/skills/role-b"),
    "skill empty": lambda root: (
        root / ".agents/skills/personality-calm/SKILL.md"
    ).write_text(""),
}


@pytest.mark.parametrize("damage", BROKEN)
def test_a_damaged_roster_fails(tmp_path: Path, damage: str) -> None:
    root = _roster(tmp_path, ("a", "b"), ("calm",))
    BROKEN[damage](root)

    assert _verify(root).returncode != 0
