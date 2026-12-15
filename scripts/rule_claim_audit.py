#!/usr/bin/env python3
"""Pull the rule claims out of this host's Claude transcripts (COI-5144).

Prints one JSON line per distinct claim: its session date, the matched sentence, and
whether the same turn named a written home. Nothing else from a transcript leaves it.
Reads every seat's store, whichever of `~/.claude/projects`, `~/.claude-seats/projects`
and a native session's own home holds one, each real directory once. The matcher is
the Stop guard's own: tooling-aosguard references/rule-claim-guard.md.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import sys
from collections.abc import Iterator
from datetime import datetime, timedelta, timezone
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from rule_claims import claim_sentences, is_cited  # noqa: E402
from seat_secret_guard import redact  # noqa: E402

MAX_SENTENCE = 400
# What redact does not know: a secret in argv style, which a sentence can quote.
ARGV_SECRET = re.compile(r"(?i)(-{1,2}(?:\w+-)?(?:token|api-key|password)=)\S+")


def account_home() -> Path:
    """The account's home, since a native session's HOME is thrown away."""
    try:
        import pwd

        return Path(pwd.getpwuid(os.getuid()).pw_dir)
    except (ImportError, KeyError):
        return Path.home()


def default_roots() -> list[Path]:
    home = account_home()
    roots = [home / ".claude/projects", home / ".claude-seats/projects"]
    roots += sorted(home.glob(".cache/aos-native/*/home/.claude/projects"))
    return roots


def real_stores(roots: list[Path]) -> list[Path]:
    """Each existing directory once, since a store is often a link to another."""
    seen: dict[Path, None] = {}
    for root in roots:
        if root.is_dir():
            seen.setdefault(root.resolve())
    return list(seen)


def is_prompt(entry: dict) -> bool:
    """A user line that starts a turn, not a tool result returned inside one."""
    content = (entry.get("message") or {}).get("content")
    results = isinstance(content, list) and any(b.get("type") == "tool_result" for b in content if isinstance(b, dict))
    return entry.get("type") == "user" and not results


def assistant_text(entry: dict) -> str:
    content = (entry.get("message") or {}).get("content")
    if not isinstance(content, list):
        return ""
    return "\n".join(b["text"] for b in content if isinstance(b, dict) and b.get("type") == "text" and b.get("text"))


def turns(path: Path) -> Iterator[tuple[str, str]]:
    """Each turn of a transcript as (timestamp, the seat's text across it)."""
    stamp, parts = "", []
    with path.open(errors="replace") as handle:
        for line in handle:
            try:
                entry = json.loads(line)
            except ValueError:
                continue
            if not isinstance(entry, dict) or entry.get("isSidechain"):
                continue
            if is_prompt(entry):
                if parts:
                    yield stamp, "\n".join(parts)
                stamp, parts = "", []
            elif entry.get("type") == "assistant":
                text = assistant_text(entry)
                if text:
                    stamp = stamp or str(entry.get("timestamp", ""))
                    parts.append(text)
    if parts:
        yield stamp, "\n".join(parts)


def scrub(sentence: str) -> str:
    return ARGV_SECRET.sub(r"\1<REDACTED>", redact(sentence, []))[:MAX_SENTENCE]


def parse_day(stamp: str) -> datetime | None:
    try:
        return datetime.fromisoformat(stamp.replace("Z", "+00:00"))
    except ValueError:
        return None


def claims(stores: list[Path], since: datetime) -> list[dict]:
    found: dict[tuple[str, str], dict] = {}
    for store in stores:
        for path in sorted(store.rglob("*.jsonl")):
            for stamp, text in turns(path):
                when = parse_day(stamp)
                if when is None or when < since:
                    continue
                cited = is_cited(text)
                for sentence in claim_sentences(text):
                    clean = scrub(" ".join(sentence.split()))
                    record = found.setdefault(
                        (when.date().isoformat(), clean.casefold()),
                        {"date": when.date().isoformat(), "sentence": clean, "cited": False},
                    )
                    record["cited"] = record["cited"] or cited
    return sorted(found.values(), key=lambda record: (record["date"], record["sentence"]))


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", action="append", type=Path, help="a transcript store, repeatable, replacing the defaults")
    parser.add_argument("--days", type=int, default=30, help="how far back to read")
    args = parser.parse_args()

    stores = real_stores(args.root or default_roots())
    since = datetime.now(timezone.utc) - timedelta(days=args.days)
    records = claims(stores, since)
    for record in records:
        print(json.dumps(record, ensure_ascii=False))
    uncited = sum(not record["cited"] for record in records)
    print(
        f"rule_claim_audit: {len(records)} claims, {uncited} uncited, from {len(stores)} store(s): "
        + ", ".join(map(str, stores)),
        file=sys.stderr,
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
