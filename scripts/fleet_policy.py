"""The fleet base policy every seat holds, one row per harness in its own shape.

An empty row is a harness with no writer yet, and listing it keeps the gap visible.
"""
from __future__ import annotations

HARNESSES = ("claude", "goose", "codex", "opencode")

# effortLevel is deliberately absent: operator-local preference, not a fleet
# guardrail. Reasoning in docs/native-claude-credentials.md.
CLAUDE = {
    "settings": {
        "autoMemoryEnabled": False,
        # The env var CLAUDE_CODE_NO_FLICKER outranks this key, so a host whose
        # terminal cannot take the alternate screen opts out in ~/.shellrc.local.
        "tui": "fullscreen",
    },
    "denied_mcp_servers": [{"serverName": "claude-in-chrome"}],
    "denied_permissions": ["Edit(**/.claude/projects/**/memory/**)"],
}

FLEET_POLICY: dict[str, dict] = {
    "claude": CLAUDE,
    "goose": {},
    "codex": {},
    "opencode": {},
}


def harnesses_without_policy() -> list[str]:
    return [name for name in HARNESSES if not FLEET_POLICY.get(name)]
