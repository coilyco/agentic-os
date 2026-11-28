"""The Mac app shows the client's release version, never a stuck one (COI-3477)."""

from __future__ import annotations

from pathlib import Path
import os
import platform
import shutil
import subprocess

import pytest

ROOT = Path(__file__).resolve().parents[1]
pytestmark = pytest.mark.skipif(platform.system() != "Darwin", reason="the script runs on a Mac only")


def _tree(tmp_path: Path, tags: list[str]) -> Path:
    script = tmp_path / "scripts" / "treehouse-mac.sh"
    script.parent.mkdir(parents=True)
    shutil.copy(ROOT / "scripts" / "treehouse-mac.sh", script)
    git = ["git", "-C", str(tmp_path), "-c", "user.name=t", "-c", "user.email=t@example.invalid"]
    git += ["-c", "tag.gpgSign=false", "-c", "commit.gpgSign=false"]
    subprocess.run([*git, "init", "-q"], check=True)
    subprocess.run([*git, "commit", "-q", "--allow-empty", "-m", "x"], check=True)
    for tag in tags:
        subprocess.run([*git, "tag", tag], check=True)
    return script


def _version(script: Path, **env: str) -> subprocess.CompletedProcess[str]:
    clean = {key: value for key, value in os.environ.items() if key != "TREEHOUSE_VERSION"}
    return subprocess.run(["bash", str(script), "version"], capture_output=True, text=True, env={**clean, **env}, check=False)


def test_the_version_is_the_newest_android_release_tag_by_number_not_by_text(tmp_path: Path) -> None:
    script = _tree(tmp_path, ["aterm-android-v0.9.0", "aterm-android-v0.40.0", "aterm-android-v0.100.0", "aos-v9.9.9"])
    done = _version(script)
    assert (done.returncode, done.stdout) == (0, "0.100.0")


def test_a_tree_with_no_tags_takes_the_version_it_is_given_and_refuses_a_malformed_one(tmp_path: Path) -> None:
    script = _tree(tmp_path, [])
    assert _version(script, TREEHOUSE_VERSION="1.2.3").stdout == "1.2.3"
    for bad in ("", "latest", "1.2", "1.2.3-rc1"):
        done = _version(script, TREEHOUSE_VERSION=bad)
        assert (done.returncode, done.stdout) != (0, "1.2.3"), bad
        assert done.stdout == "", bad


def _bundle(path: Path, version: str, *, sign: bool = True) -> Path:
    """A fake Treehouse.app whose executable is a script that runs until SIGTERM."""
    macos = path / "Contents" / "MacOS"
    macos.mkdir(parents=True)
    exe = macos / "Treehouse"
    exe.write_text("#!/bin/bash\ntrap 'exit 0' TERM\nwhile :; do sleep 0.2; done\n", encoding="utf-8")
    exe.chmod(0o755)
    plist = path / "Contents" / "Info.plist"
    subprocess.run(["plutil", "-create", "xml1", str(plist)], check=True)
    for key, value in (("CFBundleExecutable", "Treehouse"), ("CFBundleIdentifier", "dev.coilyco.treehouse.desktop"), ("CFBundleShortVersionString", version)):
        subprocess.run(["plutil", "-insert", key, "-string", value, str(plist)], check=True)
    if sign:
        subprocess.run(["codesign", "--force", "--sign", "-", str(path)], capture_output=True, check=True)
    return path


def _update(tmp_path: Path, **env: str) -> subprocess.CompletedProcess[str]:
    paths = {"TREEHOUSE_INSTALLED": str(tmp_path / "Applications" / "Treehouse.app"), "TREEHOUSE_STAGED": str(tmp_path / "staged" / "Treehouse.app")}
    return subprocess.run(
        ["bash", str(ROOT / "scripts" / "treehouse-mac.sh"), "update"],
        capture_output=True,
        text=True,
        env={**os.environ, **paths, "TREEHOUSE_RELAUNCH": "0", **env},
        check=False,
    )


def _version_of(app: Path) -> str:
    return subprocess.run(["plutil", "-extract", "CFBundleShortVersionString", "raw", str(app / "Contents" / "Info.plist")], capture_output=True, text=True, check=True).stdout.strip()


def test_update_installs_a_staged_build_when_the_app_is_closed(tmp_path: Path) -> None:
    _bundle(tmp_path / "Applications" / "Treehouse.app", "0.42.0")
    _bundle(tmp_path / "staged" / "Treehouse.app", "0.45.0")

    done = _update(tmp_path)

    assert done.returncode == 0, done.stderr
    assert "update: installed 0.45.0" in done.stdout
    assert _version_of(tmp_path / "Applications" / "Treehouse.app") == "0.45.0"
    assert _update(tmp_path).stdout.strip() == "update: current"


def test_update_waits_while_the_open_app_saw_recent_input_and_swaps_once_idle(tmp_path: Path) -> None:
    installed = _bundle(tmp_path / "Applications" / "Treehouse.app", "0.42.0")
    _bundle(tmp_path / "staged" / "Treehouse.app", "0.45.0")
    # Detached, so launchd reaps it like the real app and no zombie outlives the quit.
    started = subprocess.run(
        ["bash", "-c", f"'{installed}/Contents/MacOS/Treehouse' >/dev/null 2>&1 & echo $!"],
        capture_output=True, text=True, check=True,
    )
    pid = int(started.stdout)
    try:
        busy = _update(tmp_path, TREEHOUSE_IDLE_AFTER="1000000000")
        assert busy.returncode == 75, busy.stderr
        assert "update: waiting" in busy.stdout
        assert _alive(pid)
        assert _version_of(installed) == "0.42.0"

        idle = _update(tmp_path, TREEHOUSE_IDLE_AFTER="0")
        assert idle.returncode == 0, idle.stderr
        assert "update: installed 0.45.0 and relaunched" in idle.stdout
        assert not _alive(pid)
        assert _version_of(installed) == "0.45.0"
    finally:
        if _alive(pid):
            os.kill(pid, 9)


def _alive(pid: int) -> bool:
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    return True


def test_update_refuses_a_staged_build_from_another_signer(tmp_path: Path) -> None:
    _bundle(tmp_path / "Applications" / "Treehouse.app", "0.42.0")
    _bundle(tmp_path / "staged" / "Treehouse.app", "0.45.0", sign=False)

    done = _update(tmp_path)

    assert done.returncode != 0
    assert _version_of(tmp_path / "Applications" / "Treehouse.app") == "0.42.0"


def test_update_with_nothing_staged_does_nothing(tmp_path: Path) -> None:
    done = _update(tmp_path)

    assert (done.returncode, done.stdout.strip()) == (0, "update: nothing staged")
