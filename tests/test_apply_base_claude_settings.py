"""Tests for the public-safe Claude Code base settings merge."""

from __future__ import annotations

import importlib.util
import json
import os
from pathlib import Path

import pytest


SCRIPT = Path(__file__).parents[1] / "scripts" / "apply-base-claude-settings.py"
SPEC = importlib.util.spec_from_file_location("apply_base_claude_settings", SCRIPT)
assert SPEC and SPEC.loader
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


def test_base_settings_disable_memory_and_chrome_without_losing_local_denies() -> None:
    settings = {
        "theme": "dark",
        "deniedMcpServers": [{"serverName": "local-browser"}],
    }

    changed = MODULE.merge_base_settings(settings)

    assert settings["autoMemoryEnabled"] is False
    assert settings["tui"] == "fullscreen"
    assert settings["theme"] == "dark"
    assert settings["deniedMcpServers"] == [
        {"serverName": "local-browser"},
        {"serverName": "claude-in-chrome"},
    ]
    assert set(changed) == {
        "autoMemoryEnabled",
        "tui",
        "deniedMcpServers",
        "enabledPlugins",
        "permissions.deny",
        "permissions.allow",
        "autoMode.allow",
        "hooks.PreToolUse",
        "hooks.PostToolUse",
        "hooks.PostToolUseFailure",
        "hooks.Stop",
        "env.CLAUDE_CODE_SHELL_PREFIX",
    }
    assert MODULE.merge_base_settings(settings) == []


def test_the_easel_builtin_goes_off_beside_a_plugin_the_operator_enabled() -> None:
    settings = {"enabledPlugins": {"mine@local": True, "cc-plugin-easel@builtin": True}}

    changed = MODULE.merge_base_settings(settings)

    assert settings["enabledPlugins"] == {"mine@local": True, "cc-plugin-easel@builtin": False}
    assert "enabledPlugins" in changed
    assert "enabledPlugins" not in MODULE.merge_base_settings(settings)


def test_the_retired_github_rules_come_back_off_a_converged_host() -> None:
    """Append-only is the trap: a rule dropped from BASE_ alone stays forever."""
    settings = {"permissions": {"deny": list(MODULE.RETIRED_DENIED_PERMISSIONS)}}

    MODULE.merge_base_settings(settings)

    assert not [r for r in settings["permissions"]["deny"] if "gh pr " in r]
    assert not [r for r in MODULE.BASE_DENIED_PERMISSIONS if "gh " in r]


def test_permission_rules_append_without_touching_sibling_permission_keys() -> None:
    settings = {
        "permissions": {
            "allow": ["Bash(coily:*)"],
            "deny": ["Bash(rm -rf /*)"],
            "defaultMode": "auto",
        },
    }

    MODULE.merge_base_settings(settings)

    permissions = settings["permissions"]
    assert permissions["allow"][0] == "Bash(coily:*)"
    assert permissions["allow"][1:] == MODULE.BASE_ALLOWED_PERMISSIONS
    assert permissions["defaultMode"] == "auto"
    assert permissions["deny"][0] == "Bash(rm -rf /*)"
    assert permissions["deny"][1:] == MODULE.BASE_DENIED_PERMISSIONS
    assert "Edit(**/.claude/projects/**/memory/**)" in permissions["deny"]


def test_an_old_lockdown_stops_blocking_the_pr_lane_and_ssh() -> None:
    """A deny beats an allow and survives bypass mode, so these strand a seat."""
    settings = {"permissions": {"deny": ["Bash(gh:*)", "Bash(ssh:*)", "Bash(kubectl:*)"]}}

    MODULE.merge_base_settings(settings)

    deny = settings["permissions"]["deny"]
    assert "Bash(gh:*)" not in deny
    assert "Bash(ssh:*)" not in deny
    assert "Bash(kubectl:*)" not in deny
    assert "Bash(ssh kai@kai-server:*)" in settings["permissions"]["allow"]


def test_a_retired_deny_is_removed_from_a_converged_host() -> None:
    """Dropping a rule from the base list only stops re-adding it. Retiring is
    what clears it from every host that already has it."""
    settings = {"permissions": {"deny": ["Bash(kubectl *)", "Bash(rm -rf /*)"]}}

    changed = MODULE.merge_base_settings(settings)

    assert "Bash(kubectl *)" not in settings["permissions"]["deny"]
    assert "Bash(rm -rf /*)" in settings["permissions"]["deny"]
    assert "permissions.deny" in changed


