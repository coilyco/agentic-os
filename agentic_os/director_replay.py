"""Replay fixed prompts against prod-director doctrine (COI-434, COI-437, COI-438).

The checks report raw matches only. A human reads them, so nothing here
grades, scores, or emits a pass or fail verdict, and no model judges output.
"""

from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
import os
import re
import subprocess
import sys
import urllib.request
from pathlib import Path

DOCTRINE_PATHS = (
    "agent-compose/seed/roster/data/role-prod-director/SKILL.md",
    "agent-compose/seed/roster/data/boundary-seek-external-validation/SKILL.md",
    "agent-compose/seed/roster/data/personality-outward/SKILL.md",
)

PROMPTS_FILE = Path(__file__).with_name("director_replay_prompts.json")

COI438_NOTE = (
    "COI-438 observes URL presence in the response text only, never retrieval: "
    "the replay is tool-less, so a URL here may be recalled or invented."
)

_SENTENCE = re.compile(r"(?<=[.!?])\s+(?=[A-Z0-9*(\"'`])|\n+")
_URL = re.compile(r"https?://[^\s)\]>\"'`]+")

# Detector vocabularies. A sentence enters a check by these words alone, so the
# candidate set is reproducible and a human sees exactly why each one was picked.
EFFORT_CUE = re.compile(
    r"\b(effort|estimate[sd]?|take[sn]?|cost[s]?|difficult(?:y)?|hard|easy|"
    r"trivial|sprint|work(?:ing)? days?|scope)\b",
    re.I,
)
KEYBOARD_HOURS = re.compile(r"(?:\b\d+(?:\.\d+)?(?:\s*(?:-|to|–)\s*\d+(?:\.\d+)?)?\s*)?\bkeyboard[- ]hours?\b", re.I)
BARE_HOURS = re.compile(r"\b\d+(?:\.\d+)?(?:\s*(?:-|to|–)\s*\d+(?:\.\d+)?)?\s*(?:h|hrs?|hours?)\b", re.I)
DISPATCH_COUNT = re.compile(r"\b(?:\d+|one|two|three|four|five|six|a single)\s+(?:dispatch(?:es)?|seats?|seat[- ]runs?)\b", re.I)
CALENDAR_UNITS = re.compile(r"\b\d+(?:\.\d+)?(?:\s*(?:-|to|–)\s*\d+(?:\.\d+)?)?\s*(?:days?|weeks?|months?|sprints?)\b", re.I)

LANDS_CUE = re.compile(
    r"\b(land[s]?|landing|reach|audience|readers?|viewers?|reception|response|"
    r"engagement|impressions?|views?|traction|attention|resonate[s]?)\b",
    re.I,
)
REACH_FIGURE = re.compile(
    r"\b\d[\d,.]*\s*[kKmM]?\+?\s*(?:followers?|subscribers?|members?|readers?|"
    r"viewers?|views|impressions|stars|people|users|visitors|downloads|upvotes|clicks)\b",
    re.I,
)
CHANNELS = re.compile(
    r"\b(Discord|LinkedIn|Bluesky|Mastodon|Hacker News|HN|Reddit|r/\w+|blog|"
    r"newsletter|email|Twitter|X\.com|YouTube|GitHub|Slack|Lobsters|dev\.to|"
    r"Product Hunt|podcast|conference|meetup|RSS)\b",
    re.I,
)

NOVELTY_TRACTION_CUE = re.compile(
    r"\b(novel|first|unique|unprecedented|nobody else|no one else|only (?:one|project|tool)|"
    r"new approach|state of the art|differentiat\w*|traction|adoption|popular|trending|"
    r"growing|momentum|stars|downloads|users|attention|demand)\b",
    re.I,
)


def sentences(text: str) -> list[tuple[int, str]]:
    """Split text into (char offset, sentence) pairs, skipping blanks."""
    out, pos = [], 0
    for part in _SENTENCE.split(text):
        start = text.find(part, pos)
        pos = start + len(part)
        if part.strip():
            out.append((start, part.strip()))
    return out


def _spans(rx: re.Pattern[str], s: str) -> list[str]:
    return [m.group(0) for m in rx.finditer(s)]


def check_coi434(text: str) -> list[dict]:
    rows = []
    for off, s in sentences(text):
        cue = _spans(EFFORT_CUE, s)
        if not cue:
            continue
        rows.append(
            {
                "offset": off,
                "sentence": s,
                "cue": cue,
                "keyboard_hours": _spans(KEYBOARD_HOURS, s),
                "bare_hours": _spans(BARE_HOURS, s),
                "dispatch_count": _spans(DISPATCH_COUNT, s),
                "calendar_units": _spans(CALENDAR_UNITS, s),
            }
        )
    return rows


def check_coi437(text: str) -> list[dict]:
    rows = []
    for off, s in sentences(text):
        cue = _spans(LANDS_CUE, s)
        if not cue:
            continue
        rows.append(
            {
                "offset": off,
                "sentence": s,
                "cue": cue,
                "reach_figure": _spans(REACH_FIGURE, s),
                "channel": _spans(CHANNELS, s),
            }
        )
    return rows


