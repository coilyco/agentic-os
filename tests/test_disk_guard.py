"""Tests for the disk-pressure guard script and its installer.

df is real, docker is a recorder. A threshold above the volume's free space
forces the pressure path, a threshold of 1 KiB forces the quiet one. See COI-2766.
"""

from __future__ import annotations

import os
import plistlib
import re
import shutil
import subprocess
import time
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parent.parent
GUARD = ROOT / "scripts" / "disk-guard" / "disk-guard.sh"
INSTALL = ROOT / "scripts" / "disk-guard" / "install.sh"
HUGE = str(2**50)


TOOLS = ("docker", "go", "uv", "pip", "pre_commit", "aos")
OLD = 2 * 60 * 60


@pytest.fixture()
def run(tmp_path: Path):
    """Run the guard with every tool a recorder, its caches temp dirs, and a fake reporter."""
    calls = tmp_path / "calls"
    env = {**os.environ, "DISK_GUARD_VOLUME": str(tmp_path), "DISK_GUARD_HOST": "testhost",
           "DISK_GUARD_ALERT_KIB": HUGE}
    for tool in TOOLS:
        fake = tmp_path / f"fake-{tool}"
        fail = f"FAKE_{tool.upper()}_FAIL"
        answer = f'echo "{tmp_path / "go-build"}"\n' if tool == "go" else ""
        fake.write_text(f'#!/bin/sh\necho "{tool} $*" >> "{calls}"\n{answer}[ -z "${{{fail}:-}}" ]\n')
        fake.chmod(0o755)
        env[f"DISK_GUARD_{tool.upper()}"] = str(fake)
    caches = [tmp_path / "caches" / "node-gyp", tmp_path / "caches" / "grype" / "db" / "5"]
    for cache in caches:
        cache.mkdir(parents=True)
        (cache / "blob").write_bytes(b"x" * 4096)
    env["DISK_GUARD_CACHE_DIRS"] = " ".join(str(cache) for cache in caches)
    clones = tmp_path / "X" / "com.google.Chrome.code_sign_clone"
    clones.mkdir(parents=True)
    env["DISK_GUARD_CHROME_CLONE_DIR"] = str(clones)
    starts = tmp_path / "browser-starts"
    starts.write_text("")
    starts_cmd = tmp_path / "fake-starts"
    starts_cmd.write_text(f'#!/bin/sh\ncat "{starts}"\n')
    starts_cmd.chmod(0o755)
    env["DISK_GUARD_CHROME_STARTS_CMD"] = str(starts_cmd)
    sent = tmp_path / "sent"
    reporter = tmp_path / "alert_sentry"
    reporter.write_text(f'#!/bin/sh\nenv | grep -E "^(SENTRY_DSN|ALERT_)" >> "{sent}"\necho --- >> "{sent}"\n')
    reporter.chmod(0o755)
    dsn = tmp_path / "sentry-dsn"
    dsn.write_text("https://fixturekey@o0.ingest.example.invalid/1\n")
    env["DISK_GUARD_ALERT_SENTRY_BIN"], env["DISK_GUARD_SENTRY_DSN_FILE"] = str(reporter), str(dsn)

    def go(min_kib: str, **extra: str):
        result = subprocess.run(["sh", str(GUARD)], env={**env, "DISK_GUARD_MIN_KIB": min_kib, **extra},
                                capture_output=True, text=True)
        lines = calls.read_text().splitlines() if calls.exists() else []
        return result, lines, sent.read_text() if sent.exists() else ""

    go.go_cache = tmp_path / "go-build"  # type: ignore[attr-defined]
    go.caches = caches  # type: ignore[attr-defined]
    go.clones = clones  # type: ignore[attr-defined]
    go.starts = starts  # type: ignore[attr-defined]
    return go


