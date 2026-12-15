"""Keeps every test off the live treehouse daemon (COI-5110)."""

from __future__ import annotations

import atexit
import os
import shutil
import tempfile

_STATE = tempfile.mkdtemp(prefix="aterm-pytest-state-")
atexit.register(shutil.rmtree, _STATE, ignore_errors=True)
# A seat shell names the live daemon's broker, mesh peers and socket, and a test's
# daemon that inherited them would dial as the live one.
for _name in [name for name in os.environ if name.startswith(("ATERM_", "TREEHOUSE_"))]:
    del os.environ[_name]
# One that names no state dir of its own still gets a throwaway.
os.environ["ATERM_STATE_DIR"] = os.path.join(_STATE, "sessions")
