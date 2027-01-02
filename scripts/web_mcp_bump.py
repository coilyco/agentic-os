#!/usr/bin/env python3
"""Move web-mcp to the newest Playwright and SearXNG, merging once green. docs/web-mcp.md."""

from __future__ import annotations

import datetime as dt
import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
RELEASES_URL = "https://pypi.org/pypi/playwright/json"
MANIFEST_URL = "https://mcr.microsoft.com/v2/playwright/python/manifests/v{}-{}"
MANIFEST_TYPES = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json"
TAGS_URL = "https://hub.docker.com/v2/repositories/searxng/searxng/tags?page_size=100&ordering=last_updated"
MIN_AGE_DAYS = 3
REQUIRED_CHECKS = {("web-mcp", "gate"), ("ci", "gate")}
PASSING = {"SUCCESS", "SKIPPED", "NEUTRAL"}

FROM_LINE = re.compile(
    r"(?m)^(FROM mcr\.microsoft\.com/playwright/python:v)(\d+\.\d+\.\d+)-(\w+)@sha256:([0-9a-f]{64})$"
)
PIN_LINE = re.compile(r'("playwright==)(\d+\.\d+\.\d+)(")')
SEARXNG_FROM = re.compile(r"(?m)^(FROM searxng/searxng:)(\d{4}\.\d{2}\.\d{2}-[0-9a-f]+)@sha256:([0-9a-f]{64})$")
SEARXNG_TAG = re.compile(r"\d{4}\.\d{2}\.\d{2}-[0-9a-f]+")


def order(version: str) -> tuple[int, ...]:
    return tuple(int(part) for part in version.split("."))


def pinned(dockerfile: str, pyproject: str) -> tuple[str, str]:
    """The version and Ubuntu suite in use. The base image and the pin must agree."""
    bases, pins = FROM_LINE.findall(dockerfile), PIN_LINE.findall(pyproject)
    if len(bases) != 1 or len(pins) != 1:
        raise SystemExit("web-mcp: expected one Playwright base image and one playwright pin")
    if bases[0][1] != pins[0][1]:
        raise SystemExit(f"web-mcp: base image {bases[0][1]} and pin {pins[0][1]} disagree")
    return bases[0][1], bases[0][2]


def newest_release(payload: dict, now: dt.datetime, min_age_days: int) -> str | None:
    """The highest final release that has been out long enough and is not yanked."""
    ready = []
    for version, files in payload["releases"].items():
        live = [f for f in files if not f.get("yanked")]
        if not re.fullmatch(r"\d+\.\d+\.\d+", version) or not live:
            continue
        first = min(dt.datetime.fromisoformat(f["upload_time_iso_8601"].replace("Z", "+00:00")) for f in live)
        if now - first >= dt.timedelta(days=min_age_days):
            ready.append(version)
    return max(ready, key=order, default=None)


def base_digest(version: str, suite: str) -> str | None:
    """The base image's digest, or None while the registry does not have it yet."""
    request = urllib.request.Request(
        MANIFEST_URL.format(version, suite), method="HEAD", headers={"Accept": MANIFEST_TYPES}
    )
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            digest = response.headers.get("Docker-Content-Digest", "")
    except urllib.error.HTTPError as error:
        if error.code == 404:
            return None
        raise
    if not re.fullmatch(r"sha256:[0-9a-f]{64}", digest):
        raise SystemExit(f"web-mcp: the registry gave no usable digest for v{version}-{suite}")
    return digest.removeprefix("sha256:")


def rewrite(dockerfile: str, pyproject: str, version: str, digest: str) -> tuple[str, str]:
    base = FROM_LINE.sub(lambda m: f"{m[1]}{version}-{m[3]}@sha256:{digest}", dockerfile)
    return base, PIN_LINE.sub(lambda m: f"{m[1]}{version}{m[3]}", pyproject)


def apply(root: Path, version: str, digest: str) -> None:
    """Move the base image, the pin, and the lock together."""
    dockerfile, pyproject = root / "web-mcp" / "Dockerfile", root / "web-mcp" / "pyproject.toml"
    base, pin = rewrite(dockerfile.read_text(), pyproject.read_text(), version, digest)
    dockerfile.write_text(base)
    pyproject.write_text(pin)
    subprocess.run(["uv", "lock"], cwd=root / "web-mcp", check=True)


def verdict(rollup: list[dict]) -> str:
    """green, red, or pending. Every check counts, and the required two must have run."""
    passed, pending = set(), False
    for check in rollup:
        state = check.get("conclusion") or check.get("state") or ""
        if check.get("status", "COMPLETED") != "COMPLETED" or state in ("", "PENDING", "EXPECTED"):
            pending = True
        elif state not in PASSING:
            return "red"
        elif state == "SUCCESS":
            passed.add((check.get("workflowName"), check.get("name")))
    return "pending" if pending or not REQUIRED_CHECKS <= passed else "green"


def sh(*command: str) -> str:
    """Run one command. Its stderr is the only reason a refusal gives, so a failure prints it before raising."""
    try:
        return subprocess.run(command, cwd=ROOT, check=True, capture_output=True, text=True).stdout
    except subprocess.CalledProcessError as error:
        print(f"web-mcp: `{' '.join(command[:3])}` failed: {(error.stderr or '').strip()}", file=sys.stderr)
        raise


def wait(number: int, run=sh, sleep=time.sleep, polls: int = 80) -> str:
    """Poll a pull request's checks for up to forty minutes."""
    state = "pending"
    for _ in range(polls):
        sleep(30)
        state = verdict(json.loads(run("gh", "pr", "view", str(number), "--json", "statusCheckRollup"))["statusCheckRollup"])
        if state != "pending":
            break
    return state


