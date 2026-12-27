#!/usr/bin/env python3
"""Assert every `repo-<name>` pointer skill is auto-generated, never hand-edited.

Regenerates each one offline from its own frontmatter and fails on drift in the
body or frontmatter, and on a description that skipped the cleaning step.
A pointer naming this repository must also carry an owner one of its git remotes
has, so a configured `org` left behind by a move cannot pass (COI-2456).
Prefix-driven and categories.yaml-independent, so it fires in every consumer repo
and no-ops where there is no skills surface. See docs/features-agents.md.
"""

from __future__ import annotations

import subprocess
import sys
from pathlib import Path
from typing import NoReturn

from agentic_os.config import get_str_option, is_enabled
from agentic_os.generators.generate_repo_pointer_skill import (
    ANY_BANNER,
    DEFAULT_ORG,
    SKILL_PREFIX,
    check_drift,
    detect_banner,
    pointer_target,
)
from agentic_os.hook_catalog import HOSTED_REPO
from agentic_os.pre_commit.tree import carries_content

HOOK_ID = "repo-pointer-skills"
TRACKER = "docs/features-agents.md"

SKILLS_DIR_CANDIDATES = (".agents/skills", ".claude/skills", "skills")

REGEN_HINT = (
    "  regenerate: gh repo view <owner>/<name> --json description,repositoryTopics "
    "| python -m agentic_os.generators.generate_repo_pointer_skill <name> --from-json - --repo-root <repo>"
)


def fail(msgs: list[str]) -> NoReturn:
    for m in msgs:
        print(f"check-{HOOK_ID}: {m}", file=sys.stderr)
    print(REGEN_HINT, file=sys.stderr)
    print(f"  see {TRACKER} for schema", file=sys.stderr)
    sys.exit(1)


def remote_owners(root: Path) -> dict[str, set[str]]:
    """Repository name to the owners this checkout's hosted remotes give it, lowercased."""
    listed = subprocess.run(
        ["git", "-C", str(root), "remote", "-v"],
        capture_output=True, text=True, check=False, timeout=10,
    )
    owners: dict[str, set[str]] = {}
    for line in listed.stdout.splitlines():
        hosted = HOSTED_REPO.match(line.split()[1])
        if hosted:
            name = hosted.group(2).removesuffix(".git").lower()
            owners.setdefault(name, set()).add(hosted.group(1).lower())
    return owners


def check_self_owner(skill_dir_name: str, text: str, owners: dict[str, set[str]]) -> list[str]:
    target = pointer_target(text)
    if target is None:
        return []
    org, name = target
    held = owners.get(name.lower())
    if not held or org.lower() in held:
        return []
    return [
        f"{skill_dir_name}/SKILL.md: names {org}/{name}, but this repo's remote owner is "
        f"{', '.join(sorted(held))}. Set [tool.agentic-os.{HOOK_ID}] org to it and "
        "regenerate. In a fork, add the upstream remote."
    ]


def banner_expectation(text: str, owners: dict[str, set[str]], root: Path):
    """What this checkout's tree says the note must be, for a pointer naming this repo.

    A copy of another repo's pointer sits here too, and this tree knows nothing
    of that repo's art, so it is taken as committed (COI-107).
    """
    target = pointer_target(text)
    if target is None or target[1].lower() not in owners:
        return ANY_BANNER
    return detect_banner(root)


def find_skills_dir(root: Path) -> Path | None:
    for candidate in SKILLS_DIR_CANDIDATES:
        d = root / candidate
        if d.is_dir():
            return d
    return None


def main() -> int:
    if not is_enabled(HOOK_ID):
        print(f"{HOOK_ID}: disabled by repo config")
        return 0

    root = Path.cwd()
    skills_dir = find_skills_dir(root)
    if skills_dir is None:
        return 0

    org = get_str_option(HOOK_ID, "org", DEFAULT_ORG, repo_root=root)
    owners = remote_owners(root)
    failures: list[str] = []
    for d in sorted(skills_dir.glob(f"{SKILL_PREFIX}*")):
        if not d.is_dir() or d.is_symlink():
            continue
        if not carries_content(d.relative_to(root), root):
            continue
        skill_md = d / "SKILL.md"
        if not skill_md.is_file():
            failures.append(f"{d.name} has no SKILL.md")
            continue
        text = skill_md.read_text()
        failures.extend(
            check_drift(d.name, text, org, banner_expectation(text, owners, root))
        )
        failures.extend(check_self_owner(d.name, text, owners))

    if failures:
        fail(failures)
    return 0


if __name__ == "__main__":
    sys.exit(main())
