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
    # Plugin ids written false under enabledPlugins. A builtin ships inside the
    # claude binary, so settings are the only switch (COI-5614).
    "disabled_plugins": ["cc-plugin-easel@builtin"],
    # The memory-path deny is per role, in the native launch (COI-6470). A host-global
    # one would beat the allow the director roles need.
    "denied_permissions": [],
}

# Keys as the infrastructure codex-config role writes them to ~/.codex/config.toml.
# Memories default off, so the pin holds if a release flips it.
CODEX = {
    "settings": {"features": {"memories": False}},
    "disabled_mcp_tools": {},
}

# The permission object the infrastructure opencode role renders into opencode.json.
# No memory store in OpenCode's docs, so only the Claude memory path is denied.
OPENCODE = {
    "permission": {"edit": {"**/.claude/projects/**/memory/**": "deny"}},
}

FLEET_POLICY: dict[str, dict] = {
    "claude": CLAUDE,
    "goose": {},
    "codex": CODEX,
    "opencode": OPENCODE,
}


def harnesses_without_policy() -> list[str]:
    return [name for name in HARNESSES if not FLEET_POLICY.get(name)]
