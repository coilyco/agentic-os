"""Debug-only recognizers are in a debug APK and in no release APK (COI-3591)."""

from __future__ import annotations

from pathlib import Path
import os
import subprocess
import zipfile

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts" / "ci" / "aterm-android.sh"
DEX_CLASS = b"Ldev/coilyco/treehouse/listen/VoskRecognitionService;"


def _apk(tmp_path: Path, files: dict[str, bytes]) -> Path:
    apk = tmp_path / "app.apk"
    with zipfile.ZipFile(apk, "w") as zf:
        zf.writestr("AndroidManifest.xml", b"manifest")
        for name, data in files.items():
            zf.writestr(name, data)
    return apk


def _check(tmp_path: Path, apk: Path, want: str, manifest: str = "") -> subprocess.CompletedProcess[str]:
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir(exist_ok=True)
    shim = bin_dir / "aapt2"
    shim.write_text(f"#!/bin/sh\necho '{manifest}'\n")
    shim.chmod(0o755)
    env = {**os.environ, "PATH": f"{bin_dir}:{os.environ['PATH']}"}
    return subprocess.run(["bash", str(SCRIPT), "debug-speech", str(apk), want], capture_output=True, text=True, check=False, env=env)


def test_a_release_apk_with_no_recognizer_passes(tmp_path: Path) -> None:
    apk = _apk(tmp_path, {"classes.dex": b"Ldev/coilyco/treehouse/MainActivity;"})
    assert _check(tmp_path, apk, "absent").returncode == 0


def test_a_recognizer_class_in_dex_fails_a_release_check(tmp_path: Path) -> None:
    done = _check(tmp_path, _apk(tmp_path, {"classes.dex": DEX_CLASS}), "absent")
    assert done.returncode != 0 and "release build must not" in done.stderr


def test_a_native_library_fails_a_release_check(tmp_path: Path) -> None:
    done = _check(tmp_path, _apk(tmp_path, {"classes.dex": b"x", "lib/x86_64/libvosk.so": b"x"}), "absent")
    assert done.returncode != 0


def test_a_manifest_service_fails_a_release_check(tmp_path: Path) -> None:
    done = _check(tmp_path, _apk(tmp_path, {"classes.dex": b"x"}), "absent", "E: service (name=VoskRecognitionService)")
    assert done.returncode != 0


def test_the_debug_check_needs_the_recognizer_present(tmp_path: Path) -> None:
    assert _check(tmp_path, _apk(tmp_path, {"classes.dex": DEX_CLASS}), "present").returncode == 0
    done = _check(tmp_path, _apk(tmp_path, {"classes.dex": b"x"}), "present")
    assert done.returncode != 0 and "pass for nothing" in done.stderr


def test_the_listen_plugins_recognizer_query_is_not_a_debug_recognizer(tmp_path: Path) -> None:
    query = "E: action (name=android.speech.RecognitionService)"
    assert _check(tmp_path, _apk(tmp_path, {"classes.dex": b"x"}), "absent", query).returncode == 0


def _aab(tmp_path: Path, files: dict[str, bytes]) -> Path:
    aab = tmp_path / "app.aab"
    with zipfile.ZipFile(aab, "w") as zf:
        zf.writestr("base/manifest/AndroidManifest.xml", files.pop("manifest", b"manifest"))
        for name, data in files.items():
            zf.writestr(name, data)
    return aab


def test_a_clean_bundle_passes_the_release_check(tmp_path: Path) -> None:
    aab = _aab(tmp_path, {"base/dex/classes.dex": b"Ldev/coilyco/treehouse/MainActivity;"})
    assert _check(tmp_path, aab, "absent").returncode == 0


def test_a_recognizer_in_a_bundle_fails_the_release_check(tmp_path: Path) -> None:
    for files in (
        {"base/dex/classes.dex": DEX_CLASS},
        {"base/dex/classes.dex": b"x", "base/lib/arm64-v8a/libvosk.so": b"x"},
        {"base/dex/classes.dex": b"x", "manifest": b"<service name=VoskRecognitionService/>"},
    ):
        done = _check(tmp_path, _aab(tmp_path, dict(files)), "absent")
        assert done.returncode != 0 and "release build must not" in done.stderr
