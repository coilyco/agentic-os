"""Refuse an SSM parameter delete to aws from a seat.

The `aws` stub beside this file calls it as `aws_guard.py aws <args>`. A call
from outside a seat passes, so a person can still delete a parameter.
Reference: tooling-aosguard references/aws-shim.md.
"""
import os
import shutil
import sys

# Any one of these marks a call as a seat's rather than a person's or a CI job's.
SEAT_ENV = ("AGENT_GIT_ATTRIBUTION_ROLE", "AOS_NATIVE_SESSION", "AOS_FS_GUARD_ROOTS")
OPERATIONS = ("delete-parameter", "delete-parameters")


def real_tool(tool):
    """The tool that follows this guard on PATH.

    Searching only past our own entry is what stops two installs finding each
    other, so the child keeps PATH and a call it makes meets the guard again.
    """
    shim_dir = os.path.dirname(os.path.realpath(__file__))
    parts = [p for p in os.environ.get("PATH", "").split(os.pathsep) if p]
    at = [i for i, p in enumerate(parts) if os.path.realpath(p) == shim_dir]
    rest = parts[at[0] + 1:] if at else parts
    kept = os.pathsep.join(p for p in rest if os.path.realpath(p) != shim_dir)
    return shutil.which(tool, path=kept)


def delete_operation(args):
    """The SSM delete these arguments ask for, or None.

    Matched by token, not by position: aws takes its global options, abbreviated
    ones too, before and after `ssm`, so no position is fixed.
    """
    if "ssm" not in args:
        return None
    after = args[args.index("ssm") + 1:]
    return next((arg for arg in after if arg in OPERATIONS), None)


def refusal(args, env):
    """The message this call is refused with, or None."""
    operation = delete_operation(args)
    if operation is None or not any(env.get(name) for name in SEAT_ENV):
        return None
    return (f"a seat may not run `ssm {operation}`, because a deleted parameter cannot "
            "be brought back. A person can run it outside a seat.")


def span(layer, rule, tool="", verb="", reason=False):
    """Report a refusal to telemetry. refusal_span.py sits beside this file; any failure is dropped.

    With reason set, rule is the free-text refusal reason and becomes a stable slug.
    """
    try:
        import importlib.util

        path = os.path.join(os.path.dirname(os.path.abspath(__file__)), "refusal_span.py")
        spec = importlib.util.spec_from_file_location("refusal_span", path)
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)
        mod.emit(layer, mod.classify(layer, rule) if reason else rule, tool, verb)
    except BaseException:  # noqa: BLE001 - telemetry never changes a refusal
        pass


def main(argv):
    args = argv[2:]
    reason = refusal(args, os.environ)
    if reason:
        sys.stderr.write(f"aws: refused by umbra aws guard, {reason} (COI-5072)\n")
        span("aws", "ssm-delete-parameter", "aws", "ssm")
        return 2
    real = real_tool("aws")
    if real is None:
        sys.stderr.write("aws: no real aws on PATH\n")
        return 127
    os.execv(real, ["aws", *args])


if __name__ == "__main__":
    sys.exit(main(sys.argv))