def test_permission_rules_are_created_when_the_key_is_absent() -> None:
    settings: dict = {}

    changed = MODULE.merge_base_settings(settings)

    assert settings["permissions"]["deny"] == MODULE.BASE_DENIED_PERMISSIONS
    assert settings["permissions"]["allow"] == MODULE.BASE_ALLOWED_PERMISSIONS
    assert "permissions.deny" in changed
    assert "permissions.allow" in changed
    assert MODULE.merge_base_settings(settings) == []


def test_retired_permission_rules_are_pruned_from_an_already_converged_host() -> None:
    settings = {
        "permissions": {
            "deny": [
                "Write(**/.claude/projects/**/memory/**)",
                "Edit(**/.claude/projects/**/memory/**)",
                "Bash(rm -rf /*)",
            ],
        },
    }

    changed = MODULE.merge_base_settings(settings)

    deny = settings["permissions"]["deny"]
    assert "Write(**/.claude/projects/**/memory/**)" not in deny
    assert "Edit(**/.claude/projects/**/memory/**)" in deny
    assert "Bash(rm -rf /*)" in deny
    assert "permissions.deny" in changed
    assert MODULE.merge_base_settings(settings) == []


def test_retired_allow_rules_are_pruned_from_an_already_converged_host() -> None:
    settings = {
        "permissions": {
            "allow": ["Bash(coily:*)", "*", "Agent"],
        },
    }

    changed = MODULE.merge_base_settings(settings)

    assert settings["permissions"]["allow"] == [
        "Bash(coily:*)",
        "Agent",
    ] + MODULE.BASE_ALLOWED_PERMISSIONS
    assert "permissions.allow" in changed
    assert MODULE.merge_base_settings(settings) == []


def test_no_retired_rule_is_also_a_live_rule() -> None:
    assert not set(MODULE.RETIRED_DENIED_PERMISSIONS) & set(MODULE.BASE_DENIED_PERMISSIONS)
    assert not set(MODULE.RETIRED_ALLOWED_PERMISSIONS) & set(MODULE.BASE_ALLOWED_PERMISSIONS)


OPS_HELP = """NAME:
   aosguard ops - ops operations

COMMANDS:
   aws    guarded verbs (exec dialect)
   helm          spec-driven verbs
   help, h          Shows a list of commands

OPTIONS:
   --help, -h  show help
"""


def test_areas_come_from_the_commands_block_of_the_help_text() -> None:
    assert MODULE.parse_ops_areas(OPS_HELP) == ["aws", "helm"]
    assert MODULE.parse_ops_areas("") == []


def test_each_area_gets_an_allow_rule_and_the_prose_names_it() -> None:
    settings: dict = {}
    changed = MODULE.merge_base_settings(settings, ["aws", "helm"])
    allow = settings["permissions"]["allow"]
    assert "Bash(aosguard ops helm *)" in allow
    assert "Bash(aosguard ops aws *)" in allow
    assert "Bash(*)" not in allow
    assert "autoMode.allow" in changed
    prose = settings["autoMode"]["allow"]
    assert prose[0] == "$defaults"
    assert any("`helm`" in entry for entry in prose)
    assert MODULE.merge_base_settings(settings, ["aws", "helm"]) == []


def test_auto_mode_prose_merges_beside_hand_added_entries() -> None:
    settings = {"autoMode": {"allow": ["$defaults", "a hand-written rule"], "environment": ["x"]}}
    MODULE.merge_base_settings(settings, ["helm"])
    assert settings["autoMode"]["allow"][:2] == ["$defaults", "a hand-written rule"]
    assert settings["autoMode"]["environment"] == ["x"]


def test_a_new_area_replaces_the_area_entry_instead_of_adding_a_second() -> None:
    settings: dict = {}
    MODULE.merge_base_settings(settings, ["helm"])
    MODULE.merge_base_settings(settings, ["helm", "redis"])
    named = [e for e in settings["autoMode"]["allow"] if e.startswith("Each `aosguard ops` area")]
    assert len(named) == 1 and "`redis`" in named[0]


