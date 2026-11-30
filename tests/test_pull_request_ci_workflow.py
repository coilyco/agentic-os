from __future__ import annotations

import pathlib

import yaml


ROOT = pathlib.Path(__file__).resolve().parents[1]
WORKFLOWS = ROOT / ".github" / "workflows"


def test_promote_releases_only_a_tested_tree() -> None:
    # promote never runs a narrower suite than a pull request: it skips ci.yml only when
    # the merged pull request's run tested this exact tree (docs/build-file-headers.md).
    promote = yaml.safe_load((WORKFLOWS / "promote.yml").read_text())
    jobs = promote["jobs"]

    assert jobs["gate"]["uses"] == "./.github/workflows/ci.yml"
    assert jobs["gate"]["if"] == "needs.tested.outputs.tested != 'true'"
    assert jobs["promote-release"]["needs"] == ["tested", "gate"]
    condition = jobs["promote-release"]["if"]
    assert "needs.tested.result == 'success'" in condition
    assert "needs.tested.outputs.tested == 'true' || needs.gate.result == 'success'" in condition


def test_a_pull_request_run_records_the_tree_it_tested() -> None:
    ci = yaml.safe_load((WORKFLOWS / "ci.yml").read_text())
    steps = ci["jobs"]["gate"]["steps"]
    names = [step.get("name", step.get("uses", "")) for step in steps]

    gate = names.index("Test the Python package and pre-commit hooks")
    record = names.index("Record the tree this run tested, for promote")
    assert gate < record, "the tree is recorded only after the tests pass"
    assert steps[record + 1]["with"]["name"] == "tested-tree"


def test_ci_workflow_runs_the_repo_gate_script() -> None:
    ci = (WORKFLOWS / "ci.yml").read_text()
    gate = (ROOT / "scripts" / "ci" / "repo-test-gate.sh").read_text()

    assert "workflow_call:" in ci, "promote calls ci.yml, so it must be callable"
    assert "scripts/ci/repo-test-gate.sh" in ci
    assert "uv run pytest" in gate
    assert "pre-commit run --all-files" in gate
