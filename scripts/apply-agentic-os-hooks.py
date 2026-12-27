#!/usr/bin/env python3
"""Roll out the agentic-os pre-commit hook suite to every catalog repo.

Inserts or refreshes one managed block in each consumer's `.pre-commit-config.yaml`
between marker comments, plus the managed `.gitattributes` block pinning LF. It
writes only into checkouts an estate owner holds ($PROJECTS_ROOT sets the root).
Targets come from the GitHub registry, and `--clone-missing` opens a pull request
in a repo with no checkout. `.agentic-os-ignore` opts a repo out.
See docs/pre-commit-hygiene.md.
"""
from __future__ import annotations

import argparse
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from agentic_os import config as cfg  # noqa: E402
from agentic_os import hook_catalog  # noqa: E402
from agentic_os import hook_registry  # noqa: E402

# Consumer pin is tag-derived at read time (see default_rev), not committed.
# FALLBACK_REV is the floor for tag-less checkouts. See docs/release.md.
FALLBACK_REV = "aos-precommit-v0.1.0"

REPO_ROOT = Path(__file__).resolve().parent.parent
VERSION_TAG_GLOB = "aos-precommit-v[0-9]*.[0-9]*.[0-9]*"
_VERSION_TAG_RE = re.compile(r"^aos-precommit-v\d+\.\d+\.\d+$")


def latest_release_tag() -> str | None:
    """Most recent aos-precommit-v<MAJOR>.<MINOR>.<PATCH> tag, or None.

    Reads git tags from the agentic-os checkout (REPO_ROOT), independent of the
    caller's cwd. Returns None when git is unavailable or no release tag is
    fetched (a shallow clone), letting default_rev() fall back to FALLBACK_REV.
    """
    try:
        out = subprocess.run(
            ["git", "tag", "--list", VERSION_TAG_GLOB, "--sort=-v:refname"],
            cwd=REPO_ROOT,
            capture_output=True,
            text=True,
            check=True,
        )
    except (subprocess.CalledProcessError, OSError):
        return None
    for line in out.stdout.splitlines():
        candidate = line.strip()
        if _VERSION_TAG_RE.match(candidate):
            return candidate
    return None


def default_rev() -> str:
    """The release tag consumers pin, resolved from git at runtime.

    Latest fetched tag, else the FALLBACK_REV floor. Derived rather than
    committed so the auto release pipeline cuts only a tag, never a per-push
    DEFAULT_REV bump commit.
    """
    return latest_release_tag() or FALLBACK_REV


# A repo carrying this marker at its root opts out of all baseline
# normalization, fail-closed. Remove the file to re-enroll.
IGNORE_MARKER = hook_catalog.IGNORE_MARKER

BEGIN_MARKER = "# BEGIN managed by agentic-os/scripts/apply-agentic-os-hooks.py"
END_MARKER = "# END managed by agentic-os/scripts/apply-agentic-os-hooks.py"

# Re-exported for this script's callers. agentic_os.hook_catalog owns the set.
VENDOR_ORGS = hook_catalog.VENDOR_ORGS

GITATTRIBUTES_FILE = ".gitattributes"
# `text=auto` alone still checks out CRLF under core.autocrlf=true. See
# docs/pre-commit-hygiene.md.
GITATTRIBUTES_RULES = [
    "* text=auto eol=lf",
    "*.bat text eol=crlf",
    "*.cmd text eol=crlf",
]

# Hook source. GitHub, because Forgejo is deleted and a hosted runner could never clone
# it. A rev must be a tag on GitHub.
AGENTIC_OS_REPO_URL = "https://github.com/coilyco/agentic-os"

# Upstream check-merge-conflict, displaced from the agentic-os catalog
# ; --assume-in-merge keeps the old always-scan behavior.
PRECOMMIT_HOOKS_REPO_URL = "https://github.com/pre-commit/pre-commit-hooks"
PRECOMMIT_HOOKS_REV = "v6.0.0"

