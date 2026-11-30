"""Exercise scripts/ci/promote-tested-tree.sh against a stub gh and a real git tree."""

from __future__ import annotations

import os
from pathlib import Path
import stat
import subprocess

ROOT = Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "scripts" / "ci" / "promote-tested-tree.sh"


def _git(repo: Path, *args: str) -> str:
    return subprocess.run(["git", "-C", str(repo), *args], capture_output=True, text=True, check=True).stdout.strip()


def _run(tmp_path: Path, *, pulls: str, runs: str, recorded: dict[str, str]) -> tuple[str, str]:
    repo = tmp_path / "repo"
    repo.mkdir()
    _git(repo, "init", "-q")
    (repo / "f").write_text("merged\n")
    _git(repo, "add", "f")
    _git(repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "m")
    sha = _git(repo, "rev-parse", "HEAD")
    tree = _git(repo, "rev-parse", "HEAD^{tree}")

    bindir = tmp_path / "bin"
    bindir.mkdir()
    downloads = "".join(
        f'    {run}) mkdir -p "$dir" && echo {value.replace("TREE", tree)} > "$dir/tested-tree" ;;\n'
        for run, value in recorded.items()
    )
    stub = bindir / "gh"
    stub.write_text(
        "#!/bin/sh\n"
        'if [ "$1" = api ]; then\n'
        '  case "$2" in\n'
        f"    */pulls) echo '{pulls}' ;;\n"
        f"    */runs*) printf '%s\\n' {runs} ;;\n"
        "  esac\n"
        "  exit 0\n"
        "fi\n"
        'run=$3; dir=$9\n'
        'case "$run" in\n'
        f"{downloads}"
        "  *) exit 1 ;;\n"
        "esac\n",
        encoding="utf-8",
    )
    stub.chmod(stub.stat().st_mode | stat.S_IXUSR)
    output = tmp_path / "out"
    done = subprocess.run(
        ["bash", str(SCRIPT)],
        cwd=repo,
        env=os.environ
        | {"PATH": f"{bindir}{os.pathsep}{os.environ['PATH']}", "REPO": "o/r", "SHA": sha, "GITHUB_OUTPUT": str(output)},
        capture_output=True,
        text=True,
        check=True,
    )
    return output.read_text().strip(), done.stdout


def test_a_run_that_tested_the_merged_tree_skips_the_gate(tmp_path: Path) -> None:
    out, said = _run(tmp_path, pulls="7 abc", runs="11 12", recorded={"11": "0" * 40, "12": "TREE"})

    assert out == "tested=true"
    assert "ci run 12 of #7" in said


def test_a_run_on_another_tree_runs_the_gate(tmp_path: Path) -> None:
    out, said = _run(tmp_path, pulls="7 abc", runs="11", recorded={"11": "0" * 40})

    assert out == "tested=false"
    assert "no successful ci run of #7" in said


def test_a_run_with_no_recorded_tree_runs_the_gate(tmp_path: Path) -> None:
    out, _ = _run(tmp_path, pulls="7 abc", runs="11", recorded={})

    assert out == "tested=false"


def test_a_push_with_no_merged_pull_request_runs_the_gate(tmp_path: Path) -> None:
    out, said = _run(tmp_path, pulls="null null", runs="", recorded={})

    assert out == "tested=false"
    assert "no merged pull request" in said
