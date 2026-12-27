#!/usr/bin/env python3
"""Cap AGENTS.COMPOSE.md sources, per file and per repo, and the composed global.

The per-repo aggregate is what no per-file cap bounds. The composed global plus
its `@` imports is what Claude Code measures and warns past. Tunables under
[tool.agentic-os.agent-compose-size]: max_source_chars, max_total_chars,
max_composed_chars, composed_global ($AGENT_COMPOSE_GLOBAL wins), and
`enabled = false`.
"""
from __future__ import annotations

import os
import sys
from pathlib import Path

from agentic_os.config import (
    get_int_option,
    get_str_option,
    is_enabled,
    is_excluded,
    load_excludes,
)
from agentic_os.pre_commit.tree import is_repo_content
from agentic_os.pre_commit.caps import CAP_IS_DELIBERATE

REPO_ROOT = Path.cwd()
HOOK_ID = "agent-compose-size"
SOURCE_FILENAME = "AGENTS.COMPOSE.md"
DEFAULT_MAX_SOURCE_CHARS = 4_000
DEFAULT_MAX_TOTAL_CHARS = 12_000
# Claude Code's own instruction-file total; it warns past this.
DEFAULT_MAX_COMPOSED_CHARS = 150_000
DEFAULT_COMPOSED_GLOBAL = "~/.claude/CLAUDE.md"
# Claude Code follows imports at most this many hops deep.
MAX_IMPORT_DEPTH = 5


def source_files(root: Path) -> list[Path]:
    excludes = load_excludes(HOOK_ID, root)
    out: list[Path] = []
    for path in root.rglob(SOURCE_FILENAME):
        rel = path.relative_to(root)
        # A composed bundle carries copies of the sources measured here, so a
        # bake would charge the budget twice. Output is not a source.
        if not is_repo_content(rel, root) or is_excluded(rel, excludes):
            continue
        out.append(rel)
    return sorted(out)


def find_violations(root: Path) -> list[str]:
    max_source = get_int_option(HOOK_ID, "max_source_chars", DEFAULT_MAX_SOURCE_CHARS, root)
    max_total = get_int_option(HOOK_ID, "max_total_chars", DEFAULT_MAX_TOTAL_CHARS, root)
    violations: list[str] = []
    total = 0
    for rel in source_files(root):
        n_chars = len((root / rel).read_text(encoding="utf-8", errors="replace"))
        total += n_chars
        if n_chars > max_source:
            violations.append(
                f"{rel.as_posix()}: {n_chars} chars exceeds the {max_source}-char per-source "
                f"cap. Trim it or split doctrine across scopes. "
                f"{CAP_IS_DELIBERATE}"
            )
    if total > max_total:
        violations.append(
            f"repo AGENTS.COMPOSE.md total {total} chars exceeds the {max_total}-char "
            f"budget. Composed context loads every session; keep it lean. "
            f"{CAP_IS_DELIBERATE}"
        )
    return violations


def composed_global(root: Path) -> Path:
    configured = os.environ.get("AGENT_COMPOSE_GLOBAL") or get_str_option(
        HOOK_ID, "composed_global", DEFAULT_COMPOSED_GLOBAL, root
    )
    return Path(configured).expanduser()


def import_targets(path: Path, text: str) -> list[Path]:
    """Return the `@` imports a file names, outside fenced code."""
    targets: list[Path] = []
    fenced = False
    for line in text.splitlines():
        stripped = line.strip()
        if stripped.startswith("```"):
            fenced = not fenced
            continue
        if fenced or not stripped.startswith("@") or len(stripped) == 1:
            continue
        target = Path(stripped[1:].split()[0]).expanduser()
        targets.append(target if target.is_absolute() else path.parent / target)
    return targets


def composed_files(entry: Path) -> list[tuple[Path, int]]:
    """Each file the global loads, once, with its character count."""
    seen: set[Path] = set()
    out: list[tuple[Path, int]] = []

    def visit(path: Path, depth: int) -> None:
        resolved = path.resolve()
        if resolved in seen or not resolved.is_file():
            return
        seen.add(resolved)
        text = resolved.read_text(encoding="utf-8", errors="replace")
        out.append((path, len(text)))
        if depth < MAX_IMPORT_DEPTH:
            for target in import_targets(resolved, text):
                visit(target, depth + 1)

    visit(entry, 0)
    return out


def composed_violations(root: Path) -> list[str]:
    entry = composed_global(root)
    if not entry.exists():
        print(f"{HOOK_ID}: no composed global at {entry}, composed total not measured")
        return []
    max_composed = get_int_option(
        HOOK_ID, "max_composed_chars", DEFAULT_MAX_COMPOSED_CHARS, root
    )
    files = composed_files(entry)
    total = sum(n for _, n in files)
    if total <= max_composed:
        return []
    listing = ", ".join(f"{p} ({n})" for p, n in sorted(files, key=lambda f: -f[1]))
    return [
        f"composed global {entry} plus its @ imports total {total} chars, over the "
        f"{max_composed}-char limit Claude Code warns at: {listing}. "
        f"{CAP_IS_DELIBERATE}"
    ]


def main() -> int:
    if not is_enabled(HOOK_ID):
        print(f"{HOOK_ID}: disabled by repo config")
        return 0
    violations = find_violations(REPO_ROOT) + composed_violations(REPO_ROOT)
    if not violations:
        print("agent-compose-size check: OK")
        return 0
    for violation in violations:
        sys.stderr.write(f"FAIL: {violation}\n")
    sys.stderr.write(f"\n{len(violations)} agent-compose size violation(s).\n")
    return 1


if __name__ == "__main__":
    sys.exit(main())