# `rewrites` marks a hook that edits file content rather than reporting on it.
# Those are the ones a vendored tree opts out of. See vendored_exclude.
PRECOMMIT_HOOKS = [
    {"id": "trailing-whitespace", "rewrites": True},
    {"id": "end-of-file-fixer", "rewrites": True},
    {"id": "check-added-large-files", "args": ["--maxkb=2048"]},
    {"id": "check-merge-conflict", "args": ["--assume-in-merge"]},
    {"id": "check-case-conflict"},
    {"id": "check-illegal-windows-names"},
    {"id": "mixed-line-ending", "rewrites": True},
    # VS Code documents launch/tasks/settings.json as JSONC, so the whole
    # directory is comment-bearing by design and check-json cannot read it.
    {"id": "check-json", "exclude": r"(^|/)\.vscode/"},
    {"id": "check-toml"},
]

VENDORED_CONFIG_SECTION = "managed-hooks"

ACTIONLINT_REPO_URL = "https://github.com/rhysd/actionlint"
ACTIONLINT_REV = "v1.7.12"
GITHUB_WORKFLOW_FILES = r"^\.github/workflows/.*\.(ya?ml)$"
ACTIONLINT_CONFIG_REL = ".github/actionlint.yaml"

# No longer emitted. Still stripped so a consumer's old pin on the deleted Forgejo host
# goes away on the next apply.
RETIRED_REPO_URLS = ["https://code.forgejo.org/forgejo/runner"]

SHELLCHECK_REPO_URL = "https://github.com/shellcheck-py/shellcheck-py"
SHELLCHECK_REV = "v0.11.0.1"
SHELLCHECK_EXCLUDE = r"^shell/zshrc$"

TYPOS_REPO_URL = "https://github.com/crate-ci/typos"
TYPOS_REV = "v1.48.0"

MANAGED_REPO_URLS = [
    PRECOMMIT_HOOKS_REPO_URL,
    ACTIONLINT_REPO_URL,
    SHELLCHECK_REPO_URL,
    TYPOS_REPO_URL,
]

# Legacy managed-block markers from the prior per-hook stamping rollouts.
# Strip these when present so consumers end up with one upstream-ref block.
LEGACY_BLOCK_MARKERS = [
    ("# BEGIN managed by agentic-os-kai/scripts/apply-catalog-block-hook.py",
     "# END managed by agentic-os-kai/scripts/apply-catalog-block-hook.py"),
    ("# BEGIN managed by agentic-os-kai/scripts/apply-catalog-doc-size-hook.py",
     "# END managed by agentic-os-kai/scripts/apply-catalog-doc-size-hook.py"),
    ("# BEGIN managed by agentic-os-kai/scripts/apply-catalog-trifecta-hook.py",
     "# END managed by agentic-os-kai/scripts/apply-catalog-trifecta-hook.py"),
    ("# BEGIN managed by agentic-os-kai/scripts/apply-skill-discipline-hooks.py",
     "# END managed by agentic-os-kai/scripts/apply-skill-discipline-hooks.py"),
    ("# BEGIN managed by agentic-os-kai/scripts/apply-commit-msg-hook.py",
     "# END managed by agentic-os-kai/scripts/apply-commit-msg-hook.py"),
]

# Legacy stamped scripts to delete; validators ship from aos-precommit now.
LEGACY_STAMPED_SCRIPTS = [
    "scripts/check-catalog-block.py",
    "scripts/check-catalog-doc-size.py",
    "scripts/check-catalog-trifecta.py",
    "scripts/check-dead-links.py",
    "scripts/check-skills.py",
]

# Re-exported for this script's callers. agentic_os.hook_catalog owns the set.
DEFAULT_HOOK_IDS = hook_catalog.DEFAULT_HOOK_IDS
PER_REPO_HOOK_SKIPS = hook_catalog.PER_REPO_HOOK_SKIPS
ECO_HOOK_SKIPS = hook_catalog.ECO_HOOK_SKIPS
hook_ids_for = hook_catalog.hook_ids_for


def actionlint_args(repo_dir: Path | None) -> str:
    """The -config-file lines for a consumer that ships an actionlint config.

    Emitted only when the file exists: actionlint exits non-zero on a config
    path it cannot read, so an unconditional flag would break every consumer
    without one.
    """
    if repo_dir is None or not (repo_dir / ACTIONLINT_CONFIG_REL).is_file():
        return ""
    return (
        "\n        args:"
        "\n          - -config-file"
        f"\n          - {ACTIONLINT_CONFIG_REL}"
    )


