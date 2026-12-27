#!/usr/bin/env python3
"""Fail a change that deletes a composed source another repo's roles.kdl still selects.

`check-composed-skills` pairs this repo's catalogue with this repo's roles only, so
agentic-os#955 deleted a source sirens-echo's roles.kdl named and its compose and CI
broke (COI-5238). Network-dependent, so a CI CLI and never a commit hook. Consumers
are every repository of the owner at its default branch, so a new one needs no list
edit here. A fork pull request has no token and fails closed. docs/pre-commit-hygiene.md.
"""

from __future__ import annotations

import argparse
import fnmatch
import json
import os
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass
from pathlib import Path

from agentic_os.pre_commit.check_composed_skills import role_selector_lines

COMPOSED = ".agents/composed"
ROLE_FILE = "roles.kdl"
# Example and fixture graphs are not consumers of the live catalogue.
NOT_CONSUMERS = ("/examples/", "/testdata/", "/fixtures/", "/node_modules/")
USER_AGENT = "aos-composed-consumers (+https://github.com/coilyco/agentic-os)"
GLOB_CHARS = "*?["


@dataclass(frozen=True)
class Selector:
    repo: str
    path: str
    line: int
    role: str
    pattern: str


class GitHub:
    """The three reads this check makes, over the REST API with the standard library."""

    def __init__(self, token: str, base: str = "https://api.github.com"):
        self.token, self.base = token, base.rstrip("/")

    def get(self, path: str, raw: bool = False):
        accept = "application/vnd.github.raw+json" if raw else "application/vnd.github+json"
        request = urllib.request.Request(
            f"{self.base}/{path}",
            headers={"Authorization": f"Bearer {self.token}", "Accept": accept, "User-Agent": USER_AGENT},
        )
        with urllib.request.urlopen(request, timeout=30) as response:
            body = response.read()
        return body.decode("utf-8", "replace") if raw else json.loads(body)

    def repos(self, owner: str) -> list[dict]:
        found: list[dict] = []
        page = 1
        while True:
            batch = self.get(f"orgs/{owner}/repos?per_page=100&type=all&page={page}")
            found.extend(batch)
            if len(batch) < 100:
                return found
            page += 1

    def tree(self, repo: str, branch: str) -> dict:
        return self.get(f"repos/{repo}/git/trees/{urllib.parse.quote(branch, safe='')}?recursive=1")

    def file(self, repo: str, path: str, ref: str) -> str:
        return self.get(f"repos/{repo}/contents/{urllib.parse.quote(path)}?ref={urllib.parse.quote(ref, safe='')}", raw=True)


def sources_at(repo_root: Path, base: str) -> set[str]:
    listed = subprocess.run(
        ["git", "ls-tree", "-r", "--name-only", base, "--", COMPOSED],
        cwd=repo_root, capture_output=True, text=True, check=True,
    ).stdout.splitlines()
    return {Path(p).parent.name for p in listed if p.startswith(f"{COMPOSED}/") and p.endswith("/COMPOSED.md")}


def sources_now(repo_root: Path) -> set[str]:
    return {p.parent.name for p in (repo_root / COMPOSED).glob("*/COMPOSED.md")}


def composed_names(paths: list[str]) -> set[str]:
    return {Path(p).parent.name for p in paths if f"/{COMPOSED}/" in f"/{p}" and p.endswith("/COMPOSED.md")}


def consumer_paths(paths: list[str]) -> list[str]:
    return [p for p in paths if Path(p).name == ROLE_FILE and not any(x in f"/{p}" for x in NOT_CONSUMERS)]


def survey(api: GitHub, owner: str, skip: str) -> tuple[list[Selector], set[str], list[str]]:
    """Every selector in the owner's other repositories, the composed names they provide, and notes."""
    selectors: list[Selector] = []
    provided: set[str] = set()
    notes: list[str] = []
    for entry in sorted(api.repos(owner), key=lambda e: e["name"]):
        if entry.get("archived") or entry["name"] == skip:
            continue
        repo, branch = entry["full_name"], entry.get("default_branch", "main")
        try:
            listing = api.tree(repo, branch)
        except urllib.error.HTTPError as error:
            # An empty repository has no tree. Anything else is a hole in the survey.
            if error.code in (404, 409):
                continue
            raise
        if listing.get("truncated"):
            notes.append(f"{repo}: its tree is truncated, so a roles.kdl or catalogue may be unread")
        paths = [item["path"] for item in listing.get("tree", []) if item.get("type") == "blob"]
        provided |= composed_names(paths)
        for path in consumer_paths(paths):
            text = api.file(repo, path, branch)
            for role, found in role_selector_lines(text).items():
                selectors.extend(Selector(repo, path, line, role, pattern) for pattern, line in found)
    return selectors, provided, notes


