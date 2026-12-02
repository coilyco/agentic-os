# /// script
# requires-python = ">=3.12"
# ///
"""The test bed's baseline proposal, both halves (COI-4175).

`collect` runs in CI after a red visual compare re-ran the failures with updates. It
copies the Linux files that differ from the checkout to testbed/out/proposed.
`pull` runs on a seat's machine: it downloads that proposal from the newest pull request
run at this HEAD and lays the files over the working tree, ready to commit.
Walkthrough: the aterm-client skill's testbed reference.
"""
import argparse
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

CLIENT = Path(__file__).resolve().parent.parent
TESTBED = CLIENT / "testbed"
LINUX = Path("baselines") / "linux"
PROPOSED = TESTBED / "out" / "proposed"
ARTIFACT = "baselines-proposed"
WORKFLOW = "aterm-client.yml"


def run(*cmd: str, cwd: Path | None = None) -> str:
    return subprocess.run(cmd, cwd=cwd, check=True, capture_output=True, text=True).stdout


def collect() -> int:
    status = run("git", "status", "--porcelain", "--untracked-files=all", "--", str(TESTBED / LINUX), cwd=CLIENT)
    changed = [line[3:] for line in status.splitlines() if line[:2].strip() in {"M", "A", "??"}]
    if PROPOSED.exists():
        shutil.rmtree(PROPOSED)
    root = Path(run("git", "rev-parse", "--show-toplevel", cwd=CLIENT).strip())
    for path in changed:
        source = root / path
        target = PROPOSED / source.relative_to(TESTBED)
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source, target)
    lines = [f"{len(changed)} Linux baselines differ from this checkout:"] + [f"* `{Path(p).relative_to('aterm-client/testbed')}`" for p in changed]
    print("\n".join(lines))
    if summary := os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(summary, "a") as out:
            out.write("\n".join(lines) + "\n\nPull them with `just aterm-client-baselines-pull`.\n")
    return 0


def pull(run_id: str | None, any_head: bool) -> int:
    head = run("git", "rev-parse", "HEAD", cwd=CLIENT).strip()
    branch = run("git", "branch", "--show-current", cwd=CLIENT).strip()
    runs = json.loads(
        run("gh", "run", "list", "--workflow", WORKFLOW, "--branch", branch, "--event", "pull_request", "--limit", "10", "--json", "databaseId,headSha,conclusion,status", cwd=CLIENT)
    )
    if run_id:
        runs = [r for r in runs if str(r["databaseId"]) == run_id] or [{"databaseId": int(run_id), "headSha": head}]
    elif not any_head:
        runs = [r for r in runs if r["headSha"] == head]
    for candidate in runs:
        if candidate.get("status") not in (None, "completed"):
            print(f"run {candidate['databaseId']} at {head[:9]} is still {candidate['status']}, try again when it ends", file=sys.stderr)
            return 2
        with tempfile.TemporaryDirectory() as tmp:
            done = subprocess.run(["gh", "run", "download", str(candidate["databaseId"]), "-n", ARTIFACT, "-D", tmp], cwd=CLIENT, capture_output=True, text=True)
            if done.returncode != 0:
                continue
            files = [p for p in Path(tmp).rglob("*.png")]
            for source in files:
                target = TESTBED / source.relative_to(tmp)
                target.parent.mkdir(parents=True, exist_ok=True)
                shutil.copy2(source, target)
            print(f"laid {len(files)} baselines from run {candidate['databaseId']} (head {candidate['headSha'][:9]}). Review with `git status --short`, then commit them.")
            return 0
    print(f"no run of {branch} at {head[:9]} left a {ARTIFACT} artifact: either its baselines already match or it has not run (--any-head takes an older run)", file=sys.stderr)
    return 1


def main() -> int:
    parser = argparse.ArgumentParser(description=(__doc__ or "").splitlines()[0])
    sub = parser.add_subparsers(dest="verb", required=True)
    sub.add_parser("collect")
    pull_parser = sub.add_parser("pull")
    pull_parser.add_argument("--run", help="a run id, instead of the newest run at this HEAD")
    pull_parser.add_argument("--any-head", action="store_true", help="accept a run of an older commit of this branch")
    args = parser.parse_args()
    return collect() if args.verb == "collect" else pull(args.run, args.any_head)


if __name__ == "__main__":
    sys.exit(main())
