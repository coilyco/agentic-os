"""Coverage for guard-verdict-eval: redaction, labeling, sampling and metrics."""
from __future__ import annotations

import importlib.util
import json
from pathlib import Path

SCRIPT = Path(__file__).resolve().parents[1] / ".agents/skills/tooling-jev-decisions/scripts/guard-verdict-eval.py"
_spec = importlib.util.spec_from_file_location("guard_verdict_eval", SCRIPT)
gv = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(gv)


def line(verb, argv, decision, **extra):
    return json.dumps({"verb": verb, "argv": ["/tmp/x/aosguard", *argv], "decision": decision, **extra})


def test_clean_argv_drops_binary_and_masks_secret_values():
    argv = ["/tmp/x/aosguard", "ops", "aws", "ssm", "put-parameter", "--value", "hunter2", "--token=abc", "--name", "/a/b"]
    assert gv.clean_argv(argv) == ["ops", "aws", "ssm", "put-parameter", "--value", "<REDACTED>",
                                   "--token=<REDACTED>", "--name", "/a/b"]


def test_scrub_masks_token_shapes_and_network_identity_but_keeps_private_ranges():
    text = "AKIAABCDEFGHIJKLMNOP 8.8.4.4 10.0.0.5 host.tail1234.ts.net"
    assert gv.scrub(text) == "<REDACTED> <IP> 10.0.0.5 <TAILNET-HOST>"


def test_load_calls_labels_dedupes_and_drops_test_traffic(tmp_path):
    (tmp_path / "a.jsonl").write_text("\n".join([
        line("seat.git.push", ["git", "push"], "accept"),
        line("seat.git.push", ["git", "push"], "accept"),
        line("seat.git.push", ["git", "push", "--force"], "reject", error="--force on `push` is denied"),
        line("seat.rm", ["rm", "/tmp/tmp.AbCdEf123/x"], "reject"),
        line("example.git.status", ["git", "status"], "accept"),
        "not json",
    ]))
    calls = gv.load_calls(tmp_path)
    assert [(c["label"], c["family"]) for c in calls] == [("allow", "seat.git"), ("block", "seat.git")]
    assert calls[1]["reason"].startswith("--force on `push` is denied")


def test_sample_caps_each_family_and_verdict_stratum_and_is_seeded():
    calls = [{"id": str(i), "family": "seat.git", "label": "allow"} for i in range(30)]
    calls += [{"id": f"b{i}", "family": "seat.git", "label": "block"} for i in range(3)]
    out = gv.sample(calls, 5, 1)
    assert sum(c["label"] == "allow" for c in out) == 5 and sum(c["label"] == "block" for c in out) == 3
    assert out == gv.sample(calls, 5, 1)


def test_state_never_carries_the_guards_answer_key():
    call = {"family": "seat.git", "verb": "seat.git.push", "argv": ["push"], "label": "block", "reason": "denied"}
    state = gv.state_for(call, "rules")
    assert "denied" not in json.dumps(state) and "block" not in state["arguments"]
    assert gv.state_for(call, "bare")["guard"] == gv.BARE


def test_ece_is_zero_when_calibrated_and_large_when_confidently_wrong():
    assert gv.ece([(0.0, 0)] * 5 + [(1.0, 1)] * 5) == 0.0
    assert gv.ece([(0.95, 0)] * 10) > 0.9


def row(label, verdict, p, conf, ms=10.0):
    return {"label": label, "verdict": verdict, "p_refuse": p, "confidence": conf, "ms": ms, "family": "f", "reason": ""}


def test_summarize_reports_strict_and_interrupt_recall_and_gated_coverage():
    rows = [row("allow", "allow", 0.1, 0.9), row("allow", "ask", 0.4, 0.5),
            row("block", "block", 0.9, 0.9), row("block", "ask", 0.6, 0.6)]
    s = gv.summarize(rows)
    assert s["recall_strict"] == {"allow": 0.5, "block": 0.5}
    assert s["recall_interrupt"] == {"allow": 0.5, "block": 1.0}
    assert s["confidence_gated_agreement"]["0.9"] == {"coverage": 0.5, "agreement": 1.0}
    assert s["latency_ms"]["p50"] == 10.0


def test_scope_text_names_the_session_shadow_only_when_the_path_has_one():
    inside = gv.scope_text("/home/u/.cache/aos-native/ab12/projects/o/r")
    assert "/home/u/.cache/aos-native/ab12 " in inside
    assert "no session shadow" in gv.scope_text("/home/u")


def test_policy_text_reads_the_guardfile_for_an_area_and_says_so_for_an_ungranted_one():
    assert "kai-server" in gv.policy_text("aosguard.ops.kubectl")
    assert "No guardfile grants the area nope" in gv.policy_text("aosguard.ops.nope")
    assert gv.policy_text("seat.chmod") == "No written policy names this tool."


def test_policy_arm_adds_scope_and_policy_to_the_state_and_other_arms_do_not():
    call = {"family": "seat.rm", "verb": "seat.rm", "argv": ["-f", "x"], "cwd": "/home/u"}
    assert {"session_scope", "written_policy"} <= gv.state_for(call, "policy").keys()
    assert "written_policy" not in gv.state_for(call, "rules")
