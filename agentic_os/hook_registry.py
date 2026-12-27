"""The repositories the hook suite owes coverage to, read from GitHub.

The applier and the coverage audit both walked whatever was checked out under
the projects root, so a repo nobody had cloned on that host never received the
suite and never showed up as a gap (COI-114). This module is the one list both
read: every active, non-fork repo under an estate owner. See
docs/pre-commit-hygiene.md.
"""
from __future__ import annotations

import json
import subprocess
from dataclasses import dataclass
from typing import Callable

from agentic_os import hook_catalog
from agentic_os.config import HUMAN_WORKDIR_SUFFIX

# `gh repo list` answers this for an owner that no longer exists. A retired org
# in estate_orgs owes nothing, so it reads as empty rather than as an error.
_OWNER_GONE = ("Could not resolve to", "not found")

Runner = Callable[[list[str]], subprocess.CompletedProcess]


class RegistryError(RuntimeError):
    """The registry could not be read, so no coverage claim may rest on it."""


@dataclass(frozen=True)
class RegistryRepo:
    owner: str
    name: str

    @property
    def key(self) -> str:
        return f"{self.owner}/{self.name}"


def _run(argv: list[str]) -> subprocess.CompletedProcess:
    return subprocess.run(argv, capture_output=True, text=True, check=False)


def estate_owners() -> list[str]:
    """Owners whose repositories carry the suite, from the estate_orgs table."""
    return list(hook_catalog.load_rules()["estate_orgs"])


def registry_repos(
    owners: list[str] | None = None, run: Runner = _run
) -> list[RegistryRepo]:
    """Every active, non-fork repo under `owners`, sorted by owner then name.

    A human-only `-workdir` repo is never listed, matching the on-disk walk.
    Raises RegistryError when gh fails for any reason other than a retired
    owner, because an empty answer would read as a clean fleet.
    """
    found: list[RegistryRepo] = []
    for owner in owners if owners is not None else estate_owners():
        proc = run([
            "gh", "repo", "list", owner,
            "--limit", "1000", "--no-archived", "--source",
            "--json", "name",
        ])
        if proc.returncode != 0:
            if any(text in proc.stderr for text in _OWNER_GONE):
                continue
            raise RegistryError(
                f"gh repo list {owner} failed (rc={proc.returncode}): "
                f"{proc.stderr.strip()}"
            )
        for entry in json.loads(proc.stdout or "[]"):
            name = entry["name"]
            if not name.endswith(HUMAN_WORKDIR_SUFFIX):
                found.append(RegistryRepo(owner, name))
    return sorted(found, key=lambda repo: (repo.owner.lower(), repo.name.lower()))


def missing_checkouts(
    registry: list[RegistryRepo], checkout_keys: set[str]
) -> list[RegistryRepo]:
    """Registry repos with no checkout on this host, matched by origin owner/name."""
    present = {key.lower() for key in checkout_keys}
    return [repo for repo in registry if repo.key.lower() not in present]
