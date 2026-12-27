"""Which catalog hooks ship to which repo, and which of them can ever fire.

The applier writes this set into every consumer block and the coverage audit
checks against it. A second derivation of either fact makes the two disagree
without erroring, which is what let agentic-os#7628 stand. See
docs/pre-commit-hygiene.md.
"""
from __future__ import annotations

import re
import subprocess
from pathlib import Path

from agentic_os.pre_commit.check_outbound_links import load_rules

REPO_ROOT = Path(__file__).resolve().parent.parent
HOOKS_FILE = REPO_ROOT / ".pre-commit-hooks.yaml"

# Org dirs of upstream checkouts nobody here owns, so the rollout writes
# nothing into them and the audit expects nothing of them.
VENDOR_ORGS = {"StrangeLoopGames"}

# A repo carrying this file has opted out, fail-closed.
IGNORE_MARKER = ".agentic-os-ignore"

# The authoring repo wires every validator as `repo: local`, so the rollout
# writes it no block and it still owes coverage. docs/pre-commit-hygiene.md.
SOURCE_REPO = "agentic-os"

# Hand-editable. DEFAULT_REV tracks the newest tag on its own, so REMOVING an
# id here must land with the release that drops it.
DEFAULT_HOOK_IDS = [
    "catalog-trifecta",
    "documentation-placement",
    "documentation-size",
    "context-load-points",
    "code-comments",
    "actions-run-one-line",
    "source-doc-refs",
    "check-skills",
    # Sibling of check-skills over .agents/composed, authored here and never
    # shipped, so aosk grew six unselected sources green. Inert without one.
    "check-composed-skills",
    "dead-cross-links",
    "repo-pointer-skills",
    "misplaced-skills",
    "pr-guard",
    # Three that enforce rules the global AGENTS.md already binds everywhere,
    # wired here late and rolled out only now. Consumers see new failures.
    "brand-case",
    "leak-guard",
    # Inert until a repo declares [tool.agentic-os.kit-tokens] (COI-1247).
    "kit-tokens",
    # Added last: aos wired this one locally and consumers never got it, so the
    # block drifted everywhere while the authoring repo stayed current.
    "git-workflow",
]

# Per-repo opt-outs, keyed `<owner>/<repo>` since a basename is not unique
# (agentic-os#7635). eco-* skips are prefix-keyed below.
PER_REPO_HOOK_SKIPS: dict[str, set[str]] = {
    # Both monorepos keep the docs shape of the repos they absorbed, so the two docs
    # hooks wait on a layout migration (COI-5480).
    "coilyco/eco-app": {"documentation-placement", "documentation-size"},
    "coilyco/eco-ops": {"documentation-placement", "documentation-size"},
}
# typos is absent by design: managed_block() emits it unconditionally, so an
# entry here never fires. Vendored trees go in the repo's _typos.toml.
ECO_HOOK_SKIPS = {"code-comments"}
# Owner-qualified, and the hyphen matters: a bare "eco" prefix also matches
# ecommerce-shaped names that have nothing to do with the Eco game.
ECO_REPO_PREFIX = "coilyco/eco-"

_REMOTE_OWNER_REPO = re.compile(r"[:/]([^/:\s]+)/([^/\s]+?)(?:\.git)?/?$")
# Only a remote on a host names an owner. A local path or file:// origin does not.
HOSTED_REPO = re.compile(r"^(?:[\w+.-]+://(?!/)[^/]+/|(?:[\w.-]+@)?[\w.-]{2,}:(?!/))([^/]+)/([^/]+)")
# HOSTED_REPO with the host captured, for the one question it cannot answer: an
# owner name is only an estate owner on an estate host.
_ORIGIN_HOST_OWNER = re.compile(
    r"^(?:[\w+.-]+://(?!/)(?:[^@/]*@)?([^/:]+)(?::\d+)?/|(?:[\w.-]+@)?([\w.-]{2,}):(?!/))([^/]+)/"
)


def _origin_url(repo_dir: Path) -> str:
    result = subprocess.run(
        ["git", "-C", str(repo_dir), "remote", "get-url", "origin"],
        capture_output=True, text=True, check=False, timeout=10,
    )
    return result.stdout.strip() if result.returncode == 0 else ""


def repo_key(repo_dir: Path) -> str:
    """The `<owner>/<repo>` address of a checkout, from its origin remote.

    The on-disk org dir is not the owner: a checkout under a retired
    `coilyco-bridge/` dir has a `coilyco` remote, so the parent name would key
    the same repo differently per host. A checkout with no readable origin
    falls back to its directory pair, which is only as unique as the layout.
    """
    match = _REMOTE_OWNER_REPO.search(_origin_url(repo_dir))
    if match:
        return f"{match.group(1)}/{match.group(2)}"
    return f"{repo_dir.parent.name}/{repo_dir.name}"


def hook_ids_for(key: str) -> list[str]:
    """Hook ids that ship to the repo at `key`, which is `<owner>/<repo>`.

    A bare basename raises: it would match no skip and quietly ship every hook
    to a repo that opted out of some.
    """
    if "/" not in key:
        raise ValueError(f"hook_ids_for wants '<owner>/<repo>', got {key!r}")
    skips: set[str] = set(PER_REPO_HOOK_SKIPS.get(key, set()))
    if key.startswith(ECO_REPO_PREFIX):
        skips |= ECO_HOOK_SKIPS
    return [h for h in DEFAULT_HOOK_IDS if h not in skips]


