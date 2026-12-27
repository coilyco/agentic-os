"""Tests for the coverage audit's signal: what it expects, and what it can see."""
from __future__ import annotations

import importlib.util
import subprocess
from pathlib import Path

import pytest

from agentic_os import hook_catalog, hook_registry

SCRIPT = Path(__file__).resolve().parent.parent / "scripts" / "audit-pre-commit-coverage.py"


def _load_script():
    spec = importlib.util.spec_from_file_location("audit_pre_commit_coverage", SCRIPT)
    assert spec and spec.loader
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


@pytest.fixture(autouse=True)
def _offline_registry(monkeypatch):
    """The registry is GitHub, so tests that are not about it read an empty one."""
    monkeypatch.setattr(hook_registry, "registry_repos", lambda *a, **k: [])


ESTATE_HOST = hook_catalog.load_rules()["estate_hosts"][0]


def _checkout(path: Path, owner: str) -> Path:
    path.mkdir(parents=True)
    subprocess.run(["git", "init", "-q", str(path)], check=True)
    subprocess.run(
        ["git", "-C", str(path), "remote", "add", "origin",
         f"https://{ESTATE_HOST}/{owner}/{path.name}.git"],
        check=True,
    )
    return path


# agentic-os wires every validator it defines as `repo: local`, so the
# upstream-ref-only read reported the authoring repo as missing all of them.
def test_referenced_hook_ids_counts_locally_wired_hooks() -> None:
    audit = _load_script()
    config = """
repos:
  - repo: local
    hooks:
      - id: code-comments
      - id: brand-case
"""
    assert audit.referenced_hook_ids(config) == {"code-comments", "brand-case"}


def test_referenced_hook_ids_still_counts_the_upstream_ref() -> None:
    audit = _load_script()
    config = """
repos:
  - repo: https://github.com/coilyco/agentic-os
    rev: aos-precommit-v0.92.0
    hooks:
      - id: code-comments
"""
    assert audit.referenced_hook_ids(config) == {"code-comments"}


# Only agentic-os and local count. A third party shipping a colliding id must
# not satisfy the audit, or coverage reads as met by an unrelated hook.
def test_referenced_hook_ids_ignores_an_unrelated_upstream() -> None:
    audit = _load_script()
    config = """
repos:
  - repo: https://github.com/pre-commit/pre-commit-hooks
    hooks:
      - id: code-comments
"""
    assert audit.referenced_hook_ids(config) == set()


# The expected set is what the applier would write for that repo, so a
# deliberate per-repo skip must not read as a missing hook.
def test_audit_honours_per_repo_skips(monkeypatch) -> None:
    audit = _load_script()
    from agentic_os import hook_catalog

    monkeypatch.setitem(
        hook_catalog.PER_REPO_HOOK_SKIPS, "coilyco/lore", {"repo-pointer-skills"}
    )

    expected = hook_catalog.hook_ids_for("coilyco/lore")
    config = "repos:\n  - repo: local\n    hooks:\n" + "".join(
        f"      - id: {h}\n" for h in expected
    )
    result = audit.audit_config("lore", config, expected)
    assert result["status"] == "ok", result
    assert "repo-pointer-skills" not in expected


# The audit has to see this from the filesystem: the config that runs the hook
# looks identical whether or not a spec exists for it to read.
def test_the_audit_reports_a_hook_with_no_spec(tmp_path, monkeypatch, capsys) -> None:
    audit = _load_script()
    from agentic_os import hook_catalog

    repo = _checkout(tmp_path / "lore", "coilyco")
    (repo / ".agents" / "skills" / "lore-x").mkdir(parents=True)
    (repo / ".agents" / "skills" / "lore-x" / "SKILL.md").write_text("x")
    ids = hook_catalog.hook_ids_for("coilyco/lore")
    (repo / ".pre-commit-config.yaml").write_text(
        "repos:\n  - repo: local\n    hooks:\n"
        + "".join(f"      - id: {h}\n" for h in ids)
    )

    monkeypatch.setattr(audit.cfg, "iter_workspace_repos", lambda: [repo])
    monkeypatch.setattr(audit, "_print_freshness", lambda dirs: None)

    code = audit.main([])
    out = capsys.readouterr().out

    assert "== unarmed (1) ==" in out
    assert "check-skills: no .agents/skills/categories.yaml" in out
    assert code == 1


