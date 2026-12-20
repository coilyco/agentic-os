"""Keeps every test off the live treehouse daemon (COI-5110)."""

from __future__ import annotations

import atexit
import os
import shutil
import subprocess
import tempfile
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
# The names the Go seat guard is installed under (aosguard-release/seatguard).
SEATGUARD_TOOLS = ("kubectl", "helm", "ssh", "scp", "sftp")

_STATE = tempfile.mkdtemp(prefix="aterm-pytest-state-")
atexit.register(shutil.rmtree, _STATE, ignore_errors=True)
# A seat shell carries the live daemon's socket and mesh peers among its settings, which
# neither a test nor a daemon it starts may inherit.
for _name in [name for name in os.environ if name.startswith(("ATERM_", "TREEHOUSE_"))]:
    del os.environ[_name]
# One that names no state dir of its own still gets a throwaway.
os.environ["ATERM_STATE_DIR"] = os.path.join(_STATE, "sessions")


@pytest.fixture(scope="session")
def seatguard_binary(tmp_path_factory):
    out = tmp_path_factory.mktemp("seatguard") / "seatguard"
    subprocess.run(
        ["go", "build", "-ldflags", "-s -w", "-o", str(out), "./seatguard"], cwd=ROOT / "aosguard-release", check=True
    )
    return out


@pytest.fixture
def install_guards(seatguard_binary):
    """Install a shim dir with the stubs, and the Go kube and ssh guard beside them."""

    def install(dest, copy=False):
        script = ROOT / "scripts" / "fs-shims" / "install.sh"
        subprocess.run(["sh", str(script), str(dest)], check=True, capture_output=True)
        # Links, since a copy per name per case filled gigabytes. `copy` makes a
        # second install a different file, as two real installs are.
        source = shutil.copy2(seatguard_binary, dest / "seatguard") if copy else seatguard_binary
        for tool in SEATGUARD_TOOLS:
            os.link(source, dest / tool)

    return install
