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


STUB = """#!/usr/bin/env bash
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
gen="$root/aterm-android/plugins/p/permissions/autogenerated"
cache="$root/aterm-android/src-tauri/target"
case "$1" in
  build)
    echo "${TREEHOUSE_VERSION:-}" >>"$TREEHOUSE_STATE/builds"
    [ ! -e "$root/aterm-client/broken" ]
    # Like cargo: the generated file is written only while target/ is cold, then relied on.
    [ -d "$cache" ] || { mkdir -p "$gen" "$cache" && touch "$gen/enroll.toml"; }
    [ ! -e "$root/aterm-client/stale-cache" ] || [ ! -e "$cache/warm" ]
    touch "$cache/warm"
    [ -e "$gen/enroll.toml" ]
    ;;
  stage) mkdir -p "$TREEHOUSE_STATE/staged" && ditto "$FIXTURE_APP" "$TREEHOUSE_STATE/staged/Treehouse.app" ;;
esac
"""


class Origin:
    """A bare origin and the checkout refresh builds from, holding a stub script that logs each build."""

    def __init__(self, tmp_path: Path) -> None:
        self.tmp = tmp_path
        self.bare, self.work, self.repo = tmp_path / "origin.git", tmp_path / "author", tmp_path / "repo"
        subprocess.run(["git", "init", "-q", "--bare", "-b", "main", str(self.bare)], check=True)
        subprocess.run(["git", "clone", "-q", str(self.bare), str(self.work)], check=True, capture_output=True)
        self.commit({"aterm-android/a": "1", "aterm-client/c": "1", "scripts/treehouse-mac.sh": STUB, "README": "1"})
        subprocess.run(["git", "clone", "-q", str(self.bare), str(self.repo)], check=True)
        self.app = _bundle(tmp_path / "fixture" / "Treehouse.app", "0.47.0")
        # Stands in for osascript, so a test run never puts a banner on this Mac.
        self.bin = tmp_path / "bin"
        self.bin.mkdir()
        stub = self.bin / "osascript"
        stub.write_text('#!/bin/bash\necho "${@: -2:1}" >>"$TREEHOUSE_STATE/told"\n', encoding="utf-8")
        stub.chmod(0o755)

    def git(self, *args: str) -> None:
        ident = ["-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgSign=false", "-c", "tag.gpgSign=false"]
        subprocess.run(["git", "-C", str(self.work), *ident, *args], check=True, capture_output=True)

    def commit(self, files: dict[str, str], tag: str = "") -> None:
        for name, body in files.items():
            (self.work / name).parent.mkdir(parents=True, exist_ok=True)
            (self.work / name).write_text(body, encoding="utf-8")
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "x")
        if tag:
            self.git("tag", tag)
        self.git("push", "-q", "--tags", "origin", "HEAD:main")

    def refresh(self, verb: str = "refresh", **extra: str) -> subprocess.CompletedProcess[str]:
        env = {
            **os.environ,
            "PATH": f"{self.bin}{os.pathsep}{os.environ['PATH']}",
            "TREEHOUSE_REPO": str(self.repo),
            "TREEHOUSE_STATE": str(self.tmp / "state"),
            "TREEHOUSE_INSTALLED": str(self.tmp / "Applications" / "Treehouse.app"),
            "TREEHOUSE_RELAUNCH": "0",
            "FIXTURE_APP": str(self.app),
            **extra,
        }
        return subprocess.run(["bash", str(ROOT / "scripts" / "treehouse-mac.sh"), verb], capture_output=True, text=True, env=env, check=False)

    def builds(self) -> list[str]:
        return self._lines("builds")

    def told(self) -> list[str]:
        return self._lines("told")

    def _lines(self, name: str) -> list[str]:
        log = self.tmp / "state" / name
        return log.read_text(encoding="utf-8").splitlines() if log.exists() else []


def test_refresh_builds_when_the_app_source_or_release_moves_and_not_otherwise(tmp_path: Path) -> None:
    origin = Origin(tmp_path)

    first = origin.refresh()
    assert first.returncode == 0, first.stderr
    assert "refresh: built and staged" in first.stdout
    assert origin.refresh().stdout.strip() == "refresh: current"
    origin.commit({"README": "2"})
    assert origin.refresh().stdout.strip() == "refresh: current"
    origin.commit({"aterm-client/c": "2"})
    assert "refresh: built and staged" in origin.refresh().stdout
    origin.commit({"README": "3"}, tag="aterm-android-v0.47.0")
    assert "refresh: built and staged" in origin.refresh().stdout
    assert origin.builds() == ["", "", "0.47.0"]


