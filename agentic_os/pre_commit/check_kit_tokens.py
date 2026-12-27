"""Fail when inlined design-kit `:root` values drift from a pinned manifest.

Opt in with [tool.agentic-os.kit-tokens]: manifest (repo path of the committed
kit.json), source (the published URL), source-sha, pin (the manifest hash) and files.
Pre-commit makes no network call, and `--live` compares the pin with `source` for a
scheduled job.
"""

from __future__ import annotations

import json
import os.path
import re
import sys
import urllib.request
from pathlib import Path

from agentic_os.config import (
    get_str_option,
    has_hook_config,
    is_enabled,
    load_str_list,
)

HOOK_ID = "kit-tokens"
REPO_ROOT = Path.cwd()
TIMEOUT_SECONDS = 10

COMMENT = re.compile(r"/\*.*?\*/", re.DOTALL)
# Only a bare `:root`: `:root[data-theme]` and `html:root` are grounds, not primitives.
ROOT_BLOCK = re.compile(r"(?<![\w\])-]):root\s*\{([^{}]*)\}")
DECLARATION = re.compile(r"(--[A-Za-z0-9_-]+)\s*:\s*([^;}]+)")


class Unverified(Exception):
    """The manifest could not be read, which is never the same as in sync."""


def fetch_manifest(source: str, root: Path = REPO_ROOT) -> tuple[str, dict[str, str]]:
    """Return (hash, tokens) from a committed manifest path or a published URL."""
    local = not source.startswith(("https://", "http://"))
    try:
        if local:
            data = json.loads((root / source).read_text(encoding="utf-8"))
        else:
            request = urllib.request.Request(source, headers={"User-Agent": "agentic-os"})
            with urllib.request.urlopen(request, timeout=TIMEOUT_SECONDS) as response:  # noqa: S310
                data = json.load(response)
    except (OSError, ValueError) as error:
        raise Unverified(f"could not read {source}: {error}") from error
    if not isinstance(data, dict):
        raise Unverified(f"{source} is not a manifest object")
    digest, tokens = data.get("hash"), data.get("tokens")
    if not isinstance(digest, str) or not isinstance(tokens, dict) or not tokens:
        raise Unverified(f"{source} carries no hash and tokens")
    return digest, {str(k): str(v) for k, v in tokens.items()}


def normalize(value: str) -> str:
    """Fold the differences a CSS compiler introduces without changing a value."""
    value = " ".join(value.split()).lower()
    return re.sub(r"(?<![\d.])0+(?=\.\d)", "", value)


def vendored_primitives(text: str) -> list[tuple[str, str]]:
    """Every literal custom property declared on a bare `:root`."""
    return [
        (name, value.strip())
        for block in ROOT_BLOCK.findall(COMMENT.sub("", text))
        for name, value in DECLARATION.findall(block)
        if "var(" not in value
    ]


def drift(rel: str, text: str, tokens: dict[str, str]) -> list[str]:
    """Problems in one vendored file, judged against the manifest tokens."""
    # A kit-namespaced name the manifest no longer has is a retired token. A
    # manifest with no shared namespace gives nothing to tell that apart by.
    prefix = os.path.commonprefix(list(tokens))
    namespaced = len(prefix) > 2
    problems: list[str] = []
    matched = 0
    for name, value in vendored_primitives(text):
        published = tokens.get(name)
        if published is None:
            if namespaced and name.startswith(prefix):
                problems.append(f"{rel}: {name} is not in the manifest")
            continue
        matched += 1
        if normalize(value) != normalize(published):
            problems.append(f"{rel}: {name} is {value}, the manifest says {published}")
    if not matched:
        problems.append(f"{rel}: no manifest token on :root, so nothing was checked")
    return problems


def check(root: Path) -> list[str]:
    """Problems for the repo at `root`, empty when unconfigured or in sync."""
    if not has_hook_config(HOOK_ID, root) or not is_enabled(HOOK_ID, root):
        return []
    path = get_str_option(HOOK_ID, "manifest", "", root)
    sha = get_str_option(HOOK_ID, "source-sha", "", root)
    pin = get_str_option(HOOK_ID, "pin", "", root)
    files = load_str_list(HOOK_ID, "files", root)
    missing = [
        k for k, v in (("manifest", path), ("source-sha", sha), ("pin", pin), ("files", files)) if not v
    ]
    if missing:
        return [f"[tool.agentic-os.{HOOK_ID}] is missing: {', '.join(missing)}"]
    if path.startswith(("https://", "http://")):
        return [
            f"manifest {path} is a URL, and pre-commit makes no network call. Commit a copy "
            "at a repo path, record `source-sha`, and put the URL under `source`."
        ]

    digest, tokens = fetch_manifest(path, root)
    problems: list[str] = []
    for rel in files:
        try:
            text = (root / rel).read_text(encoding="utf-8")
        except (OSError, UnicodeDecodeError) as error:
            problems.append(f"{rel}: unreadable ({error})")
            continue
        problems.extend(drift(rel, text, tokens))
    if pin != digest:
        problems.append(
            f"pin {pin} is stale, the committed manifest is {digest}. Re-copy the kit, "
            "then move the pin."
        )
    return problems


def check_live(root: Path) -> list[str]:
    """Problems when the published manifest has moved past the committed copy."""
    if not has_hook_config(HOOK_ID, root) or not is_enabled(HOOK_ID, root):
        return []
    source = get_str_option(HOOK_ID, "source", "", root)
    path = get_str_option(HOOK_ID, "manifest", "", root)
    sha = get_str_option(HOOK_ID, "source-sha", "", root)
    if not source or not path:
        return [f"[tool.agentic-os.{HOOK_ID}] needs `source` and `manifest` for a live check"]
    live_digest, live_tokens = fetch_manifest(source, root)
    pinned_digest, pinned_tokens = fetch_manifest(path, root)
    if live_digest == pinned_digest:
        return []
    changed = sorted(
        name
        for name in live_tokens.keys() | pinned_tokens.keys()
        if normalize(live_tokens.get(name, "")) != normalize(pinned_tokens.get(name, ""))
    )
    return [
        f"{source} is {live_digest}, the committed copy is {pinned_digest} (kit source {sha}). "
        f"{len(changed)} tokens differ: {', '.join(changed[:8])}. Re-copy the kit, then move the pin."
    ]


def main(argv: list[str] | None = None) -> int:
    live = "--live" in (sys.argv[1:] if argv is None else argv)
    try:
        problems = (check_live if live else check)(REPO_ROOT)
    except Unverified as error:
        print(f"{HOOK_ID}: UNVERIFIED, {error}", file=sys.stderr)
        return 1
    for problem in problems:
        print(f"{HOOK_ID}: {problem}", file=sys.stderr)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
