#!/usr/bin/env python3
"""Print each repo's documentation usage against every band.

Uses the size check's own file selection (`sized_markdown`) and docs count, so
the numbers are what the hook would judge, not a raw `ls`. A repo fits a band
when its docs count, its largest capped file, and its largest guide (against
twice the band) are all within it. Read-only. Bands: docs/documentation-bands.md.
"""
from __future__ import annotations

import argparse
import json
import sys
from collections.abc import Iterator
from contextlib import contextmanager
from dataclasses import asdict, dataclass
from pathlib import Path

import agentic_os.config as config
import agentic_os.pre_commit.check_documentation_layout as layout
from agentic_os.config import load_ratification

CLOSE_FACTOR = 1.15


@dataclass
class Usage:
    repo: str
    ratified: str
    docs: int
    max_lines: int
    max_chars: int
    max_guide_lines: int
    max_guide_chars: int
    fits: str
    ratios_to_lower: dict[str, float] | None
    close: bool


@contextmanager
def repo_at(root: Path) -> Iterator[None]:
    """Point the validator and the config loader at one checkout."""
    saved = (layout.REPO_ROOT, config.REPO_ROOT)
    layout.REPO_ROOT = config.REPO_ROOT = root
    try:
        yield
    finally:
        layout.REPO_ROOT, config.REPO_ROOT = saved


def band_order() -> list[str]:
    """Bands from the tightest to the widest."""
    return sorted(layout.BAND_CAPS, key=lambda name: layout.BAND_CAPS[name][::-1])


def fits(name: str, docs: int, lines: int, chars: int, g_lines: int, g_chars: int) -> bool:
    cap_lines, cap_chars, cap_docs = layout.BAND_CAPS[name]
    factor = layout.GUIDE_SIZE_FACTOR
    return (
        docs <= cap_docs
        and lines <= cap_lines
        and chars <= cap_chars
        and g_lines <= cap_lines * factor
        and g_chars <= cap_chars * factor
    )


def measure(root: Path) -> Usage:
    with repo_at(root):
        docs = layout._count_markdown(layout.DOCS_DIRNAME) or 0
        lines = chars = g_lines = g_chars = 0
        for rel, n_lines, n_chars in layout.sized_markdown():
            if rel.name == "AGENTS.md" or rel.as_posix() == "README.md":
                continue
            if layout.is_guide(rel):
                g_lines, g_chars = max(g_lines, n_lines), max(g_chars, n_chars)
            else:
                lines, chars = max(lines, n_lines), max(chars, n_chars)
        ratified = config.ratified_band(root)
    order = band_order()
    fitting = next((b for b in order if fits(b, docs, lines, chars, g_lines, g_chars)), "")
    ratios = None
    close = False
    lower = order[order.index(fitting) - 1] if fitting and order.index(fitting) else ""
    if not fitting and order:
        lower = order[-1]
    if lower:
        cap_lines, cap_chars, cap_docs = layout.BAND_CAPS[lower]
        factor = layout.GUIDE_SIZE_FACTOR
        ratios = {
            "docs": round(docs / cap_docs, 2),
            "lines": round(lines / cap_lines, 2),
            "chars": round(chars / cap_chars, 2),
            "guide_lines": round(g_lines / (cap_lines * factor), 2),
            "guide_chars": round(g_chars / (cap_chars * factor), 2),
        }
        close = max(ratios.values()) <= CLOSE_FACTOR and bool(fitting)
    return Usage(root.name, ratified, docs, lines, chars, g_lines, g_chars, fitting, ratios, close)


def ratified_repos(policy: Path | None = None) -> list[str]:
    repos = load_ratification(policy).get("repos")
    return sorted(repos) if isinstance(repos, dict) else []


def row(u: Usage) -> str:
    worst = "-"
    if u.ratios_to_lower:
        axis = max(u.ratios_to_lower, key=lambda k: u.ratios_to_lower[k])
        worst = f"{axis} {u.ratios_to_lower[axis]:.2f}x"
    flag = " CLOSE" if u.close else ""
    return (
        f"* {u.repo} - ratified {u.ratified or 'none'} - fits {u.fits or 'none'}{flag} - "
        f"docs {u.docs}, max doc {u.max_lines}L {u.max_chars}c, "
        f"max guide {u.max_guide_lines}L {u.max_guide_chars}c - worst vs lower {worst}"
    )


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("repos", nargs="*", help="repo names under --projects, default every ratified one")
    parser.add_argument("--projects", type=Path, default=Path.cwd(), help="directory holding the checkouts")
    parser.add_argument("--policy", type=Path, default=None, help="policy file, default the shipped one")
    parser.add_argument("--json", action="store_true", help="emit JSON instead of bullets")
    args = parser.parse_args(argv)
    names = args.repos or ratified_repos(args.policy)
    results: list[Usage] = []
    for name in names:
        root = args.projects / name
        if not root.is_dir():
            sys.stderr.write(f"skip {name}: no checkout at {root}\n")
            continue
        results.append(measure(root))
    if args.json:
        print(json.dumps([asdict(u) for u in results], indent=2))
    else:
        print("\n".join(row(u) for u in results))
    return 0


if __name__ == "__main__":
    sys.exit(main())