def _exclude_line(hook: dict, vendored: str, repo_dir: Path | None = None) -> str:
    """A hook's fixed exclude plus any the repo declares, or its vendored trees.

    A hook carrying a fixed exclude used to return early, so a consumer could
    never add to it and check-json could gate a whole repo on one generated
    file nobody wrote (agentic-os#6892). `vendored` is not the lever for that:
    it means "do not rewrite", and reporting hooks read a vendored tree on
    purpose. `[tool.agentic-os.<hook-id>] excludes` is the surface every other
    catalog validator already reads, so this adds no new mechanism.
    """
    declared = cfg.load_excludes(hook["id"], repo_dir) if repo_dir is not None else []
    fixed = hook.get("exclude")
    if fixed or declared:
        patterns = ([fixed] if fixed else []) + [
            "^" + re.escape(t.rstrip("/")) + "/" for t in sorted(declared)
        ]
        joined = patterns[0] if len(patterns) == 1 else "(" + "|".join(patterns) + ")"
        return f"\n        exclude: {joined}"
    return vendored if hook.get("rewrites") else ""


def vendored_exclude(repo_dir: Path | None) -> str:
    """The `exclude:` line for the hooks that rewrite file content.

    A consumer lists upstream-owned path prefixes under
    `[tool.agentic-os.managed-hooks] vendored`. Stripping whitespace from a
    vendored tree is permanent drift against upstream that turns each re-sync
    into a conflict, and where a generator writes those files the fixer and
    the generator ping-pong forever. Reporting hooks still read the tree, so
    a secret or a broken JSON there is still caught.
    """
    if repo_dir is None:
        return ""
    trees = cfg.load_str_list(VENDORED_CONFIG_SECTION, "vendored", repo_dir)
    if not trees:
        return ""
    alternatives = "|".join(re.escape(t.rstrip("/")) + "/" for t in sorted(trees))
    return f"\n        exclude: ^({alternatives})"


def managed_block(
    rev: str, hook_ids: list[str] | None = None, repo_dir: Path | None = None
) -> str:
    ids = hook_ids if hook_ids is not None else DEFAULT_HOOK_IDS
    hook_lines = "\n".join(f"      - id: {h}" for h in ids)
    vendored = vendored_exclude(repo_dir)
    precommit_hook_lines = "\n".join(
        "      - id: {id}{exclude}{args}".format(
            id=hook["id"],
            exclude=_exclude_line(hook, vendored, repo_dir),
            args=(
                f"\n        args: [{', '.join(hook['args'])}]"
                if "args" in hook
                else ""
            ),
        )
        for hook in PRECOMMIT_HOOKS
    )
    return f"""\
  {BEGIN_MARKER}
  - repo: {AGENTIC_OS_REPO_URL}
    rev: {rev}
    hooks:
{hook_lines}
  - repo: {PRECOMMIT_HOOKS_REPO_URL}
    rev: {PRECOMMIT_HOOKS_REV}
    hooks:
{precommit_hook_lines}
  - repo: {ACTIONLINT_REPO_URL}
    rev: {ACTIONLINT_REV}
    hooks:
      - id: actionlint{actionlint_args(repo_dir)}
        files: {GITHUB_WORKFLOW_FILES}
  - repo: {SHELLCHECK_REPO_URL}
    rev: {SHELLCHECK_REV}
    hooks:
      - id: shellcheck
        exclude: {SHELLCHECK_EXCLUDE}
        args: [--severity=error]
  - repo: {TYPOS_REPO_URL}
    rev: {TYPOS_REV}
    hooks:
      - id: typos
        # Report, do not rewrite. --force-exclude keeps _typos.toml binding.
        args: [--force-exclude]
  {END_MARKER}
"""


DOCUMENT_OPENER = "repos:"


