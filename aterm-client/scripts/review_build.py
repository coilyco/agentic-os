# /// script
# requires-python = ">=3.12"
# ///
"""Build the client as a release shipped it, for the review pass to shoot.

Takes a git ref, the newest aos-v* tag when none is given, copies aterm-client/ at
that ref out of git into a temporary folder, and builds it stamped with the ref into
testbed/review/out/dist/. It borrows this tree's node_modules, so a ref far from main
may need its own install. Walkthrough: the aterm-client skill's review-pass reference.
"""
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

CLIENT = Path(__file__).resolve().parent.parent
REPO = CLIENT.parent
OUT = CLIENT / "testbed" / "review" / "out"


def git(*args: str) -> str:
    return subprocess.run(["git", "-C", str(REPO), *args], check=True, capture_output=True, text=True).stdout.strip()


def main() -> None:
    ref = sys.argv[1] if len(sys.argv) > 1 and sys.argv[1] else ""
    if not ref:
        git("fetch", "--quiet", "--tags", "origin")
        ref = git("tag", "--list", "aos-v*", "--sort=-creatordate").splitlines()[0]
    commit = git("rev-parse", "--short", f"{ref}^{{commit}}")
    # Outside the client tree, or its tsconfig and test globs would take the copy in.
    source = Path(tempfile.mkdtemp(prefix="aterm-review-"))
    archive = subprocess.run(["git", "-C", str(REPO), "archive", ref, "aterm-client"], check=True, capture_output=True).stdout
    subprocess.run(["tar", "-x", "-C", str(source)], input=archive, check=True)
    built = source / "aterm-client"
    (built / "node_modules").symlink_to(CLIENT / "node_modules")
    dist = OUT / "dist"
    shutil.rmtree(dist, ignore_errors=True)
    pnpm = ["pnpm"] if shutil.which("pnpm") else ["corepack", "pnpm"]
    env = {**os.environ, "ATERM_BUILD": ref}
    subprocess.run([*pnpm, "run", "build", "--outDir", str(dist), "--emptyOutDir"], cwd=built, env=env, check=True)
    (dist / "REVIEW_REF").write_text(ref)
    (dist / "REVIEW_COMMIT").write_text(commit)
    shutil.rmtree(source, ignore_errors=True)
    print(f"built {ref} ({commit}) into {dist}")


if __name__ == "__main__":
    main()
