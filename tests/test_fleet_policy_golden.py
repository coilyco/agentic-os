"""Golden over what the fleet base policy writes into each harness's settings."""

from __future__ import annotations

import importlib.util
import json
import os
import sys
from pathlib import Path

SCRIPT = Path(__file__).parents[1] / "scripts" / "apply-base-claude-settings.py"
sys.path.insert(0, str(SCRIPT.parent))
SPEC = importlib.util.spec_from_file_location("apply_base_claude_settings_golden", SCRIPT)
assert SPEC and SPEC.loader
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)

GOLDEN = Path(__file__).parent / "golden" / "claude-base-settings.json"
GAPS = Path(__file__).parent / "golden" / "fleet-policy-gaps.txt"
ROW_GOLDENS = ("codex", "opencode")
# Fixed areas so the aosguard rules render the same on a host without aosguard.
AREAS = ["aws", "tailscale"]


def render_claude() -> str:
    """The base settings merged into an empty file, with host paths made stable."""
    settings: dict = {}
    MODULE.merge_base_settings(settings, AREAS)
    text = json.dumps(settings, indent=2) + "\n"
    text = text.replace(str(SCRIPT.parent), "<scripts>")
    return text.replace(str(Path.home()), "<home>")


def test_claude_base_settings_hold_their_golden() -> None:
    got = render_claude()
    if os.environ.get("UPDATE_GOLDEN") == "1":
        GOLDEN.write_text(got)
    assert got == GOLDEN.read_text()


def test_harnesses_with_no_policy_row_hold_their_golden() -> None:
    import fleet_policy

    got = "".join(f"{name}\n" for name in fleet_policy.harnesses_without_policy())
    if os.environ.get("UPDATE_GOLDEN") == "1":
        GAPS.write_text(got)
    assert got == GAPS.read_text()


def test_filled_rows_hold_their_golden() -> None:
    import fleet_policy

    for name in ROW_GOLDENS:
        golden = Path(__file__).parent / "golden" / f"fleet-policy-{name}.json"
        got = json.dumps(fleet_policy.FLEET_POLICY[name], indent=2, sort_keys=True) + "\n"
        if os.environ.get("UPDATE_GOLDEN") == "1":
            golden.write_text(got)
        assert got == golden.read_text(), name