def render_config(before: str, block: str, after: str = "") -> str:
    """The one rendering both the create and refresh paths use.

    A blank line separates hand-written content from the managed block, and
    there is nothing to separate when `before` is only the document opener.
    Two renderings meant a fresh config always reported `updated` on its next
    refresh and only settled on the third run. See agentic-os#985.
    """
    before = before.rstrip()
    after = after.lstrip("\n")
    separator = "\n\n" if before and before != DOCUMENT_OPENER else "\n"
    return before + separator + block + after


def empty_config_template(
    rev: str, hook_ids: list[str] | None = None, repo_dir: Path | None = None
) -> str:
    return render_config(DOCUMENT_OPENER, managed_block(rev, hook_ids, repo_dir))


def list_local_repo_dirs() -> list[Path]:
    """Every git working tree checked out under ~/projects/<org>/*.

    Owner-agnostic by design: this is a local-fleet tool (it runs
    `pre-commit install` inside each checkout), so the on-disk set is both
    the authoritative candidate list and the only set it can act on. Driving
    off disk via config.iter_workspace_repos() instead of `gh repo list
    <single-owner>` (or a single hardcoded org dir) means the org migration
    (into coilyco, and before it coilyco-bridge / coilyco-flight-deck) can't silently strand repos.
    apply_to_repo() still filters the source repo, the opt-out marker, and
    non-git dirs; --skip handles one-off exclusions.
    """
    return cfg.iter_workspace_repos()


def strip_legacy_blocks(text: str) -> tuple[str, int]:
    """Drop every legacy per-hook managed block. Returns (new_text, n_removed)."""
    removed = 0
    for begin, end in LEGACY_BLOCK_MARKERS:
        pattern = re.compile(
            re.escape(begin) + r".*?" + re.escape(end) + r"\n?",
            re.DOTALL,
        )
        new_text, n = pattern.subn("", text)
        if n:
            removed += n
            text = new_text
    for repo_url in [*MANAGED_REPO_URLS, *RETIRED_REPO_URLS]:
        lines = text.splitlines(keepends=True)
        new_lines: list[str] = []
        skipping = False
        stripped_here = 0
        for line in lines:
            if skipping:
                if re.match(r"^\s{2}-\s+repo:\s+", line):
                    skipping = False
                else:
                    continue
            if re.match(rf"^\s{{2}}-\s+repo:\s+{re.escape(repo_url)}\s*$", line):
                skipping = True
                stripped_here += 1
                continue
            new_lines.append(line)
        if stripped_here:
            removed += stripped_here
            text = "".join(new_lines)
    text = re.sub(r"\n{3,}", "\n\n", text)
    return text, removed


def upsert_managed_block(
    config_path: Path, rev: str, hook_ids: list[str] | None = None
) -> tuple[str, int]:
    """Insert or refresh the agentic-os upstream-ref block.

    Returns (status, legacy_blocks_removed).
    """
    repo_dir = config_path.parent
    if not config_path.exists():
        config_path.write_text(empty_config_template(rev, hook_ids, repo_dir))
        return "created", 0

    original_text = config_path.read_text()
    block = managed_block(rev, hook_ids, repo_dir)
    if BEGIN_MARKER in original_text and END_MARKER in original_text:
        before, _, rest = original_text.partition(BEGIN_MARKER)
        _, _, after = rest.partition(END_MARKER)
        before, removed_before = strip_legacy_blocks(before)
        after, removed_after = strip_legacy_blocks(after)
        legacy_removed = removed_before + removed_after
        new_text = render_config(before, block, after)
        if new_text == original_text:
            return "unchanged", legacy_removed
        config_path.write_text(new_text)
        return "updated", legacy_removed

    text, legacy_removed = strip_legacy_blocks(original_text)
    if not text.endswith("\n"):
        text += "\n"
    text += block
    config_path.write_text(text)
    return "appended", legacy_removed


def drop_legacy_stamped_scripts(repo_dir: Path) -> list[str]:
    """Delete stamped check-*.py copies from the consumer's scripts/ dir."""
    dropped: list[str] = []
    for rel in LEGACY_STAMPED_SCRIPTS:
        p = repo_dir / rel
        if p.is_file():
            p.unlink()
            dropped.append(rel)
    return dropped