def opted_out(repo_dir: Path) -> tuple[bool, str]:
    """Whether this checkout is outside the suite entirely, and why.

    Where a checkout sits grants nothing: an origin whose owner is not one of
    the estate's `estate_orgs`, or whose host is not one of its `estate_hosts`,
    is somebody else's tree (COI-28, COI-950). A checkout with no origin or a
    local-path origin names no owner and stays in scope.

    Vendor clones and marker files owe no coverage, so the audit reports them
    as exempt rather than as gaps.

    This is the one gate for every fleet-wide mutator in this repo, and any new
    one calls it before it reads or writes. scripts/apply-git-workflow.py did
    not, and wrote a managed block into a repo carrying the marker
    (agentic-os#6894), which is the failure a shared helper exists to prevent.
    """
    if repo_dir.parent.name in VENDOR_ORGS:
        return True, f"vendor org ({repo_dir.parent.name})"
    if (repo_dir / IGNORE_MARKER).exists():
        return True, f"opted out ({IGNORE_MARKER})"
    origin = _ORIGIN_HOST_OWNER.match(_origin_url(repo_dir))
    if origin:
        host = (origin.group(1) or origin.group(2)).lower()
        owner = origin.group(3)
        rules = load_rules()
        if owner.lower() not in {org.lower() for org in rules["estate_orgs"]}:
            return True, f"not an estate owner ({owner})"
        # A mirror under an estate-looking owner name on another host is not ours.
        if host not in {h.lower() for h in rules["estate_hosts"]}:
            return True, f"not an estate host ({host})"
    return False, ""


def ships_to(repo_dir: Path) -> bool:
    """Whether the rollout renders the managed block into this checkout.

    Narrower than owing coverage: the source repo gets no block and is still
    audited, because a hand-maintained config drifts too (agentic-os#7634).
    """
    return not opted_out(repo_dir)[0] and repo_dir.name != SOURCE_REPO


# A hook that reads a spec file checks nothing without it and pre-commit still
# renders it Passed. Roots mirror check_skill.detect_skills_dir, longest first.
SPEC_REQUIRED: dict[str, tuple[tuple[str, ...], str, str]] = {
    "check-skills": (
        (".agents/skills", ".claude/skills", "skills"),
        "categories.yaml",
        "SKILL.md",
    ),
}


def unarmed_spec_hooks(repo_dir: Path, referenced: set[str]) -> list[str]:
    """Ids this repo runs that have no spec to read, so they evaluate nothing.

    Distinct from a missing hook, which is visibly absent, and from a
    manual-only one, which never runs. This one runs, passes, and checks
    nothing, so only a filesystem look tells it apart from real coverage.
    """
    from agentic_os.generators.generate_repo_pointer_skill import SKILL_PREFIX

    out: list[str] = []
    for hook_id, (roots, spec_name, entrypoint) in sorted(SPEC_REQUIRED.items()):
        if hook_id not in referenced:
            continue
        for root in roots:
            base = repo_dir / root
            if not base.is_dir():
                continue
            owned = [p for p in base.glob(f"*/{entrypoint}")]
            # repo-pointer-skills owns a generated pointer, so a tree of
            # nothing else has no check going unperformed. docs/FEATURES.md.
            hand_written = [
                p for p in owned if not p.parent.name.startswith(SKILL_PREFIX)
            ]
            if hand_written and not (base / spec_name).is_file():
                out.append(f"{hook_id}: no {root}/{spec_name}")
            break
    return out


def hook_stages(hooks_file: Path | None = None) -> dict[str, list[str]]:
    """Declared stages per hook id, straight from the catalog definition."""
    import yaml

    path = hooks_file or HOOKS_FILE
    data = yaml.safe_load(path.read_text(encoding="utf-8")) or []
    return {h["id"]: list(h.get("stages") or []) for h in data if "id" in h}


# Cheap whole-repo validators declared at pre-push too (COI-1052), so a rebase
# cannot land red main. Heavy hooks stay off. docs/pre-commit-hygiene.md.
PRE_PUSH_HOOK_IDS = [
    "catalog-trifecta",
    "documentation-placement",
    "documentation-size",
    "context-load-points",
    "code-comments",
    "brand-case",
    "actions-run-one-line",
    "source-doc-refs",
    "repo-pointer-skills",
    "git-workflow",
    "misplaced-skills",
]


def missing_pre_push_ids(hooks_file: Path | None = None) -> list[str]:
    """Ids in PRE_PUSH_HOOK_IDS whose catalog entry omits the pre-push stage."""
    stages = hook_stages(hooks_file)
    return [h for h in PRE_PUSH_HOOK_IDS if "pre-push" not in stages.get(h, [])]


def manual_only_ids(hooks_file: Path | None = None) -> set[str]:
    """Ids pre-commit runs only under `--hook-stage manual`."""
    return {
        hook_id
        for hook_id, stages in hook_stages(hooks_file).items()
        if stages and set(stages) <= {"manual"}
    }


def undeclared_shipped_ids(hooks_file: Path | None = None) -> list[str]:
    """Shipped ids the catalog does not define at all, so pre-commit errors."""
    declared = set(hook_stages(hooks_file))
    return [h for h in DEFAULT_HOOK_IDS if h not in declared]


def inert_shipped_ids(hooks_file: Path | None = None) -> list[str]:
    """Shipped ids that are manual-only, so every consumer carries a dead line.

    The rollout and the stage declaration have no shared check, so an id can sit
    in both and never run. docs/pre-commit-hygiene.md.
    """
    manual = manual_only_ids(hooks_file)
    return [h for h in DEFAULT_HOOK_IDS if h in manual]