def test_the_read_only_rule_merges_with_its_credential_exception_in_place() -> None:
    older = MODULE.BASE_AUTO_MODE_ALLOW[1].split(" Reading credential")[0]
    settings = {"autoMode": {"allow": ["$defaults", older]}}
    MODULE.merge_base_settings(settings)
    merged = [e for e in settings["autoMode"]["allow"] if e.startswith(older[:40])]
    assert len(merged) == 1
    assert "stays with the classifier" in merged[0]


def test_a_hand_added_copy_of_an_owned_rule_is_adopted_not_duplicated() -> None:
    settings = {"autoMode": {"allow": ["$defaults", MODULE.BASE_AUTO_MODE_ALLOW[-1]]}}
    MODULE.merge_base_settings(settings)
    assert settings["autoMode"]["allow"].count(MODULE.BASE_AUTO_MODE_ALLOW[-1]) == 1


def test_write_follows_a_symlink_instead_of_replacing_it(tmp_path) -> None:
    host = tmp_path / "host"
    host.mkdir()
    host_settings = host / "settings.json"
    host_settings.write_text('{"theme": "dark"}\n')
    session = tmp_path / "session"
    session.mkdir()
    link = session / "settings.json"
    link.symlink_to(host_settings)

    target = MODULE.write_settings(link, {"theme": "light"})

    assert link.is_symlink()
    assert target == host_settings.resolve()
    assert json.loads(host_settings.read_text()) == {"theme": "light"}


def test_write_creates_a_plain_file_when_the_path_is_not_a_link(tmp_path) -> None:
    path = tmp_path / "nested" / "settings.json"

    target = MODULE.write_settings(path, {"theme": "dark"})

    assert target == path
    assert not path.is_symlink()
    assert json.loads(path.read_text()) == {"theme": "dark"}


def test_ssh_to_kai_server_is_allowed_once_and_survives_a_second_run() -> None:
    settings: dict = {}
    MODULE.merge_base_settings(settings)
    rules = [r for r in settings["permissions"]["allow"] if r.startswith("Bash(ssh kai@kai-server")]
    assert len(rules) == 1
    assert MODULE.merge_base_settings(settings) == []


def test_the_sudo_prose_names_exact_forms_and_keeps_destructive_kubectl_with_the_classifier() -> None:
    settings: dict = {}
    MODULE.merge_base_settings(settings)
    prose = [e for e in settings["autoMode"]["allow"] if "ssh kai@kai-server" in e]
    assert len(prose) == 1
    assert "/bin/systemctl {start|stop|restart|status}" in prose[0]
    assert "delete and drain stay with the classifier" in prose[0]
    assert "sudo *" not in prose[0]


def test_the_sudo_prose_replaces_a_reworded_copy_in_place() -> None:
    owned = [e for e in MODULE.BASE_AUTO_MODE_ALLOW if "ssh kai@kai-server" in e][0]
    older = owned[: MODULE.AUTO_MODE_KEY_LEN] + " an older wording."
    settings = {"autoMode": {"allow": ["$defaults", older]}}
    MODULE.merge_base_settings(settings)
    merged = [e for e in settings["autoMode"]["allow"] if e.startswith(older[: MODULE.AUTO_MODE_KEY_LEN])]
    assert merged == [owned]


def guard_commands(settings: dict) -> list[str]:
    return [
        hook["command"]
        for group in settings["hooks"]["PreToolUse"]
        for hook in group["hooks"]
        if "seat_login_guard.py" in hook["command"]
    ]


def test_the_login_guard_is_wired_once_beside_a_hook_already_there() -> None:
    attribution = {"matcher": "Bash", "hooks": [{"type": "command", "command": "/x/attribution.py hook claude"}]}
    settings = {"hooks": {"PreToolUse": [attribution], "Stop": [{"hooks": []}]}}

    assert MODULE.merge_login_guard_hook(settings) is True
    assert MODULE.merge_login_guard_hook(settings) is False

    assert settings["hooks"]["PreToolUse"][0] == attribution
    assert settings["hooks"]["Stop"] == [{"hooks": []}]
    assert guard_commands(settings) == [str(MODULE.LOGIN_GUARD_SCRIPT)]
    assert Path(guard_commands(settings)[0]).is_file()


def test_a_login_guard_wired_from_another_checkout_is_repointed_not_duplicated() -> None:
    old = "/old/checkout/scripts/seat_login_guard.py"
    settings = {"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": old}]}]}}

    assert MODULE.merge_login_guard_hook(settings) is True

    assert guard_commands(settings) == [str(MODULE.LOGIN_GUARD_SCRIPT)]