def ensure_code_comments_exclude(repo_dir: Path) -> str | None:
    """Exempt the config this script writes from the code-comments hook.

    The managed block is delimited by marker comments that sit mid-file by
    construction, which is exactly the shape code-comments rejects. Every
    consumer was hand-adding the same exclude after adoption.
    """
    section = "code-comments"
    entry = 'excludes = [".pre-commit-config.yaml"]'
    reason = (
        "# The managed markers are stamped inside the pre-commit YAML and\n"
        "# cannot form a single top-of-file comment block.\n"
    )
    pyproject = repo_dir / "pyproject.toml"
    if pyproject.is_file():
        text = pyproject.read_text()
        header = f"[tool.agentic-os.{section}]"
        if header in text:
            return None
        pyproject.write_text(
            text.rstrip("\n") + "\n\n" + reason + header + "\n" + entry + "\n"
        )
        return "pyproject.toml"
    fallback = repo_dir / ".agentic-os.toml"
    text = fallback.read_text() if fallback.is_file() else ""
    header = f"[{section}]"
    if header in text:
        return None
    body = (text.rstrip("\n") + "\n\n") if text.strip() else ""
    fallback.write_text(body + reason + header + "\n" + entry + "\n")
    return ".agentic-os.toml"


def gitattributes_block(repo_dir: Path | None) -> str:
    """The managed eol rules, plus `-text` for every declared vendored tree.

    A vendored tree keeps upstream's bytes exactly, so it opts out of eol
    translation rather than taking the fleet's. This reuses the same
    `vendored` declaration the fixer excludes read.
    """
    lines = list(GITATTRIBUTES_RULES)
    trees = (
        cfg.load_str_list(VENDORED_CONFIG_SECTION, "vendored", repo_dir)
        if repo_dir is not None
        else []
    )
    for tree in sorted(trees):
        lines.append(f"{tree.rstrip('/')}/** -text")
    body = "\n".join(lines)
    return f"{BEGIN_MARKER}\n{body}\n{END_MARKER}\n"


def _with_gitattributes_block(before: str, block: str, after: str) -> str:
    """One shape for create, prepend, and refresh, so a re-run is a no-op."""
    tail = after.lstrip("\n")
    return before + block + ("\n" + tail if tail else "")


def _gitattributes_plan(repo_dir: Path) -> str | None:
    """What ensure_gitattributes would do, without writing it."""
    path = repo_dir / GITATTRIBUTES_FILE
    if not path.is_file():
        return "create"
    text = path.read_text(encoding="utf-8")
    if BEGIN_MARKER not in text or END_MARKER not in text:
        return "prepend"
    before, _, rest = text.partition(BEGIN_MARKER)
    _, _, after = rest.partition(END_MARKER)
    current = _with_gitattributes_block(before, gitattributes_block(repo_dir), after)
    return None if current == text else "refresh"


def ensure_gitattributes(repo_dir: Path) -> str | None:
    """Insert or refresh the managed eol block, leaving local rules alone."""
    path = repo_dir / GITATTRIBUTES_FILE
    block = gitattributes_block(repo_dir)
    if not path.is_file():
        path.write_text(block, encoding="utf-8", newline="\n")
        return "created"
    text = path.read_text(encoding="utf-8")
    if BEGIN_MARKER in text and END_MARKER in text:
        before, _, rest = text.partition(BEGIN_MARKER)
        _, _, after = rest.partition(END_MARKER)
        new_text = _with_gitattributes_block(before, block, after)
        if new_text == text:
            return None
        path.write_text(new_text, encoding="utf-8", newline="\n")
        return "updated"
    # First, never last: git takes the last matching pattern per attribute, so a
    # general `*` rule below a repo's own LFS or eol lines would override them.
    path.write_text(
        _with_gitattributes_block("", block, text), encoding="utf-8", newline="\n"
    )
    return "prepended"


def install_pre_commit_hooks(repo_dir: Path) -> str:
    result = subprocess.run(
        [
            "pre-commit", "install",
            "--hook-type", "pre-commit",
            "--hook-type", "commit-msg",
            "--hook-type", "prepare-commit-msg",
            "--hook-type", "pre-push",
        ],
        cwd=repo_dir, capture_output=True, text=True, check=False,
    )
    if result.returncode != 0:
        return f"install-failed: {result.stderr.strip()}"
    return "installed"