def test_a_release_tag_on_built_source_still_finds_the_generated_permissions(tmp_path: Path) -> None:
    origin = Origin(tmp_path)
    assert origin.refresh().returncode == 0
    origin.git("tag", "aterm-android-v0.47.0")
    origin.git("push", "-q", "--tags", "origin")

    done = origin.refresh()

    assert "refresh: built and staged" in done.stdout, done.stderr
    assert "clean target" not in done.stderr
    assert origin.builds() == ["", "0.47.0"]
    assert origin.told() == []


def test_a_build_that_fails_on_a_warm_cache_is_rebuilt_clean_in_the_same_run(tmp_path: Path) -> None:
    origin = Origin(tmp_path)
    assert origin.refresh().returncode == 0
    origin.commit({"aterm-client/stale-cache": "1"})

    done = origin.refresh()

    assert done.returncode == 0, done.stderr
    assert "refresh: built and staged" in done.stdout
    assert len(origin.builds()) == 3
    assert origin.told() == []


def test_a_clean_retry_that_fails_leaves_the_old_cargo_cache_in_place(tmp_path: Path) -> None:
    origin = Origin(tmp_path)
    assert origin.refresh().returncode == 0
    target = tmp_path / "state" / "src" / "aterm-android" / "src-tauri" / "target"
    (target / "kept").write_text("", encoding="utf-8")
    origin.commit({"aterm-client/broken": "1"})

    assert origin.refresh().returncode != 0

    assert (target / "kept").exists()
    assert not target.with_name("target.prev").exists()


def test_a_cargo_cache_left_aside_by_a_killed_run_is_put_back(tmp_path: Path) -> None:
    origin = Origin(tmp_path)
    assert origin.refresh().returncode == 0
    target = tmp_path / "state" / "src" / "aterm-android" / "src-tauri" / "target"
    (target / "kept").write_text("", encoding="utf-8")
    target.rename(target.with_name("target.prev"))
    origin.commit({"aterm-client/c": "2"})

    assert "refresh: built and staged" in origin.refresh().stdout
    assert (target / "kept").exists()


def test_a_failed_build_tells_the_owner_and_is_tried_again_on_its_own(tmp_path: Path) -> None:
    origin = Origin(tmp_path)
    origin.commit({"aterm-client/broken": "1"})

    first = origin.refresh()
    assert first.returncode != 0
    assert len(origin.builds()) == 2
    assert len(origin.told()) == 1 and "failed to build" in origin.told()[0]

    soon = origin.refresh()
    assert (soon.returncode, soon.stdout.split(",")[0]) == (0, "refresh: skipped")
    assert len(origin.builds()) == 2

    later = origin.refresh(TREEHOUSE_RETRY_AFTER="0")
    assert later.returncode != 0
    assert len(origin.builds()) == 3
    assert len(origin.told()) == 2


def test_a_new_source_builds_at_once_after_a_failed_one(tmp_path: Path) -> None:
    origin = Origin(tmp_path)
    origin.commit({"aterm-client/broken": "1"})
    assert origin.refresh().returncode != 0
    origin.git("rm", "-q", "aterm-client/broken")
    origin.commit({})

    assert "refresh: built and staged" in origin.refresh().stdout
    assert not (tmp_path / "state" / "built.failed").exists()


def test_a_held_refresh_lock_means_a_later_run(tmp_path: Path) -> None:
    origin = Origin(tmp_path)
    (tmp_path / "state" / "refresh.lock").mkdir(parents=True)

    done = origin.refresh()

    assert (done.returncode, done.stdout.strip()) == (75, "refresh: another refresh is running")
    assert origin.builds() == []


def test_keep_current_installs_what_refresh_staged_while_the_app_is_closed(tmp_path: Path) -> None:
    origin = Origin(tmp_path)

    done = origin.refresh("keep-current")

    assert done.returncode == 0, done.stderr
    assert "refresh: built and staged" in done.stdout
    assert "update: installed" in done.stdout
    assert (tmp_path / "Applications" / "Treehouse.app").is_dir()
