"""The read grants of `aosguard ops kubectl` (kubectl.kdl).

A context with its own kubeconfig at ~/.kube/aosguard-read/<context>.yaml is read
as that identity, so a read never waits on the operator's login. An explicit
KUBECONFIG wins, and a context with no such file is left alone (COI-4594).

A module rather than an `embed` file: umbra's negative controls cannot run an
embedded one, and kubectl.kdl has deny rules to check.
"""

import os
import subprocess
import sys
from pathlib import Path


def context_of(args):
    """The --context kubectl will act on, which is the last one given."""
    context = ""
    for index, arg in enumerate(args):
        if arg.startswith("--context="):
            context = arg.partition("=")[2]
        elif arg == "--context" and index + 1 < len(args):
            context = args[index + 1]
    return context


def read_environment(args, environ):
    env = dict(environ)
    context = context_of(args)
    # A context naming a path is never looked up.
    if env.get("KUBECONFIG") or not context or context.startswith(".") or {"/", "\\"} & set(context):
        return env
    # A session's HOME may be a temporary shadow of the real one.
    home = Path(env.get("AOS_NATIVE_CANONICAL_HOME") or Path.home())
    read_config = home / ".kube" / "aosguard-read" / f"{context}.yaml"
    if read_config.is_file():
        env["KUBECONFIG"] = str(read_config)
    return env


def main(args):
    env = read_environment(args, os.environ)
    if os.name == "nt":  # exec on Windows loses the exit code
        return subprocess.run(["kubectl", *args], env=env, check=False).returncode
    os.execvpe("kubectl", ["kubectl", *args], env)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
