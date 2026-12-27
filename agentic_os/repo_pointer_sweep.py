#!/usr/bin/env python3
"""Compare each workspace repo's committed pointer description with GitHub's (COI-30).

The offline `repo-pointer-skills` hook re-renders a pointer from the pointer's own
description, so a stale description passes forever. Only a run that fetches the
live description can tell, and this is it. A fetch that fails never reads as a
match and never writes: the sweep exits 2 and `--write` changes nothing.
Exit 0 means in sync, 1 means a description differs. See docs/repo-pointer-sweep.md.
"""

from __future__ import annotations

import argparse
import json
import subprocess
import sys
from collections.abc import Callable
from dataclasses import dataclass
from pathlib import Path

from agentic_os import config as cfg
from agentic_os import hook_registry
from agentic_os.generators.generate_repo_pointer_skill import (
    SKILL_PREFIX,
    build_description,
    detect_banner,
    parse_frontmatter,
    pointer_target,
    render_skill,
    _extract_topics,
)

SKILLS_DIRS = (".agents/skills", ".claude/skills", "skills")
FETCH_TIMEOUT = 30

Fetch = Callable[[str, str], dict]
ReadFile = Callable[[str, str, str], str | None]


class FetchError(Exception):
    """GitHub did not give a description, so nothing is known about this repo."""


@dataclass
class Finding:
    repo: str
    skill: Path
    committed: str
    live: str | None = None
    error: str | None = None

    @property
    def differs(self) -> bool:
        return self.error is None and self.live != self.committed


def gh_fetch(org: str, name: str) -> dict:
    """`gh repo view` for one repo. Any failure raises, because an empty answer reads as none."""
    try:
        done = subprocess.run(
            ["gh", "repo", "view", f"{org}/{name}", "--json", "description,repositoryTopics"],
            capture_output=True, text=True, check=False, timeout=FETCH_TIMEOUT,
        )
    except FileNotFoundError as exc:
        raise FetchError("gh is not on PATH") from exc
    except subprocess.TimeoutExpired as exc:
        raise FetchError(f"timed out after {FETCH_TIMEOUT}s") from exc
    if done.returncode != 0:
        raise FetchError(f"gh exited {done.returncode}: {done.stderr.strip()[:200]}")
    try:
        payload = json.loads(done.stdout)
    except json.JSONDecodeError as exc:
        raise FetchError(f"gh printed no JSON: {exc}") from exc
    if not isinstance(payload, dict) or "description" not in payload:
        raise FetchError("gh answered with no description field")
    return payload


def gh_read(org: str, name: str, path: str) -> str | None:
    """One file from the default branch, or None when the repo has no such file."""
    try:
        done = subprocess.run(
            ["gh", "api", f"repos/{org}/{name}/contents/{path}",
             "-H", "Accept: application/vnd.github.raw+json"],
            capture_output=True, text=True, check=False, timeout=FETCH_TIMEOUT,
        )
    except FileNotFoundError as exc:
        raise FetchError("gh is not on PATH") from exc
    except subprocess.TimeoutExpired as exc:
        raise FetchError(f"timed out after {FETCH_TIMEOUT}s") from exc
    if done.returncode == 0:
        return done.stdout
    if "404" in done.stderr or "Not Found" in done.stderr:
        return None
    raise FetchError(f"gh exited {done.returncode}: {done.stderr.strip()[:200]}")


def self_pointers(repo: Path) -> list[tuple[Path, str, str]]:
    """`(SKILL.md, org, name)` for each pointer here that names this very checkout.

    A projected copy of another repo's pointer is that repo's to sweep.
    """
    found = []
    for candidate in SKILLS_DIRS:
        base = repo / candidate
        if not base.is_dir():
            continue
        for d in sorted(base.glob(f"{SKILL_PREFIX}*")):
            skill = d / "SKILL.md"
            if d.is_symlink() or not skill.is_file():
                continue
            target = pointer_target(skill.read_text())
            if target and target[1].lower() == repo.name.lower():
                found.append((skill, target[0], target[1]))
        break
    return found


