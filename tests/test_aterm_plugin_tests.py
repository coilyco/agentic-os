"""The script finds each plugin crate by wildcard, so a new one needs no edit (COI-3503)."""

from __future__ import annotations

import subprocess
from pathlib import Path

ROOT = Path(__file__).parents[1]
SCRIPT = ROOT / "scripts" / "ci" / "aterm-plugin-tests.sh"


def test_the_script_lists_every_plugin_crate() -> None:
    listed = subprocess.run(["bash", str(SCRIPT), "--list"], check=True, capture_output=True, text=True).stdout.split()
    on_disk = sorted(p.parent.name for p in (ROOT / "aterm-android" / "plugins").glob("tauri-plugin-*/Cargo.toml"))

    assert listed == on_disk
    assert len(listed) >= 2, "a CI job that covers one plugin is the gap this closes"
