#!/usr/bin/env python3
"""PreToolUse hook: send a treehouse seat from a Claude-native tool to its twin (COI-4299).

SendUserFile delivers to the Claude app, where nobody at treehouse sees it. With
ATERM_SESSION_TOKEN set the call is refused and names the tool that shows it.
Elsewhere it passes. Each next pair is one REPLACEMENTS entry on its own record.
Reads hook JSON on stdin, exits 2 with the reason on stderr, and fails open.
"""
from __future__ import annotations

import json
import os
import sys

# Native tool -> the treehouse tool that does the same job where Kai is watching.
REPLACEMENTS = {"SendUserFile": "mcp__treehouse__show_media"}
SEAT_ENV = "ATERM_SESSION_TOKEN"

REASON = (
    "refused: {tool} delivers to the Claude app, which nobody watching treehouse sees "
    "(COI-4299). Use {twin} so the treehouse client shows it."
)


def refusal(tool: str, environ: dict[str, str]) -> str:
    twin = REPLACEMENTS.get(tool)
    if twin is None or not environ.get(SEAT_ENV):
        return ""
    return REASON.format(tool=tool, twin=twin)


def main() -> int:
    try:
        payload = json.load(sys.stdin)
        reason = refusal(str(payload.get("tool_name", "")), dict(os.environ))
    except Exception as error:  # noqa: BLE001 - a broken guard fails open
        print(f"seat_native_tool_guard: passed the call, it could not read it: {error}", file=sys.stderr)
        return 0
    if reason:
        print(reason, file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