def sweep(repos: list[Path], fetch: Fetch = gh_fetch) -> list[Finding]:
    findings = []
    for repo in repos:
        for skill, org, name in self_pointers(repo):
            try:
                committed = str(parse_frontmatter(skill.read_text()).get("description") or "")
            except ValueError as exc:
                findings.append(Finding(f"{org}/{name}", skill, "", error=str(exc)))
                continue
            try:
                payload = fetch(org, name)
            except FetchError as exc:
                findings.append(Finding(f"{org}/{name}", skill, committed, error=str(exc)))
                continue
            live = build_description(
                payload.get("description") or "", name, _extract_topics(payload)
            )
            findings.append(Finding(f"{org}/{name}", skill, committed, live=live))
    return findings


def sweep_github(
    registry: list[hook_registry.RegistryRepo],
    fetch: Fetch = gh_fetch,
    read: ReadFile = gh_read,
) -> list[Finding]:
    """The same comparison with no checkout: each repo's own pointer is read from GitHub."""
    findings = []
    for repo in registry:
        key = f"{repo.owner}/{repo.name}"
        try:
            found = next(
                (
                    (base, text) for base in SKILLS_DIRS
                    if (text := read(repo.owner, repo.name, f"{base}/{SKILL_PREFIX}{repo.name}/SKILL.md"))
                    is not None
                ),
                None,
            )
            if found is None or not _names_itself(found[1], repo.name):
                continue
            skill = Path(found[0]) / f"{SKILL_PREFIX}{repo.name}" / "SKILL.md"
            committed = str(parse_frontmatter(found[1]).get("description") or "")
            payload = fetch(repo.owner, repo.name)
        except (FetchError, ValueError) as exc:
            findings.append(Finding(key, Path(f"{SKILLS_DIRS[0]}/{SKILL_PREFIX}{repo.name}/SKILL.md"), "", error=str(exc)))
            continue
        live = build_description(payload.get("description") or "", repo.name, _extract_topics(payload))
        findings.append(Finding(key, skill, committed, live=live))
    return findings


def _names_itself(text: str, name: str) -> bool:
    target = pointer_target(text)
    return bool(target and target[1].lower() == name.lower())


def write_back(finding: Finding) -> None:
    org, name = finding.repo.split("/", 1)
    repo = finding.skill.parents[3]
    assert finding.live is not None
    finding.skill.write_text(render_skill(name, finding.live, org, detect_banner(repo)))


def report(findings: list[Finding]) -> None:
    failed = [f for f in findings if f.error]
    differ = [f for f in findings if f.differs]
    synced = [f for f in findings if f.error is None and not f.differs]
    print(f"pointer sweep: {len(findings)} pointers, {len(synced)} in sync, "
          f"{len(differ)} differ, {len(failed)} could not be fetched")
    for f in failed:
        print(f"  FETCH FAILED {f.repo}: {f.error}")
    for f in differ:
        print(f"  DIFFERS {f.repo}\n    committed: {f.committed}\n    github:    {f.live}")


def main(
    argv: list[str] | None = None, fetch: Fetch = gh_fetch, read: ReadFile = gh_read
) -> int:
    parser = argparse.ArgumentParser(prog="sweep-repo-pointers", description=__doc__)
    parser.add_argument("--write", action="store_true",
                        help="Regenerate each differing pointer. Writes nothing if any fetch failed.")
    parser.add_argument("--source", choices=["local", "github"], default="local",
                        help="local walks the workspace. github reads every registry repo, for CI.")
    parser.add_argument("--owner", action="append",
                        help="registry owner to read with --source github, repeatable")
    ns = parser.parse_args(argv)
    if ns.source == "github":
        if ns.write:
            parser.error("--write needs a checkout, so it only works with --source local")
        try:
            findings = sweep_github(hook_registry.registry_repos(ns.owner), fetch, read)
        except hook_registry.RegistryError as exc:
            print(f"sweep-repo-pointers: registry unreadable: {exc}", file=sys.stderr)
            return 2
    else:
        try:
            repos = cfg.iter_workspace_repos()
        except cfg.WorkspaceRootMissing as exc:
            print(f"sweep-repo-pointers: {exc}", file=sys.stderr)
            return 2
        findings = sweep(repos, fetch)
    report(findings)
    if any(f.error for f in findings):
        if ns.write:
            print("sweep-repo-pointers: a fetch failed, so nothing was written", file=sys.stderr)
        return 2
    differing = [f for f in findings if f.differs]
    if ns.write:
        for f in differing:
            write_back(f)
        print(f"wrote {len(differing)} pointers")
        return 0
    return 1 if differing else 0


if __name__ == "__main__":
    sys.exit(main())