def apply_to_repo(
    repo_dir: Path, rev: str, dry_run: bool, install_hooks: bool = True
) -> tuple[str, str]:
    repo = repo_dir.name
    out, why = hook_catalog.opted_out(repo_dir)
    if out:
        return ("skipped", why)
    if not repo_dir.is_dir():
        return ("skipped", "not checked out locally")
    if not (repo_dir / ".git").exists():
        return ("skipped", "not a git working tree")
    # The source repo dogfoods through `repo: local`, so writing the managed
    # block would duplicate every hook id. Its git hooks still install.
    if repo == hook_catalog.SOURCE_REPO:
        if dry_run:
            return ("dryrun", "install hooks only, config is hand-maintained")
        status = install_pre_commit_hooks(repo_dir)
        return ("applied", f"config untouched (source repo), {status}")

    config_path = repo_dir / ".pre-commit-config.yaml"
    hook_ids = hook_ids_for(hook_catalog.repo_key(repo_dir))

    if dry_run:
        if not config_path.exists():
            yaml_status = "would create config"
        else:
            text = config_path.read_text()
            n_legacy = sum(
                1 for begin, _ in LEGACY_BLOCK_MARKERS if begin in text
            )
            has_managed = BEGIN_MARKER in text
            parts = []
            if has_managed:
                parts.append("refresh agentic-os block")
            else:
                parts.append("insert agentic-os block")
            if n_legacy:
                parts.append(f"strip {n_legacy} legacy block(s)")
            n_stamped = sum(
                1 for rel in LEGACY_STAMPED_SCRIPTS if (repo_dir / rel).is_file()
            )
            if n_stamped:
                parts.append(f"drop {n_stamped} stamped script(s)")
            yaml_status = ", ".join(parts)
        attributes = _gitattributes_plan(repo_dir)
        if attributes:
            yaml_status = f"{yaml_status}, gitattributes {attributes}"
        return ("dryrun", yaml_status)

    yaml_status, legacy_removed = upsert_managed_block(config_path, rev, hook_ids)
    dropped = drop_legacy_stamped_scripts(repo_dir)
    excluded = ensure_code_comments_exclude(repo_dir)
    attributes = ensure_gitattributes(repo_dir)
    install_status = (
        install_pre_commit_hooks(repo_dir) if install_hooks else "hooks not installed"
    )
    parts = [yaml_status]
    if legacy_removed:
        parts.append(f"legacy-blocks={legacy_removed}")
    if dropped:
        parts.append(f"dropped={len(dropped)}")
    if excluded:
        parts.append(f"code-comments-exclude={excluded}")
    if attributes:
        parts.append(f"gitattributes={attributes}")
    parts.append(install_status)
    return ("applied", ", ".join(parts))


ROLLOUT_BRANCH_PREFIX = "aos/hook-rollout-"


def _git(repo_dir: Path, *args: str) -> subprocess.CompletedProcess:
    return subprocess.run(
        ["git", "-C", str(repo_dir), *args],
        capture_output=True, text=True, check=False,
    )