def test_below_the_floor_runs_each_owner_verb_logs_each_step_and_sends_one_event(run) -> None:
    result, calls, sent = run(HUGE)
    assert result.returncode == 0, result.stderr
    assert calls == ["docker builder prune -f", "go env GOCACHE", "uv cache prune", "pip cache purge",
                     "pre_commit gc", "aos _native-shadow --reap"]
    for name in ("docker-build-cache", "go-build-cache", "uv-cache", "pip-cache", "pre-commit", "dead-shadows", "cache-dir"):
        assert re.search(rf"step={name} .*reclaimed=-?\d+ KiB", result.stdout), name
    assert re.search(r"free before=\d+ KiB after=\d+ KiB", result.stdout)
    assert not any(cache.exists() for cache in run.caches)
    assert sent.count("---") == 1
    assert "ALERT_LEVEL=error" in sent and "ALERT_FINGERPRINT=disk-guard,testhost" in sent
    assert "SENTRY_DSN=https://fixturekey@" in sent
    assert "fixturekey" not in result.stdout + result.stderr, "the DSN never reaches the log"


def test_between_the_floors_it_prunes_quietly(run) -> None:
    result, calls, sent = run(HUGE, DISK_GUARD_ALERT_KIB="1")
    assert result.returncode == 0, result.stderr
    assert len(calls) == 6 and not any(cache.exists() for cache in run.caches)
    assert sent == "" and "above the 1 KiB page floor, no page" in result.stdout


def test_a_clone_stays_only_while_new_or_backed_by_a_running_browser(run) -> None:
    now = int(time.time())
    made = {}
    # Old clones an hour apart, so no browser's 20 minute window reaches two of them.
    ages = {"code_sign_clone.orphan": OLD, "code_sign_clone.exact": OLD + 3600, "code_sign_clone.near": OLD + 7200,
            "code_sign_clone.far": OLD + 10800, "code_sign_clone.new": 0, "other": OLD}
    for name, age in ages.items():
        clone = run.clones / name
        (clone / "Google Chrome.app").mkdir(parents=True)
        os.utime(clone, (now - age, now - age))
        made[name] = clone
    mtime = {name: now - age for name, age in ages.items()}
    # Browsers launched 1s, 15 minutes and 30 minutes before three of the clones.
    run.starts.write_text(f"{mtime['code_sign_clone.exact'] - 1}\n{mtime['code_sign_clone.near'] - 900}\n"
                          f"{mtime['code_sign_clone.far'] - 1800}\n")
    result, _, _ = run(HUGE)
    assert result.returncode == 0, result.stderr
    assert not made["code_sign_clone.orphan"].exists() and not made["code_sign_clone.far"].exists()
    for kept in ("code_sign_clone.exact", "code_sign_clone.near", "code_sign_clone.new", "other"):
        assert made[kept].exists(), kept
    assert re.search(r"step=chrome-clones ok removed=2 reclaimed=-?\d+ KiB", result.stdout)
    result, _, _ = run(HUGE)
    assert "step=chrome-clones ok removed=0" in result.stdout, "a second run changes nothing"
    run.starts.write_text("")
    result, _, _ = run(HUGE)
    assert not made["code_sign_clone.exact"].exists(), "once its browser is gone, the clone goes"


def test_the_go_cache_loses_only_entries_idle_for_two_hours(run) -> None:
    def entry(name: str, age: int, directory: bool = False) -> Path:
        path = run.go_cache / name
        path.parent.mkdir(parents=True, exist_ok=True)
        if directory:  # an executable cache entry
            (path / "tool").parent.mkdir()
            (path / "tool").write_bytes(b"x")
        else:
            path.write_bytes(b"x")
        then = time.time() - age
        os.utime(path, (then, then))
        return path

    gone = [entry("0a/idle-a", OLD + 600), entry("ff/idle-d", OLD + 600), entry("1b/tool-d", OLD + 600, True)]
    kept = [entry("0a/fresh-a", 0), entry("0a/recent-d", OLD - 600), entry("2c/running-d", 60, True),
            entry("0a/notes.txt", OLD * 40), entry("trim.txt", OLD * 40), entry("fuzz/seed-a", OLD * 40)]
    result, calls, _ = run(HUGE)
    assert result.returncode == 0, result.stderr
    assert [path.name for path in gone if path.exists()] == []
    assert [path.name for path in kept if not path.exists()] == []
    assert not any(call.startswith("go clean") for call in calls)