def judge(removed: set[str], remaining: set[str], selectors: list[Selector]) -> tuple[list[str], list[str]]:
    """Failures and notes. `remaining` is every composed name still on offer anywhere.

    An exact name fails when nothing else offers it. A pattern fails only when it
    selected something before and matches nothing now, the compose error
    `matches nothing`. A pattern that keeps a match loses sources silently, so it
    is reported without failing: a prune of one `coding-*` source is routine.
    """
    failures: list[str] = []
    notes: list[str] = []
    for sel in sorted(selectors, key=lambda s: (s.repo, s.path, s.line)):
        lost = sorted(n for n in removed if fnmatch.fnmatchcase(n, sel.pattern))
        if not lost:
            continue
        where = f"{sel.repo} {sel.path}:{sel.line}: role {sel.role} selects {sel.pattern!r}"
        if not any(c in sel.pattern for c in GLOB_CHARS):
            if sel.pattern not in remaining:
                failures.append(f"{where}, which this change deletes. Change that selector first, or keep the source.")
        elif not any(fnmatch.fnmatchcase(n, sel.pattern) for n in remaining):
            failures.append(f"{where}, and this change deletes the last source it matched ({', '.join(lost)}).")
        else:
            notes.append(f"{where}, and loses {len(lost)} source(s) to this change: {', '.join(lost)}")
    return failures, notes


def owner_and_name(root: Path, owner: str | None, name: str | None) -> tuple[str, str]:
    slug = os.environ.get("GITHUB_REPOSITORY", "")
    if not slug:
        url = subprocess.run(
            ["git", "remote", "get-url", "origin"], cwd=root, capture_output=True, text=True
        ).stdout.strip()
        slug = "/".join(url.removesuffix(".git").replace(":", "/").split("/")[-2:])
    parts = slug.split("/")
    return owner or parts[0], name or parts[-1]


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0])
    parser.add_argument("--base", default="origin/main", help="the ref this change is judged against")
    parser.add_argument("--owner", help="the organisation whose repositories consume (default: this repository's owner)")
    parser.add_argument("--repo", help="this repository's name, left out of the survey (default: from the remote)")
    args = parser.parse_args(argv)
    root = Path.cwd()
    owner, name = owner_and_name(root, args.owner, args.repo)

    merge_base = subprocess.run(
        ["git", "merge-base", "HEAD", args.base], cwd=root, capture_output=True, text=True
    )
    if merge_base.returncode != 0:
        sys.stderr.write(f"composed-consumers: no merge base with {args.base}; fetch it first.\n")
        return 1
    removed = sources_at(root, merge_base.stdout.strip()) - sources_now(root)
    if not removed:
        print("composed-consumers: this change deletes no composed source")
        return 0

    token = os.environ.get("GH_TOKEN") or os.environ.get("GITHUB_TOKEN")
    if not token:
        sys.stderr.write(
            f"composed-consumers: {len(removed)} composed source(s) deleted, and no GH_TOKEN to read "
            f"{owner}'s roles.kdl files. Giving up here would pass an unchecked deletion.\n"
        )
        return 1

    selectors, provided, notes = survey(GitHub(token), owner, name)
    failures, warnings = judge(removed, sources_now(root) | provided, selectors)
    for line in notes + warnings:
        print(f"composed-consumers: note: {line}")
    if failures:
        for line in failures:
            sys.stderr.write(f"FAIL: {line}\n")
        sys.stderr.write(f"\n{len(failures)} composed source(s) still selected elsewhere.\n")
        return 1
    print(f"composed-consumers: {len(removed)} deleted, none still selected by name or left unmatched in {owner}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
