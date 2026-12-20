"""Tests for the ssh guard, Python stubs and the Go program (COI-5451).

Each case runs the installed stub in front of a fake ssh, scp and sftp. The fake
answers `-G` with the real client's resolution and otherwise only says it ran,
so nothing connects. Host and role names here are invented.
"""

from __future__ import annotations

import os
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
REAL_SSH = "/usr/bin/ssh"

pytestmark = pytest.mark.skipif(not os.access(REAL_SSH, os.X_OK), reason="no ssh client")

CONFIG = "role keeper\nrole warden\nhost box\nhost *.fleet.invalid\nhost 100.*\n"
ALIASES = "Host short\n  HostName box\n"
FAKE = """#!/bin/sh
if [ "${0##*/}" = ssh ] && [ "$1" = -G ]; then
    shift
    exec /usr/bin/ssh -F "$SSH_TEST_CONFIG" -G "$@"
fi
echo "RAN ${0##*/} $*"
cat
"""

REFUSED = [
    ["ssh", "box"],
    ["ssh", "me@box", "uptime"],
    ["ssh", "box.lan"],
    ["ssh", "node.fleet.invalid"],
    ["ssh", "100.64.0.1"],
    ["ssh", "short"],
    ["ssh", "-o", "HostName=box", "nickname"],
    ["ssh", "ssh://me@box:22"],
    ["ssh", "-J", "me@box:22", "elsewhere.invalid"],
    ["scp", "f", "me@box:/tmp/f"],
    ["scp", "-P", "22", "-r", "box:dir", "."],
    ["scp", "-J", "box", "f", "elsewhere.invalid:/tmp/f"],
    ["scp", "scp://box/f", "."],
    ["sftp", "box"],
    ["sftp", "-b", "cmds", "me@box:dir"],
]

ALLOWED = [
    ["ssh", "git@forge.invalid", "git-upload-pack 'o/r.git'"],
    ["ssh", "forge.invalid", "echo", "box"],
    ["ssh", "boxer"],
    ["scp", "box", "copy-of-box"],
    ["scp", "./box:f", "other"],
    ["scp", "-i", "box:key", "f", "forge.invalid:f"],
    ["sftp", "forge.invalid"],
]


@pytest.fixture
def seat(tmp_path, install_guards):
    """Run one call as a seat of a role, with the guard's config in its HOME."""
    shims, fake, home = tmp_path / "shims", tmp_path / "bin", tmp_path / "home"
    install_guards(shims)
    fake.mkdir()
    for tool in ("ssh", "scp", "sftp"):
        (fake / tool).write_text(FAKE)
        (fake / tool).chmod(0o755)
    config = home / ".config" / "agentic-os" / "ssh-guard.txt"
    config.parent.mkdir(parents=True)
    config.write_text(CONFIG)
    (tmp_path / "aliases").write_text(ALIASES)

    def run(argv, role="builder", stdin=""):
        env = {
            "PATH": f"{shims}:{fake}:/usr/bin:/bin",
            "HOME": str(home),
            "SSH_TEST_CONFIG": str(tmp_path / "aliases"),
        }
        if role:
            env["AGENT_GIT_ATTRIBUTION_ROLE"] = role
        return subprocess.run([str(shims / argv[0]), *argv[1:]], env=env, input=stdin,
                              capture_output=True, text=True, cwd=tmp_path)

    run.config = config
    return run


@pytest.mark.parametrize("argv", REFUSED, ids=" ".join)
def test_refuses_a_fleet_host_to_another_role(seat, argv):
    done = seat(argv)
    assert done.returncode == 2, done.stdout + done.stderr
    assert "is a fleet host" in done.stderr
    assert "RAN" not in done.stdout


@pytest.mark.parametrize("argv", ALLOWED, ids=" ".join)
def test_passes_every_other_destination(seat, argv):
    done = seat(argv)
    assert done.returncode == 0, done.stderr
    assert done.stdout.startswith(f"RAN {argv[0]} ")


@pytest.mark.parametrize("role", ["keeper", "warden"])
def test_a_listed_role_reaches_the_fleet(seat, role):
    done = seat(["ssh", "box", "uptime"], role=role)
    assert done.stdout == "RAN ssh box uptime\n", done.stderr


def test_a_seat_with_no_role_is_refused(seat):
    done = seat(["ssh", "box"], role="")
    assert done.returncode == 2
    assert "role is unknown" in done.stderr


def test_stdin_reaches_the_real_tool(seat):
    """git pipes its protocol through ssh, so resolving the host must not read it."""
    done = seat(["ssh", "forge.invalid"], stdin="payload\n")
    assert done.stdout == "RAN ssh forge.invalid\npayload\n"


def test_the_config_names_the_refusal_message(seat):
    seat.config.write_text(CONFIG + "message Ask a keeper to run it.\n")
    assert "Ask a keeper to run it." in seat(["ssh", "box"]).stderr


def test_no_config_refuses_nothing(seat):
    seat.config.unlink()
    assert seat(["ssh", "box"]).returncode == 0


def test_a_config_that_cannot_be_read_refuses(seat):
    seat.config.unlink()
    seat.config.symlink_to(seat.config.parent / "gone")
    done = seat(["ssh", "forge.invalid"])
    assert done.returncode == 2
    assert "cannot be read" in done.stderr


def test_a_linked_go_guard_does_not_run_itself(seatguard_binary, tmp_path):
    """Links from a second dir resolve to one binary, which must not count as real."""
    links, fake = tmp_path / "links", tmp_path / "bin"
    links.mkdir()
    fake.mkdir()
    (links / "ssh").symlink_to(seatguard_binary)
    (fake / "ssh").write_text("#!/bin/sh\necho RAN\n")
    (fake / "ssh").chmod(0o755)
    env = {"PATH": f"{links}:{fake}", "HOME": str(tmp_path)}
    done = subprocess.run(
        [str(links / "ssh"), "host"], env=env, capture_output=True, text=True, timeout=10
    )
    assert done.stdout == "RAN\n", done.stderr