def test_the_audit_is_quiet_once_the_spec_lands(tmp_path, monkeypatch, capsys) -> None:
    audit = _load_script()
    from agentic_os import hook_catalog

    repo = _checkout(tmp_path / "lore", "coilyco")
    (repo / ".agents" / "skills" / "lore-x").mkdir(parents=True)
    (repo / ".agents" / "skills" / "lore-x" / "SKILL.md").write_text("x")
    (repo / ".agents" / "skills" / "categories.yaml").write_text("x")
    ids = hook_catalog.hook_ids_for("coilyco/lore")
    (repo / ".pre-commit-config.yaml").write_text(
        "repos:\n  - repo: local\n    hooks:\n"
        + "".join(f"      - id: {h}\n" for h in ids)
    )

    monkeypatch.setattr(audit.cfg, "iter_workspace_repos", lambda: [repo])
    monkeypatch.setattr(audit, "_print_freshness", lambda dirs: None)

    audit.main([])

    assert "unarmed" not in capsys.readouterr().out


# The audit read a basename, so one skip covered every checkout of that name.
# Two `lore` checkouts under different owners must be expected to ship differently.
def test_the_audit_expects_different_hooks_of_same_named_repos(
    tmp_path, monkeypatch, capsys
) -> None:
    audit = _load_script()
    from agentic_os import hook_catalog

    monkeypatch.setitem(
        hook_catalog.PER_REPO_HOOK_SKIPS, "coilyco/lore", {"repo-pointer-skills"}
    )

    ours = _checkout(tmp_path / "a" / "lore", "coilyco")
    theirs = _checkout(tmp_path / "b" / "lore", "coilysiren")
    skipped = hook_catalog.hook_ids_for("coilyco/lore")
    for repo in (ours, theirs):
        (repo / ".pre-commit-config.yaml").write_text(
            "repos:\n  - repo: local\n    hooks:\n"
            + "".join(f"      - id: {h}\n" for h in skipped)
        )

    monkeypatch.setattr(audit.cfg, "iter_workspace_repos", lambda: [ours, theirs])
    monkeypatch.setattr(audit, "_print_freshness", lambda dirs: None)

    audit.main([])
    out = capsys.readouterr().out

    assert "== ok (1) ==" in out
    assert "== missing (1) ==" in out
    assert "repo-pointer-skills" in out.split("== missing (1) ==")[1]


def test_a_registry_repo_with_no_checkout_fails_the_local_audit(
    tmp_path, monkeypatch, capsys
) -> None:
    audit = _load_script()
    monkeypatch.setattr(audit.cfg, "iter_workspace_repos", lambda: [])
    monkeypatch.setattr(audit, "_print_freshness", lambda dirs: None)
    monkeypatch.setattr(
        hook_registry, "registry_repos",
        lambda *a, **k: [hook_registry.RegistryRepo("coilyco", "never-cloned")],
    )
    code = audit.main([])
    out = capsys.readouterr().out
    assert "== not-resident (1) ==" in out and "coilyco/never-cloned" in out
    assert code == 1


def test_no_registry_keeps_the_local_audit_to_the_checkouts(monkeypatch, capsys) -> None:
    audit = _load_script()
    monkeypatch.setattr(audit.cfg, "iter_workspace_repos", lambda: [])
    monkeypatch.setattr(audit, "_print_freshness", lambda dirs: None)
    monkeypatch.setattr(
        hook_registry, "registry_repos",
        lambda *a, **k: [hook_registry.RegistryRepo("coilyco", "never-cloned")],
    )
    audit.main(["--no-registry"])
    assert "not-resident" not in capsys.readouterr().out


def test_the_github_source_audits_every_registry_repo_by_its_own_owner(
    monkeypatch, capsys
) -> None:
    audit = _load_script()
    from agentic_os import hook_catalog

    monkeypatch.setattr(
        hook_registry, "registry_repos",
        lambda *a, **k: [
            hook_registry.RegistryRepo("coilyco", "bare"),
            hook_registry.RegistryRepo("coilyco", "optout"),
        ],
    )
    monkeypatch.setattr(audit, "remote_opted_out", lambda owner, repo: repo == "optout")
    read: list[tuple[str, str]] = []

    def fake_read(owner, repo):
        read.append((owner, repo))
        return None

    monkeypatch.setattr(audit, "read_remote_config", fake_read)
    code = audit.main(["--source", "github"])
    out = capsys.readouterr().out
    assert read == [("coilyco", "bare")]
    assert "== no-config (1) ==" in out and "coilyco/bare" in out
    assert "== exempt (1) ==" in out and hook_catalog.IGNORE_MARKER in out
    assert code == 1


def test_an_unreadable_registry_is_not_coverage_complete(monkeypatch, capsys) -> None:
    audit = _load_script()

    def boom(*a, **k):
        raise hook_registry.RegistryError("gh down")

    monkeypatch.setattr(hook_registry, "registry_repos", boom)
    assert audit.main(["--source", "github"]) == 1
    assert "coverage is unknown" in capsys.readouterr().out
