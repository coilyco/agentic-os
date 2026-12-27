"""Behavior tests for the session-name installer."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path


ROOT = Path(__file__).resolve().parent.parent
INSTALLER = ROOT / "scripts" / "install-session-name.py"


def _load_installer():
    spec = importlib.util.spec_from_file_location("install_session_name", INSTALLER)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def test_installer_removes_a_status_line_it_wrote(tmp_path: Path) -> None:
    installer = _load_installer()
    for command in (
        "/opt/agentic-os/statusline.sh",
        "/old/docker/dev-base/statusline.sh",
        "/old/agent-name.sh statusline",
        "",
    ):
        settings = {"theme": "dark", "statusLine": {"type": "command", "command": command}}
        assert installer.remove_statusline(settings)
        assert settings == {"theme": "dark"}
    assert not installer.remove_statusline(settings)


def test_installer_keeps_a_status_line_the_operator_set(capsys) -> None:
    installer = _load_installer()
    custom = {"statusLine": {"type": "command", "command": "my-status"}}
    assert not installer.remove_statusline(custom)
    assert custom["statusLine"]["command"] == "my-status"
    assert "not removing" in capsys.readouterr().out


def test_installer_repoints_a_retired_sessionstart_hook() -> None:
    # A host converged before agent-name.sh was deleted still has it
    # registered. Skipping it would leave a missing script wired forever.
    installer = _load_installer()
    settings = {
        "hooks": {
            "SessionStart": [
                {
                    "matcher": "startup|resume|clear",
                    "hooks": [
                        {"type": "command", "command": "/old/agent-name.sh sessionstart"}
                    ],
                }
            ]
        }
    }
    assert installer.merge_sessionstart_hook(settings)
    wired = settings["hooks"]["SessionStart"][0]["hooks"][0]["command"]
    assert wired == installer.SESSIONSTART_CMD
    assert "agent-name.sh" not in wired
    assert not installer.merge_sessionstart_hook(settings)


def test_installer_leaves_a_foreign_sessionstart_hook_alone() -> None:
    installer = _load_installer()
    settings = {
        "hooks": {
            "SessionStart": [
                {"matcher": "startup", "hooks": [{"type": "command", "command": "mine"}]}
            ]
        }
    }
    assert installer.merge_sessionstart_hook(settings)
    commands = [
        hook["command"]
        for group in settings["hooks"]["SessionStart"]
        for hook in group["hooks"]
    ]
    assert "mine" in commands
    assert installer.SESSIONSTART_CMD in commands


def test_installer_writes_through_a_symlinked_settings_file(tmp_path: Path) -> None:
    module = _load_installer()
    host = tmp_path / "host"
    host.mkdir()
    host_settings = host / "settings.json"
    host_settings.write_text('{"theme": "dark"}\n')
    session = tmp_path / "session"
    session.mkdir()
    link = session / "settings.json"
    link.symlink_to(host_settings)

    target = module.write_settings(link, {"theme": "light"})

    assert link.is_symlink()
    assert target == host_settings.resolve()
    assert json.loads(host_settings.read_text()) == {"theme": "light"}