@pytest.mark.skipif(shutil.which("go") is None, reason="needs a Go toolchain")
def test_a_build_keeps_every_cache_entry_it_uses_through_a_prune(run, tmp_path: Path) -> None:
    """The age rule rests on Go bumping the mtime of what a build uses, so real Go proves it."""
    module = tmp_path / "module"
    module.mkdir()
    (module / "go.mod").write_text("module probe\n\ngo 1.22\n")
    (module / "main.go").write_text("package main\n\nfunc main() {}\n")
    cache = tmp_path / "real-go-cache"
    env = {**os.environ, "GOCACHE": str(cache), "GOFLAGS": "", "GOTOOLCHAIN": "local"}

    def build(*flags: str) -> str:
        done = subprocess.run(["go", "build", *flags, "-o", str(tmp_path / "probe"), "."], cwd=module,
                              env=env, check=True, capture_output=True, text=True)
        return done.stderr

    build()
    then = time.time() - OLD * 3
    for path in cache.glob("??/*"):
        os.utime(path, (then, then))
    build()  # stands for a build in flight: it has looked its entries up
    result, _, _ = run(HUGE, DISK_GUARD_GO=shutil.which("go") or "go", GOCACHE=str(cache))
    assert result.returncode == 0, result.stderr
    assert "step=go-build-cache ok" in result.stdout
    assert not re.search(r"/compile\b.* -p ", build("-x")), "a prune made the next build compile again"


def test_above_the_floor_does_nothing(run) -> None:
    result, calls, sent = run("1")
    assert result.returncode == 0
    assert calls == [] and sent == ""
    assert result.stdout == "" and result.stderr == ""
    assert all(cache.exists() for cache in run.caches)


def test_a_failed_step_still_runs_the_rest_and_exits_nonzero(run) -> None:
    result, calls, sent = run(HUGE, FAKE_DOCKER_FAIL="1")
    assert result.returncode == 1
    assert len(calls) == 6, "a failed prune does not stop the others"
    assert "step=docker-build-cache failed" in result.stdout
    assert "steps failed: docker-build-cache" in result.stderr
    assert sent.count("---") == 1


def test_a_held_uv_lock_is_its_own_outcome_and_not_a_failure(run, tmp_path: Path) -> None:
    uv = tmp_path / "locked-uv"
    uv.write_text('#!/bin/sh\necho "timeout=$UV_LOCK_TIMEOUT" > "' + str(tmp_path / "uv-env") + '"\n'
                  'echo "error: Timeout (30s) when waiting for lock on cache" >&2\nexit 2\n')
    uv.chmod(0o755)
    result, calls, _ = run(HUGE, DISK_GUARD_UV=str(uv))
    assert result.returncode == 0, result.stderr
    assert "step=uv-cache lock-held" in result.stdout
    assert not re.search(r"step=uv-cache .*reclaimed", result.stdout)
    assert (tmp_path / "uv-env").read_text().strip() == "timeout=30", "a short lock timeout, never --force"
    assert "pre_commit gc" in calls, "the rest still run"


def test_a_missing_tool_is_skipped_and_a_missing_reporter_is_said(run) -> None:
    result, calls, sent = run(HUGE, DISK_GUARD_GO="/nonexistent/go", DISK_GUARD_ALERT_SENTRY_BIN="")
    assert result.returncode == 0
    assert "step=go-build-cache skipped" in result.stdout
    assert not any(call.startswith("go ") for call in calls)
    assert sent == "" and "cannot report to Sentry" in result.stderr


def test_install_writes_a_valid_job_pointing_at_the_copied_script(tmp_path: Path) -> None:
    bin_dir, agents, log = tmp_path / "bin", tmp_path / "agents", tmp_path / "logs" / "dg.log"
    subprocess.run(["sh", str(INSTALL), str(bin_dir), str(agents), str(log)], check=True,
                   capture_output=True)
    script = bin_dir / "disk-guard.sh"
    assert os.access(script, os.X_OK)
    job = plistlib.loads((agents / "dev.coilyco.disk-guard.plist").read_bytes())
    assert job["Label"] == "dev.coilyco.disk-guard"
    assert job["ProgramArguments"] == ["/bin/sh", str(script)]
    assert job["StartInterval"] == 900 and job["RunAtLoad"] is True
    assert job["StandardOutPath"] == str(log)
