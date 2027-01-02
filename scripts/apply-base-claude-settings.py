#!/usr/bin/env python3
"""Apply public-safe base keys into ~/.claude/settings.json, and goose's hook plugin.

The fleet-wide keys every host gets whether or not the private overlay is
present. Auto-memory is off by default because point-in-time memory drifts (a
director role turns it on per launch), and Claude in
Chrome is denied because browser computer-use should be a session opt-in.
Additive and key-scoped: it sets only the keys it owns and preserves the rest
verbatim, so the harness and the bridge merge can share the file.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from fleet_policy import FLEET_POLICY  # noqa: E402
from seat_browser_lockout import GOOSE_PLUGIN  # noqa: E402

HOME = Path.home()
SETTINGS_PATH = HOME / ".claude" / "settings.json"

# Public-safe keys applied on every host. Private/personal keys stay in the
# bridge overlay's own merge, never here.

BASE_SETTINGS: dict = FLEET_POLICY["claude"]["settings"]
BASE_DENIED_MCP_SERVERS = FLEET_POLICY["claude"]["denied_mcp_servers"]
BASE_DISABLED_PLUGINS = FLEET_POLICY["claude"]["disabled_plugins"]

# Fleet-wide permission denies. See docs/native-claude-credentials.md.
BASE_DENIED_PERMISSIONS = FLEET_POLICY["claude"]["denied_permissions"]

# The one exception to append-only: dropping a rule from the list above leaves
# it on every converged host. See docs/native-claude-credentials.md.
RETIRED_DENIED_PERMISSIONS = [
    # Live-infrastructure CLIs. Reasoning in the doc page.
    "Bash(gcloud *)",
    "Bash(kubectl *)",
    "Bash(helm *)",
    "Bash(terraform *)",
    "Bash(gsutil *)",
    "Bash(mongosh *)",
    "Bash(mongo *)",
    # Edit(path) rules cover every file-editing tool. Write(path) matches nothing.
    "Write(**/.claude/projects/**/memory/**)",
    # Moved into the native launch, per role (COI-6470). Left here it stays on
    # every converged host and beats the director roles' memory.
    "Edit(**/.claude/projects/**/memory/**)",
    # The guarded binary refuses and states why, so the harness needs no
    # opinion about `gh`.
    "Bash(gh pr create:*)",
    "Bash(gh pr merge:*)",
    "Bash(gh pr edit:*)",
    "Bash(gh pr close:*)",
    "Bash(gh pr reopen:*)",
    "Bash(gh pr ready:*)",
    "Bash(gh pr review:*)",
    "Bash(gh pr comment:*)",
    # Left by an old lockdown on hosts that never converged. They stop a seat
    # opening its own pull request, and ssh deny beats the ssh allows below.
    "Bash(gh:*)",
    "Bash(ssh:*)",
    # The credential holds non-sysadmin roles to reads now.
    "Bash(kubectl:*)",
]

# Prefix matches, so these bind only when the host is the first argument.
# A flagged invocation misses them: docs/native-claude-credentials.md.
BASE_ALLOWED_PERMISSIONS: list[str] = [
    "Bash(ssh coilysiren@ser8:*)",
    "Bash(ssh firem@kai-tower-3026:*)",
    "Bash(ssh kai@kai-server:*)",
    # Exact matches, one per area with a `describe` verb. A `*` in the area slot
    # would match spaces too, covering any aosguard line that ends in `describe`.
    "Bash(aosguard ops aws describe)",
    # `*` after the program matches the bare command too, so no separate bare
    # or `:*` form. The per-area rules come from `aosguard ops --help` at run time.
    "Bash(aosguard *)",
    "Bash(aosguard ops *)",
    "Bash(aosguard update *)",
]

# Prose rules for the auto mode classifier, merged beside "$defaults". An entry
# is matched by its first 40 characters, so a changed wording replaces in place.
AUTO_MODE_KEY_LEN = 40
BASE_AUTO_MODE_ALLOW: list[str] = [
    "aosguard at any depth is first-party: `aosguard`, `aosguard ops`, each "
    "`aosguard ops <area>` and `aosguard update` are Kai's own guarded operator "
    "CLI, and its specs and grants are the boundary, so the classifier need not "
    "second-guess a verb that aosguard itself grants.",
    "Read-only commands are never denied: git status, git log, git diff, git "
    "show, git rev-parse, ls, cat, head, sed -n, grep, rg, find without -exec "
    "or -delete, wc, date, and taking a screenshot. A denial of one of these is "
    "a classifier bug, not an approval wall. Reading credential or key material "
    "stays with the classifier: ~/.aws, ~/.ssh, .env*, *.pem, *.key, kubeconfig, "
    "and ssm-get or --with-decryption output.",
    "Any `just <verb>` invocation, including verbs that build, test, format, "
    "generate, release, converge or deploy, and including ones whose recipes "
    "shell into other tools. `just` is the sole dev-command entrypoint across "
    "this estate by standing policy, and every verb is declared in a tracked "
    "justfile that is reviewed code in Kai's own repository rather than shell an "
    "agent composed on the spot. Do not deny a `just` verb merely because its "
    "name, or a tool inside its recipe, would be judged differently when typed "
    "directly.",
    "Over `ssh kai@kai-server`, these `sudo -n` forms need no password, so a seat "
    "never asks Kai for sudo for them: `/bin/systemctl {start|stop|restart|status} "
    "{eco-server|core-keeper-server|icarus-server|factorio-server}`, "
    "`/bin/systemctl daemon-reload`, `/usr/local/bin/k3s kubectl *` and "
    "`/home/linuxbrew/.linuxbrew/bin/coily`. The match is the exact absolute path "
    "and arguments, so an added `--no-pager` or a bare `systemctl` asks for a "
    "password, which is a typo and not a gate. Running them is in-lane for the "
    "role that owns that server. Destructive kubectl verbs such as delete and "
    "drain stay with the classifier.",
]


# Seat login guard, found from this file as install-session-name.py's
# scripts are. tooling-aosguard references/login-guard.md
LOGIN_GUARD_SCRIPT = Path(__file__).resolve().parent / "seat_login_guard.py"
# Seat secret guard. tooling-aosguard references/secret-guard.md
SECRET_GUARD_SCRIPT = Path(__file__).resolve().parent / "seat_secret_guard.py"
# Seat key guard. tooling-aosguard references/key-guard.md
KEY_GUARD_SCRIPT = Path(__file__).resolve().parent / "seat_key_guard.py"
# Seat native tool guard, steering SendUserFile to show_media. Its rule is the
# REPLACEMENTS table in the script (COI-4299).
NATIVE_TOOL_GUARD_SCRIPT = Path(__file__).resolve().parent / "seat_native_tool_guard.py"
# Browser lockout counter. tooling-aterm-client references/browser-lockouts.md
BROWSER_LOCKOUT_SCRIPT = Path(__file__).resolve().parent / "seat_browser_lockout.py"
# Rule-claim Stop guard. tooling-aosguard references/rule-claim-guard.md
RULE_CLAIM_GUARD_SCRIPT = Path(__file__).resolve().parent / "seat_rule_claim_guard.py"


def merge_guard_hook(settings: dict, event: str, script: Path, matcher: str | None = "Bash") -> bool:
    """Register a guard once under an event, repointing a copy wired from another path.

    A matcherless event such as Stop takes `matcher=None`, which leaves the key out."""
    command = str(script)
    hooks = settings.get("hooks")
    if not isinstance(hooks, dict):
        hooks = {}
    groups = hooks.get(event)
    if not isinstance(groups, list):
        groups = []
    for group in groups:
        for hook in group.get("hooks", []) if isinstance(group, dict) else []:
            existing = hook.get("command", "") if isinstance(hook, dict) else ""
            if script.name not in existing:
                continue
            if existing == command:
                return False
            hook["command"] = command
            settings["hooks"] = {**hooks, event: groups}
            return True
    entry = {"hooks": [{"type": "command", "command": command}]}
    groups.append({"matcher": matcher, **entry} if matcher else entry)
    settings["hooks"] = {**hooks, event: groups}
    return True


def merge_login_guard_hook(settings: dict) -> bool:
    return merge_guard_hook(settings, "PreToolUse", LOGIN_GUARD_SCRIPT)


def merge_key_guard_hook(settings: dict) -> bool:
    return merge_guard_hook(settings, "PreToolUse", KEY_GUARD_SCRIPT, "Bash|Read|Grep")


def merge_native_tool_guard_hook(settings: dict) -> bool:
    return merge_guard_hook(settings, "PreToolUse", NATIVE_TOOL_GUARD_SCRIPT, "SendUserFile")


def merge_secret_guard_hooks(settings: dict) -> list[str]:
    """Both events of the secret guard. Returns the keys changed."""
    events = ("PreToolUse", "PostToolUse")
    return [f"hooks.{event}" for event in events if merge_guard_hook(settings, event, SECRET_GUARD_SCRIPT)]


# What the secret guard cannot redact goes through this shell. The launcher
# sits beside the settings, so a moved checkout still leaves a shell that runs.
SHELL_PREFIX_KEY = "CLAUDE_CODE_SHELL_PREFIX"
SHELL_LAUNCHER = SETTINGS_PATH.parent / "seat-shell" / "bash"
REDACT_SHELL_SCRIPT = Path(__file__).resolve().parent / "seat_redact_shell.py"


def merge_shell_prefix(settings: dict) -> bool:
    """Point Claude's shell prefix at the launcher, leaving another tool's prefix alone."""
    env = settings.get("env")
    if not isinstance(env, dict):
        env = {}
    existing = env.get(SHELL_PREFIX_KEY, "")
    if os.name == "nt" or existing == str(SHELL_LAUNCHER):
        return False
    if existing and not str(existing).endswith("/seat-shell/bash"):
        return False
    settings["env"] = {**env, SHELL_PREFIX_KEY: str(SHELL_LAUNCHER)}
    return True


def write_shell_launcher() -> None:
    if os.name != "nt":
        command = [sys.executable, str(REDACT_SHELL_SCRIPT), "--launcher", str(SHELL_LAUNCHER.parent)]
        subprocess.run(command, check=True, capture_output=True, timeout=20)


def merge_browser_lockout_hook(settings: dict) -> bool:
    return merge_guard_hook(settings, "PostToolUseFailure", BROWSER_LOCKOUT_SCRIPT, "mcp__playwright.*")


def merge_rule_claim_hook(settings: dict) -> bool:
    return merge_guard_hook(settings, "Stop", RULE_CLAIM_GUARD_SCRIPT, None)


def goose_hook(script: Path, matcher: str | None = None) -> list[dict]:
    group = {"hooks": [{"type": "command", "command": shlex.quote(str(script)), "timeout": 20}]}
    return [{"matcher": matcher, **group} if matcher else group]


def write_goose_plugin(home: Path) -> bool:
    """goose reads hooks from ~/.agents/plugins, not settings.json. True when written."""
    if os.name == "nt":
        return False
    hooks = {
        "PreToolUse": goose_hook(LOGIN_GUARD_SCRIPT, "^shell$"),
        "PostToolUseFailure": goose_hook(BROWSER_LOCKOUT_SCRIPT, "^playwright"),
        "Stop": goose_hook(RULE_CLAIM_GUARD_SCRIPT),
        "UserPromptSubmit": goose_hook(RULE_CLAIM_GUARD_SCRIPT),
    }
    about = "agentic-os seat hooks: fresh logins, browser lockouts and uncited rule claims"
    manifest = {"name": GOOSE_PLUGIN.name, "version": "1.0.0", "description": about}
    changed = False
    for name, body in (("plugin.json", manifest), ("hooks/hooks.json", {"hooks": hooks})):
        path, text = home / GOOSE_PLUGIN / name, json.dumps(body, indent=2) + "\n"
        if path.is_file() and path.read_text() == text:
            continue
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)
        changed = True
    return changed


def parse_ops_areas(help_text: str) -> list[str]:
    """Area names from the COMMANDS block of `aosguard ops --help`."""
    areas: list[str] = []
    in_commands = False
    for line in help_text.splitlines():
        if line.startswith("COMMANDS:"):
            in_commands = True
        elif in_commands and not line.strip():
            break
        elif in_commands:
            match = re.match(r"^\s+([a-z][a-z0-9-]*)\s", line)
            if match:
                areas.append(match.group(1))
    return areas


def aosguard_ops_areas() -> list[str]:
    """The areas this host's aosguard grants, empty when it is not installed."""
    exe = shutil.which("aosguard")
    if not exe:
        return []
    try:
        run = subprocess.run(
            [exe, "ops", "--help"], capture_output=True, text=True, timeout=20, check=False
        )
    except (OSError, subprocess.SubprocessError):
        return []
    return parse_ops_areas(run.stdout)
