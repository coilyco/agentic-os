"""The idle-cost measurement: which processes it groups, and the per-group arithmetic."""

from __future__ import annotations

import importlib.util
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent.parent / "scripts" / "aterm_idle_measure.py"


def load():
    spec = importlib.util.spec_from_file_location("idle_measure", SCRIPT)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


idle = load()


def test_classify_names_holder_daemon_and_claude():
    assert idle.classify("treehouse", ["/bin/treehouse", "hold", "--socket", "/x"]) == "holder"
    assert idle.classify("treehouse", ["/bin/treehouse", "daemon", "--idle", "0"]) == "daemon"
    assert idle.classify("claude", ["claude", "--settings", "s"]) == "claude"
    assert idle.classify("treehouse", ["/bin/treehouse", "send", "x"]) is None
    assert idle.classify("bash", ["bash", "hold"]) is None


def test_cpu_ticks_survives_a_comm_with_spaces_and_parens():
    fields = ["S", "1"] + ["0"] * 9 + ["30", "12"] + ["0"] * 10
    stat = "42 (a b) c) " + " ".join(fields)
    assert idle.cpu_ticks(stat) == 42
    assert idle.parent_pid(stat) == 1


def test_measure_counts_only_survivors_and_converts_ticks():
    before = {
        1: {"group": "holder", "ppid": 0, "ticks": 0, "switches": 0},
        2: {"group": "holder", "ppid": 0, "ticks": 0, "switches": 0},
        3: {"group": "daemon", "ppid": 0, "ticks": 100, "switches": 10},
    }
    after = {
        1: {"group": "holder", "ppid": 0, "ticks": 100, "switches": 50},
        3: {"group": "daemon", "ppid": 0, "ticks": 300, "switches": 110},
    }
    out = idle.measure(before, after, 10.0, 100)
    assert out["holder"]["cpu_percent"]["n"] == 1
    assert out["holder"]["cpu_percent"]["median"] == 10.0
    assert out["daemon"]["cpu_percent"]["max"] == 20.0
    assert out["daemon"]["switches_per_second"]["mean"] == 10.0
