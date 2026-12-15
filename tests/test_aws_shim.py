"""Tests for the aws guard stub.

Each case runs the installed stub in front of a fake aws that only says it ran,
so no call here can reach AWS. Every parameter name is invented.
"""

from __future__ import annotations

import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
INSTALL = ROOT / "scripts" / "fs-shims" / "install.sh"
FAKE = '#!/bin/sh\necho "RAN aws $*"\n'
ONE = ["ssm", "delete-parameter", "--name", "/throwaway"]
MANY = ["ssm", "delete-parameters", "--names", "/throwaway", "/other"]
SEAT = {"AGENT_GIT_ATTRIBUTION_ROLE": "builder"}


@pytest.fixture
def aws(tmp_path):
    """Run one call through the stub with only the given markers set."""
    shims, fake = tmp_path / "shims", tmp_path / "bin"
    subprocess.run(["sh", str(INSTALL), str(shims)], check=True, capture_output=True)
    fake.mkdir()
    (fake / "aws").write_text(FAKE)
    (fake / "aws").chmod(0o755)

    def run(args, markers, path=None):
        env = {"PATH": path or f"{shims}:{fake}:/usr/bin:/bin", "HOME": str(tmp_path), **markers}
        return subprocess.run(
            [str(shims / "aws"), *args], env=env, capture_output=True, text=True
        )

    run.shims, run.fake = shims, fake
    return run


@pytest.mark.parametrize(
    "args",
    [
        ONE,
        MANY,
        ["--region", "us-east-1", *ONE],
        ["--reg", "us-east-1", *ONE],
        ["--cli-binary-format", "raw-in-base64-out", "--profile=p", *MANY],
        ["ssm", "--region", "us-east-1", "delete-parameter", "--name", "/throwaway"],
        ["--profile", "ssm", *ONE],
    ],
)
def test_a_seat_is_refused_before_aws_runs(aws, args):
    done = aws(args, SEAT)

    assert done.returncode == 2
    assert done.stdout == ""
    assert "refused by umbra aws guard" in done.stderr


@pytest.mark.parametrize(
    "marker", ["AGENT_GIT_ATTRIBUTION_ROLE", "AOS_NATIVE_SESSION", "AOS_FS_GUARD_ROOTS"]
)
def test_each_seat_marker_is_enough(aws, marker):
    assert aws(ONE, {marker: "x"}).returncode == 2


@pytest.mark.parametrize("args", [ONE, MANY])
def test_outside_a_seat_the_delete_reaches_aws(aws, args):
    done = aws(args, {})

    assert done.returncode == 0
    assert done.stdout == f"RAN aws {' '.join(args)}\n"


@pytest.mark.parametrize(
    "args",
    [
        ["ssm", "get-parameter", "--name", "/throwaway"],
        ["ssm", "put-parameter", "--name", "/delete-parameter"],
        ["ssm", "delete-document", "--name", "d"],
        ["s3", "ls"],
        [],
    ],
)
def test_a_seat_keeps_every_other_call(aws, args):
    assert aws(args, SEAT).returncode == 0


def test_two_installs_do_not_loop(aws, tmp_path):
    second = tmp_path / "second"
    subprocess.run(["sh", str(INSTALL), str(second)], check=True, capture_output=True)
    path = f"{aws.shims}:{second}:{aws.fake}:/usr/bin:/bin"

    assert aws(["s3", "ls"], SEAT, path=path).stdout == "RAN aws s3 ls\n"
    assert aws(ONE, SEAT, path=path).returncode == 2
