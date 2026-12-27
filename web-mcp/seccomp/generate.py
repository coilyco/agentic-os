"""Write chromium.json: Docker's default seccomp profile plus Chromium's sandbox calls.

    python3 generate.py <moby default.json>

Kubernetes reads the flat OCI form, so Docker's conditional rules are resolved
here for a container with no capabilities. See docs/web-mcp.md.
"""

from __future__ import annotations

import json
import pathlib
import sys

# github.com/moby/profiles seccomp/default.json, Apache-2.0.
SOURCE_COMMIT = "9ee3204f0d0cfa19ca2c6a7b0fcf5a2b353954ae"
SANDBOX_CALLS = ["chroot", "clone", "unshare"]
ARCHES = {"amd64", "arm64", "x32"}
OCI_ARCHES = ["X86_64", "X86", "X32", "AARCH64", "ARM"]


def applies(rule: dict) -> bool:
    includes, excludes = rule.get("includes", {}), rule.get("excludes", {})
    if includes.get("caps"):
        return False
    if "arches" in includes and not ARCHES & set(includes["arches"]):
        return False
    return not ARCHES & set(excludes.get("arches", []))


def convert(source: dict) -> dict:
    rules = [{"names": SANDBOX_CALLS, "action": "SCMP_ACT_ALLOW"}]
    for rule in filter(applies, source["syscalls"]):
        names = rule["names"]
        if rule["action"] == "SCMP_ACT_ALLOW":
            names = [name for name in names if name not in SANDBOX_CALLS]
        kept = {k: rule[k] for k in ("action", "args", "errnoRet") if rule.get(k)}
        if names:
            rules.append({"names": names} | kept)
    return {
        "defaultAction": source["defaultAction"],
        "defaultErrnoRet": source["defaultErrnoRet"],
        "architectures": [f"SCMP_ARCH_{arch}" for arch in OCI_ARCHES],
        "syscalls": rules,
    }


if __name__ == "__main__":
    profile = convert(json.loads(pathlib.Path(sys.argv[1]).read_text()))
    target = pathlib.Path(__file__).with_name("chromium.json")
    target.write_text(json.dumps(profile, separators=(",", ":")) + "\n")