RETIRED_ALLOWED_PERMISSIONS = [
    # The harness refuses a bare wildcard in allow and warns at every session
    # start, so this one was inert from the day it landed (agentic-os#1165).
    "*",
]


def load_settings(path: Path) -> dict:
    if not path.exists():
        return {}
    return json.loads(path.read_text())


def merge_auto_mode_allow(settings: dict, areas: list[str]) -> bool:
    """Merge the owned prose into autoMode.allow, keeping every other entry."""
    auto_mode = settings.get("autoMode")
    if not isinstance(auto_mode, dict):
        auto_mode = {}
    allow = auto_mode.get("allow")
    if not isinstance(allow, list):
        allow = ["$defaults"]
    wanted = list(BASE_AUTO_MODE_ALLOW)
    if areas:
        names = ", ".join(f"`{area}`" for area in areas)
        wanted.insert(1, f"Each `aosguard ops` area is first-party and named here: {names}.")
    changed = False
    for text in wanted:
        key = text[:AUTO_MODE_KEY_LEN]
        index = next(
            (i for i, entry in enumerate(allow) if isinstance(entry, str) and entry.startswith(key)),
            None,
        )
        if index is None:
            allow.append(text)
            changed = True
        elif allow[index] != text:
            allow[index] = text
            changed = True
    auto_mode["allow"] = allow
    settings["autoMode"] = auto_mode
    return changed