def apply_via_pull_request(
    repo: hook_registry.RegistryRepo, rev: str, dry_run: bool
) -> tuple[str, str]:
    """Land the suite in a repo with no checkout here, through a pull request.

    The clone is temporary and removed on every path. The commit runs whatever
    hooks the clone inherits, with no bypass, so a failing hook is reported as
    a failure. The pull request is left open for the consumer's own lane.
    """
    branch = f"{ROLLOUT_BRANCH_PREFIX}{rev}"
    if dry_run:
        return ("dryrun", f"would clone {repo.key} and open a pull request ({branch})")
    work = Path(tempfile.mkdtemp(prefix=f"aos-hooks-{repo.name}-"))
    try:
        clone = subprocess.run(
            ["gh", "repo", "clone", repo.key, str(work / repo.name), "--",
             "--depth", "1"],
            capture_output=True, text=True, check=False,
        )
        if clone.returncode != 0:
            return ("failed", f"clone failed: {clone.stderr.strip()}")
        checkout = work / repo.name
        action, detail = apply_to_repo(checkout, rev, False, install_hooks=False)
        if action == "skipped":
            return (action, detail)
        if not _git(checkout, "status", "--porcelain").stdout.strip():
            return ("current", "suite already matches")
        if _git(checkout, "ls-remote", "--exit-code", "--heads", "origin", branch).returncode == 0:
            return ("skipped", f"{branch} already pushed, merge or close it first")
        steps = [
            ("checkout", ["checkout", "-b", branch]),
            ("add", ["add", "-A"]),
            ("commit", ["commit", "-q", "-m",
                        f"chore: roll out the agentic-os hook suite {rev} (COI-114)"]),
            ("push", ["push", "-q", "origin", branch]),
        ]
        for label, args in steps:
            done = _git(checkout, *args)
            if done.returncode != 0:
                return ("failed", f"{label} failed: {done.stderr.strip()}")
        pr = subprocess.run(
            ["gh", "pr", "create", "--repo", repo.key, "--head", branch,
             "--title", f"Roll out the agentic-os hook suite {rev}",
             "--body", f"COI-114. Applies the managed hook block from {rev}."],
            capture_output=True, text=True, check=False,
        )
        if pr.returncode != 0:
            return ("failed", f"branch {branch} pushed, pull request failed: {pr.stderr.strip()}")
        return ("pull-request", pr.stdout.strip())
    finally:
        shutil.rmtree(work, ignore_errors=True)


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=(__doc__ or "").splitlines()[0])
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("--repo", help="apply to a single repo by name")
    ap.add_argument("--skip", nargs="*", default=[])
    ap.add_argument(
        "--rev",
        default=None,
        help="aos-precommit release tag to pin (default: latest package tag, "
        f"else {FALLBACK_REV})",
    )
    ap.add_argument(
        "--clone-missing",
        action="store_true",
        help="open a pull request in each registry repo with no checkout here",
    )
    ap.add_argument(
        "--no-registry",
        action="store_true",
        help="walk only the checkouts on disk, skipping the GitHub registry",
    )
    args = ap.parse_args(argv)
    if args.rev is None:
        args.rev = default_rev()

    all_dirs = list_local_repo_dirs()
    skip = set(args.skip)
    if args.repo:
        repos = [d for d in all_dirs if d.name == args.repo]
    else:
        repos = [d for d in all_dirs if d.name not in skip]

    missing: list[hook_registry.RegistryRepo] = []
    registry_error = ""
    if not args.no_registry:
        try:
            registry = hook_registry.registry_repos()
        except hook_registry.RegistryError as exc:
            registry, registry_error = [], str(exc)
        missing = hook_registry.missing_checkouts(
            registry, {hook_catalog.repo_key(d) for d in all_dirs}
        )
        missing = [
            r for r in missing
            if r.name not in skip and (not args.repo or r.name == args.repo)
        ]

    if args.repo and not repos and not missing:
        print(
            f"No repo named {args.repo!r} checked out under "
            f"{cfg.projects_root()} or listed in the registry"
        )
        return 1

    print(
        f"Rolling out aos-precommit suite "
        f"(rev={args.rev}) to {len(repos)} checkout(s) and "
        f"{len(missing)} non-resident repo(s)"
    )
    if args.dry_run:
        print("(dry run)")
    print()

    counts: dict[str, int] = {}
    failed = False
    for repo_dir in repos:
        action, detail = apply_to_repo(repo_dir, args.rev, args.dry_run)
        counts[action] = counts.get(action, 0) + 1
        print(f"  {repo_dir.name:24} {action:8} {detail}")

    for repo in missing:
        if args.clone_missing:
            action, detail = apply_via_pull_request(repo, args.rev, args.dry_run)
        else:
            action, detail = (
                "missing", "no checkout here, rerun with --clone-missing for a pull request"
            )
        failed = failed or action in ("failed", "missing")
        counts[action] = counts.get(action, 0) + 1
        print(f"  {repo.key:24} {action:8} {detail}")

    if registry_error:
        failed = True
        print(f"  registry unavailable, non-resident repos unchecked: {registry_error}")

    print()
    print("Summary:", ", ".join(f"{k}={v}" for k, v in counts.items()))
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