def test_the_secret_guard_is_wired_on_both_events_once() -> None:
    settings: dict = {}

    assert MODULE.merge_secret_guard_hooks(settings) == ["hooks.PreToolUse", "hooks.PostToolUse"]
    assert MODULE.merge_secret_guard_hooks(settings) == []

    for event in ("PreToolUse", "PostToolUse"):
        [group] = settings["hooks"][event]
        assert group["matcher"] == "Bash"
        assert Path(group["hooks"][0]["command"]).is_file()


def test_the_rule_claim_guard_is_wired_once_on_stop_without_a_matcher() -> None:
    other = {"hooks": [{"type": "command", "command": "/x/other-stop.sh"}]}
    settings = {"hooks": {"Stop": [other]}}

    assert MODULE.merge_rule_claim_hook(settings) is True
    assert MODULE.merge_rule_claim_hook(settings) is False

    assert settings["hooks"]["Stop"][0] == other
    [wired] = settings["hooks"]["Stop"][1:]
    assert "matcher" not in wired
    assert wired["hooks"] == [{"type": "command", "command": str(MODULE.RULE_CLAIM_GUARD_SCRIPT)}]
    assert Path(MODULE.RULE_CLAIM_GUARD_SCRIPT).is_file()


def test_a_rule_claim_guard_wired_from_another_checkout_is_repointed() -> None:
    old = "/old/checkout/scripts/seat_rule_claim_guard.py"
    settings = {"hooks": {"Stop": [{"hooks": [{"type": "command", "command": old}]}]}}

    assert MODULE.merge_rule_claim_hook(settings) is True
    assert [h["command"] for g in settings["hooks"]["Stop"] for h in g["hooks"]] == [
        str(MODULE.RULE_CLAIM_GUARD_SCRIPT)
    ]


def test_the_lockout_counter_is_wired_once_on_playwright_failures() -> None:
    settings: dict = {}

    assert "hooks.PostToolUseFailure" in MODULE.merge_base_settings(settings)
    assert MODULE.merge_browser_lockout_hook(settings) is False

    [group] = settings["hooks"]["PostToolUseFailure"]
    assert group["matcher"] == "mcp__playwright.*"
    assert Path(group["hooks"][0]["command"]).is_file()


def test_the_shell_prefix_is_set_once_and_leaves_another_tools_prefix() -> None:
    settings: dict = {"env": {"KEPT": "1"}}
    assert "env.CLAUDE_CODE_SHELL_PREFIX" in MODULE.merge_base_settings(settings)
    assert settings["env"] == {"KEPT": "1", "CLAUDE_CODE_SHELL_PREFIX": str(MODULE.SHELL_LAUNCHER)}
    assert "env.CLAUDE_CODE_SHELL_PREFIX" not in MODULE.merge_base_settings(settings)

    theirs = {"env": {"CLAUDE_CODE_SHELL_PREFIX": "/opt/audit.sh"}}
    assert not MODULE.merge_shell_prefix(theirs)
    assert theirs["env"]["CLAUDE_CODE_SHELL_PREFIX"] == "/opt/audit.sh"


@pytest.mark.skipif(os.name == "nt", reason="goose hooks are not written on Windows")
def test_the_goose_plugin_is_written_once_and_repointed(tmp_path: Path) -> None:
    hooks = tmp_path / MODULE.GOOSE_PLUGIN / "hooks" / "hooks.json"
    assert MODULE.write_goose_plugin(tmp_path)
    assert not MODULE.write_goose_plugin(tmp_path)

    written = hooks.read_text()
    guard = json.loads(written)["hooks"]["PreToolUse"][0]
    assert guard["matcher"] == "^shell$" and "seat_login_guard" in guard["hooks"][0]["command"]
    hooks.write_text(written.replace("seat_rule_claim_guard", "moved"))
    assert MODULE.write_goose_plugin(tmp_path)
    assert hooks.read_text() == written


def test_every_registered_hook_script_is_executable() -> None:
    # A bare-path hook that is not 0755 fails open with "permission denied" (COI-5834).
    settings: dict = {}
    MODULE.merge_base_settings(settings, [])
    commands = {
        hook["command"]
        for groups in settings["hooks"].values()
        for group in groups
        for hook in group["hooks"]
    }
    assert commands
    for command in commands:
        assert os.access(command.split()[0], os.X_OK), command