def land(branch: str, title: str, body: str, prepare, run=sh, sleep=time.sleep) -> str:
    """Open the pull request once, then merge it when green. Closing it rejects the version."""
    listing = ("gh", "pr", "list", "--head", branch, "--state", "all", "--json", "number,state,url")
    found = json.loads(run(*listing))
    if found and found[0]["state"] != "OPEN":
        return f"left: {found[0]['url']} is {found[0]['state'].lower()}"
    if not found:
        if not run("git", "ls-remote", "--heads", "origin", branch).strip():
            prepare()
        run("gh", "pr", "create", "--head", branch, "--base", "main", "--title", title, "--body", body)
        found = json.loads(run(*listing))
    number, url = found[0]["number"], found[0]["url"]
    for attempt in range(3):
        state = wait(number, run, sleep)
        if state != "green":
            raise SystemExit(f"web-mcp: {url} is {state}, so it was not merged")
        try:
            run("gh", "pr", "merge", str(number), "--squash")
            return f"merged: {url}"
        except subprocess.CalledProcessError:
            if attempt == 2:
                raise
            run("gh", "pr", "update-branch", str(number))
    raise AssertionError("unreachable")


def searxng_pinned(dockerfile: str) -> str:
    found = SEARXNG_FROM.findall(dockerfile)
    if len(found) != 1:
        raise SystemExit("web-mcp: expected one SearXNG base image")
    return found[0][1]


def newest_searxng(payload: dict, now: dt.datetime, min_age_days: int) -> tuple[str, str] | None:
    """The newest dated tag old enough to trust, as (tag, digest). Tags like latest are skipped."""
    ready = []
    for entry in payload["results"]:
        digest = entry.get("digest") or ""
        if not SEARXNG_TAG.fullmatch(entry["name"]) or not re.fullmatch(r"sha256:[0-9a-f]{64}", digest):
            continue
        pushed = dt.datetime.fromisoformat(entry["tag_last_pushed"].replace("Z", "+00:00"))
        if now - pushed >= dt.timedelta(days=min_age_days):
            ready.append((entry["name"], digest.removeprefix("sha256:")))
    return max(ready, default=None)


def rewrite_searxng(dockerfile: str, tag: str, digest: str) -> str:
    return SEARXNG_FROM.sub(lambda m: f"{m[1]}{tag}@sha256:{digest}", dockerfile)


def push(branch: str, title: str, change, files: tuple[str, ...]) -> None:
    """Commit one bump on its own branch, then return to the ref the run started on."""
    start = sh("git", "rev-parse", "HEAD").strip()
    sh("git", "switch", "-c", branch)
    try:
        change()
        sh("git", "config", "user.name", "coilyco-ops")
        sh("git", "config", "user.email", "coilyco-ops@coilysiren.me")
        sh("git", "commit", "-m", title, *files)
        helper = '!f() { echo username=x-access-token; echo "password=$GH_TOKEN"; }; f'
        sh("git", "-c", f"credential.helper={helper}", "push", "origin", branch)
    finally:
        sh("git", "switch", "--detach", start)


def fetch(url: str) -> dict:
    with urllib.request.urlopen(url, timeout=30) as response:
        return json.load(response)


def bump_playwright(argv: list[str], age: int) -> None:
    current, suite = pinned(
        (ROOT / "web-mcp" / "Dockerfile").read_text(), (ROOT / "web-mcp" / "pyproject.toml").read_text()
    )
    target = newest_release(fetch(RELEASES_URL), dt.datetime.now(dt.timezone.utc), age)
    if target is None or order(target) <= order(current):
        print(f"web-mcp: Playwright {current} is current for releases at least {age} days old")
        return
    digest = base_digest(target, suite)
    if digest is None:
        print(f"web-mcp: waiting, the v{target}-{suite} base image is not published yet")
        return
    if "--dry-run" in argv:
        print(f"web-mcp: would move Playwright {current} -> {target} at sha256:{digest}")
        return
    branch = f"bot/playwright-{target}"
    title = f"chore(web-mcp): Playwright {target} (COI-4615)"
    body = f"Moves the base image, the `playwright` pin and the lock from {current} to {target}."
    files = ("web-mcp/Dockerfile", "web-mcp/pyproject.toml", "web-mcp/uv.lock")
    print(land(branch, title, body, lambda: push(branch, title, lambda: apply(ROOT, target, digest), files)))


def bump_searxng(argv: list[str], age: int) -> None:
    dockerfile = ROOT / "web-mcp" / "searxng" / "Dockerfile"
    current = searxng_pinned(dockerfile.read_text())
    found = newest_searxng(fetch(TAGS_URL), dt.datetime.now(dt.timezone.utc), age)
    if found is None or found[0].split("-")[0] <= current.split("-")[0]:
        print(f"web-mcp: SearXNG {current} is current for tags at least {age} days old")
        return
    tag, digest = found
    if "--dry-run" in argv:
        print(f"web-mcp: would move SearXNG {current} -> {tag} at sha256:{digest}")
        return
    branch = f"bot/searxng-{tag}"
    title = f"chore(web-mcp): SearXNG {tag} (COI-4642)"
    body = f"Moves the SearXNG base image from {current} to {tag}."

    def change() -> None:
        dockerfile.write_text(rewrite_searxng(dockerfile.read_text(), tag, digest))

    print(land(branch, title, body, lambda: push(branch, title, change, ("web-mcp/searxng/Dockerfile",))))


def main(argv: list[str]) -> int:
    age = int(os.environ.get("WEB_MCP_BUMP_MIN_AGE_DAYS") or MIN_AGE_DAYS)
    failures = []
    for bump in (bump_playwright, bump_searxng):
        try:
            bump(argv, age)
        except SystemExit as error:
            failures.append(str(error.code))
    for failure in failures:
        print(failure, file=sys.stderr)
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