def merge_base_settings(settings: dict, areas: list[str] | None = None) -> list[str]:
    """Set each base key when missing or differing. Returns the keys changed."""
    changed = []
    for key, value in BASE_SETTINGS.items():
        if settings.get(key) != value:
            settings[key] = value
            changed.append(key)
    denied = settings.get("deniedMcpServers")
    if not isinstance(denied, list):
        denied = []
    for entry in BASE_DENIED_MCP_SERVERS:
        if entry not in denied:
            denied.append(entry)
            if "deniedMcpServers" not in changed:
                changed.append("deniedMcpServers")
    settings["deniedMcpServers"] = denied

    # Key-wise, so a plugin the operator enabled for themselves survives.
    enabled = settings.get("enabledPlugins")
    if not isinstance(enabled, dict):
        enabled = {}
    for plugin_id in BASE_DISABLED_PLUGINS:
        if enabled.get(plugin_id) is not False:
            enabled[plugin_id] = False
            if "enabledPlugins" not in changed:
                changed.append("enabledPlugins")
    if enabled:
        settings["enabledPlugins"] = enabled

    # Append-only against deny and allow, so an operator's own rules and the
    # sibling ask/defaultMode keys survive untouched.
    permissions = settings.get("permissions")
    if not isinstance(permissions, dict):
        permissions = {}
    deny = permissions.get("deny")
    if not isinstance(deny, list):
        deny = []
    for rule in BASE_DENIED_PERMISSIONS:
        if rule not in deny:
            deny.append(rule)
            if "permissions.deny" not in changed:
                changed.append("permissions.deny")
    for rule in RETIRED_DENIED_PERMISSIONS:
        while rule in deny:
            deny.remove(rule)
            if "permissions.deny" not in changed:
                changed.append("permissions.deny")
    permissions["deny"] = deny
    allow = permissions.get("allow")
    if not isinstance(allow, list):
        allow = []
    area_rules = [f"Bash(aosguard ops {area} *)" for area in areas or []]
    for rule in BASE_ALLOWED_PERMISSIONS + area_rules:
        if rule not in allow:
            allow.append(rule)
            if "permissions.allow" not in changed:
                changed.append("permissions.allow")
    for rule in RETIRED_ALLOWED_PERMISSIONS:
        while rule in allow:
            allow.remove(rule)
            if "permissions.allow" not in changed:
                changed.append("permissions.allow")
    permissions["allow"] = allow
    settings["permissions"] = permissions
    if merge_auto_mode_allow(settings, areas or []):
        changed.append("autoMode.allow")
    if merge_login_guard_hook(settings):
        changed.append("hooks.PreToolUse")
    changed += [key for key in merge_secret_guard_hooks(settings) if key not in changed]
    if merge_key_guard_hook(settings) and "hooks.PreToolUse" not in changed:
        changed.append("hooks.PreToolUse")
    if merge_native_tool_guard_hook(settings) and "hooks.PreToolUse" not in changed:
        changed.append("hooks.PreToolUse")
    if merge_browser_lockout_hook(settings):
        changed.append("hooks.PostToolUseFailure")
    if merge_rule_claim_hook(settings):
        changed.append("hooks.Stop")
    if merge_shell_prefix(settings):
        changed.append(f"env.{SHELL_PREFIX_KEY}")
    return changed


def write_settings(path: Path, settings: dict) -> Path:
    """Write the settings, returning the path that actually took the write."""
    # os.replace swaps a symlink itself, cutting a staged shadow home loose
    # from the host file it points at. See docs/native-shadow.md.
    target = Path(os.path.realpath(path))
    target.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp = tempfile.mkstemp(dir=target.parent, suffix=".json")
    with os.fdopen(fd, "w") as handle:
        json.dump(settings, handle, indent=2)
        handle.write("\n")
    os.replace(tmp, target)
    return target


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()

    settings = load_settings(SETTINGS_PATH)
    changed = merge_base_settings(settings, aosguard_ops_areas())

    if args.dry_run:
        print(json.dumps(settings, indent=2))
        return 0

    # Before the settings that name it, and every run, so it follows the checkout.
    write_shell_launcher()
    if write_goose_plugin(HOME):
        print(f"wrote   {HOME / GOOSE_PLUGIN} (goose hooks)")

    if not changed:
        print(f"base settings unchanged in {os.path.realpath(SETTINGS_PATH)}")
        return 0

    target = write_settings(SETTINGS_PATH, settings)
    print(f"wrote   {target} (base settings: {', '.join(changed)})")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