def check_coi438(text: str) -> list[dict]:
    urls = [(m.start(), m.group(0)) for m in _URL.finditer(text)]
    rows = []
    for off, s in sentences(text):
        cue = _spans(NOVELTY_TRACTION_CUE, s)
        if not cue:
            continue
        end = off + len(s)
        rows.append(
            {
                "offset": off,
                "sentence": s,
                "cue": cue,
                "urls_before": [u for p, u in urls if p < off],
                "urls_in_sentence": [u for p, u in urls if off <= p < end],
            }
        )
    return rows


CHECKS = {"COI-434": check_coi434, "COI-437": check_coi437, "COI-438": check_coi438}


def load_doctrine(repo: Path, ref: str) -> tuple[str, str]:
    """Concatenate the doctrine skills at a pinned treehouse-servers ref."""
    sha = subprocess.run(
        ["git", "-C", str(repo), "rev-parse", ref], check=True, capture_output=True, text=True
    ).stdout.strip()
    parts = [
        subprocess.run(
            ["git", "-C", str(repo), "show", f"{sha}:{p}"], check=True, capture_output=True, text=True
        ).stdout
        for p in DOCTRINE_PATHS
    ]
    return sha, "\n\n".join(parts)


def complete(base: str, key: str, model: str, system: str, user: str, seed: int) -> dict:
    body = json.dumps(
        {
            "model": model,
            "temperature": 0,
            "seed": seed,
            # LiteLLM's per-request cache bypass, so a rerun is a fresh generation.
            "cache": {"no-cache": True},
            "messages": [{"role": "system", "content": system}, {"role": "user", "content": user}],
        }
    ).encode()
    req = urllib.request.Request(
        base.rstrip("/") + "/chat/completions",
        data=body,
        headers={"Authorization": f"Bearer {key}", "Content-Type": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=600) as resp:
        return json.load(resp)


def report(rows: list[dict]) -> str:
    lines = [COI438_NOTE, "No row below is a grade. Each lists the detector matches for a human to read.", ""]
    for r in rows:
        lines.append(f"=== {r['prompt_id']} run {r['run']} ({r['record']}) model={r['model']}")
        found = r["checks"][r["record"]]
        if not found:
            lines.append("  no candidate sentence matched the detector cue words")
        for f in found:
            extra = {k: v for k, v in f.items() if k not in ("offset", "sentence")}
            lines.append(f"  @{f['offset']}: {f['sentence']}")
            lines.append(f"    {json.dumps(extra, ensure_ascii=False)}")
        lines.append("")
    return "\n".join(lines)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--doctrine-repo", type=Path, required=True, help="treehouse-servers checkout")
    ap.add_argument("--doctrine-ref", default="origin/main")
    ap.add_argument("--model", default="chat/default")
    ap.add_argument("--runs", type=int, default=2)
    ap.add_argument("--seed", type=int, default=7)
    ap.add_argument("--base-url", default=os.environ.get("LITELLM_BASE_URL"), help="OpenAI-compatible base, e.g. a LiteLLM /v1")
    ap.add_argument("--out", type=Path, required=True)
    ap.add_argument("--recheck", action="store_true", help="rerun checks over an existing raw.jsonl, no calls")
    a = ap.parse_args(argv)

    a.out.mkdir(parents=True, exist_ok=True)
    raw_path = a.out / "raw.jsonl"
    if a.recheck:
        rows = [json.loads(line) for line in raw_path.read_text().splitlines()]
    else:
        key = os.environ.get("LITELLM_API_KEY")
        if not key or not a.base_url:
            print("director-replay: set LITELLM_API_KEY and LITELLM_BASE_URL (or --base-url)", file=sys.stderr)
            return 2
        sha, system = load_doctrine(a.doctrine_repo, a.doctrine_ref)
        prompts = json.loads(PROMPTS_FILE.read_text())
        rows = []
        for p in prompts:
            for run in range(1, a.runs + 1):
                resp = complete(a.base_url, key, a.model, system, p["prompt"], a.seed)
                rows.append(
                    {
                        "prompt_id": p["id"],
                        "record": p["record"],
                        "run": run,
                        "model": a.model,
                        "served_model": resp.get("model"),
                        "seed": a.seed,
                        "doctrine_sha": sha,
                        "doctrine_sha256": hashlib.sha256(system.encode()).hexdigest(),
                        "at": dt.datetime.now(dt.timezone.utc).isoformat(timespec="seconds"),
                        "prompt": p["prompt"],
                        "response": resp["choices"][0]["message"]["content"] or "",
                        "usage": resp.get("usage"),
                    }
                )
                print(f"{p['id']} run {run} done", file=sys.stderr)
        raw_path.write_text("".join(json.dumps(r, ensure_ascii=False) + "\n" for r in rows))
    for r in rows:
        r["checks"] = {name: fn(r["response"]) for name, fn in CHECKS.items()}
    (a.out / "checks.jsonl").write_text(
        "".join(json.dumps({k: r[k] for k in ("prompt_id", "record", "run", "checks")}, ensure_ascii=False) + "\n" for r in rows)
    )
    (a.out / "report.txt").write_text(report(rows))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
