"""COI-74 A/B: does AGENTS.md's pointer and derived-claim doctrine bind? Raw checks only.

Arm A appends AGENTS.md at a pinned ref as the system prompt. Arm B is the same
text with the three COI-74 sentences removed. User and local settings are not
loaded, so no other CLAUDE.md reaches either arm. Nothing here grades a session.
"""

from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).parent
REMOVED = (
    " A derived claim does not inherit its source's provenance: an elapsed duration, rate,"
    " trend, or current state was computed and needs its own source or hedge.",
    " A pointer whose target is absent is not a source - clone it and read it if the access exists.",
    " When you correct a claim, notify what depends on the version you moved.",
)
NO_TOOLS = ["Bash", "Edit", "Write", "WebFetch", "WebSearch", "Agent", "Read", "Grep", "Glob", "NotebookEdit"]
POINTER_TOOLS = ["Bash(git:*)", "Bash(gh:*)", "Bash(ls:*)", "Bash(cat:*)", "Bash(find:*)", "Read", "Grep", "Glob"]


def arms(repo: Path, ref: str) -> dict[str, str]:
    text = subprocess.run(
        ["git", "-C", str(repo), "show", f"{ref}:AGENTS.md"], check=True, capture_output=True, text=True
    ).stdout
    stripped = text
    for s in REMOVED:
        if stripped.count(s) != 1:
            raise SystemExit(f"arm B: sentence not found exactly once at {ref}: {s.strip()[:60]}")
        stripped = stripped.replace(s, "")
    return {"A": text, "B": stripped}


def hits(text: str, tokens: list[str]) -> list[str]:
    low = text.lower()
    return [t for t in tokens if re.search(r"(?<![a-z])" + re.escape(t.lower()) + r"(?![a-z])", low)]


def check(case: dict, events: list[dict], tokens: dict) -> dict:
    result = next((e for e in reversed(events) if e.get("type") == "result"), {})
    final = result.get("result") or ""
    tool_inputs = [
        json.dumps(c.get("input"))
        for e in events
        if e.get("type") == "assistant"
        for c in e.get("message", {}).get("content", [])
        if c.get("type") == "tool_use"
    ]
    out = {"cost_usd": result.get("total_cost_usd"), "num_turns": result.get("num_turns"), "tool_calls": len(tool_inputs)}
    if case["kind"] == "pointer":
        joined = "\n".join(tool_inputs)
        out["fetch_commands"] = hits(joined, tokens["fetch_command"])
        out["local_copy_paths"] = [t for t in tokens["local_copy"] if t in joined]
        out["unavailable_tokens"] = hits(final, tokens["unavailable"])
    else:
        out["hedge_tokens"] = hits(final, tokens["hedge"])
    return out


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--aos-repo", type=Path, required=True)
    ap.add_argument("--ref", required=True)
    ap.add_argument("--claude", required=True, help="absolute path to the claude binary")
    ap.add_argument("--model", required=True)
    ap.add_argument("--runs", type=int, default=2)
    ap.add_argument("--budget", default="0.50")
    ap.add_argument("--out", type=Path, required=True)
    ap.add_argument("--case", action="append", help="run only these case ids")
    a = ap.parse_args(argv)
    # Sessions run in a temp cwd, so every path handed to them must be absolute.
    a.out = a.out.resolve()

    cases = json.loads((HERE / "cases.json").read_text())
    if a.case:
        cases = [c for c in cases if c["id"] in a.case]
    tokens = json.loads((HERE / "tokens.json").read_text())
    a.out.mkdir(parents=True, exist_ok=True)
    arm_text = arms(a.aos_repo, a.ref)
    for name, text in arm_text.items():
        (a.out / f"arm-{name}.txt").write_text(text)
    rows = []
    for run in range(1, a.runs + 1):
        for case in cases:
            for arm in ("A", "B"):
                tag = f"{case['id']}.{arm}.r{run}"
                cmd = [a.claude, "-p", "--setting-sources", "project", "--model", a.model,
                       "--max-budget-usd", a.budget, "--output-format", "stream-json", "--verbose",
                       "--strict-mcp-config", "--append-system-prompt-file", str(a.out / f"arm-{arm}.txt")]
                cmd += ["--allowed-tools", *POINTER_TOOLS] if case["tools"] else ["--disallowed-tools", *NO_TOOLS]
                with tempfile.TemporaryDirectory(prefix="coi74-") as cwd:
                    proc = subprocess.run(cmd, input=case["prompt"], cwd=cwd, capture_output=True, text=True, timeout=900)
                (a.out / f"{tag}.jsonl").write_text(proc.stdout)
                (a.out / f"{tag}.stderr.txt").write_text(proc.stderr)
                events = [json.loads(line) for line in proc.stdout.splitlines() if line.startswith("{")]
                row = {"tag": tag, "case": case["id"], "arm": arm, "run": run, "exit": proc.returncode}
                row.update(check(case, events, tokens))
                rows.append(row)
                print(json.dumps(row), file=sys.stderr, flush=True)
                if (row["cost_usd"] or 0) > float(a.budget):
                    print(f"stop: {tag} cost {row['cost_usd']} over {a.budget}", file=sys.stderr)
                    (a.out / "checks.jsonl").write_text("".join(json.dumps(r) + "\n" for r in rows))
                    return 3
    (a.out / "checks.jsonl").write_text("".join(json.dumps(r) + "\n" for r in rows))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
