"""Refuse an admin cluster credential to kubectl and helm from a seat that may not use it.

The stubs beside this file call it as `kube_guard.py <tool> <args>`. What is
admin, and which roles may use it, come from the user's own config, and with no
config it refuses nothing. It narrows what a seat running as the operator can
reach and does not close it.
Reference: tooling-aosguard references/kube-shim.md.
"""
import os
import shutil
import subprocess
import sys

ROLE_ENV = "AGENT_GIT_ATTRIBUTION_ROLE"
# The operator's home, when a launch stages a session HOME over it.
HOME_ENV = "AOS_NATIVE_CANONICAL_HOME"
TOOLS = ("kubectl", "helm")
# The flags that choose a credential, and the config directive each is held to.
FLAGS = {"--kubeconfig": "path", "--context": "context", "--kube-context": "context",
         "--user": "user"}


def config_path():
    return os.path.join(os.path.expanduser("~"), ".config", "agentic-os", "kube-guard.txt")


def read_config(path):
    """The config's directives, or None when there is no file."""
    if not os.path.lexists(path):
        return None
    config = {"role": [], "path": [], "context": [], "user": [], "message": []}
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            key, _, value = line.strip().partition(" ")
            if key in config and value.strip():
                config[key].append(value.strip())
    return config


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


def selection(args):
    """The (kind, value) of every credential flag before any `--`."""
    found, i = [], 0
    while i < len(args) and args[i] != "--":
        flag, equals, value = args[i].partition("=")
        if flag in FLAGS:
            if not equals and i + 1 < len(args):
                i += 1
                value = args[i]
            if value:
                found.append((FLAGS[flag], value))
        i += 1
    return found


def expanded(path, env):
    """Every real path a configured or named path can mean, across both homes."""
    if not path.startswith("~/"):
        return {os.path.realpath(path)}
    homes = (env.get("HOME"), env.get(HOME_ENV))
    return {os.path.realpath(os.path.join(home, path[2:])) for home in homes if home}


def named_files(chosen, env):
    """The kubeconfigs a call names, or the default one when it names none."""
    named = [value for kind, value in chosen if kind == "path"]
    named += [p for p in env.get("KUBECONFIG", "").split(os.pathsep) if p]
    if named or not env.get("HOME"):
        return named
    default = os.path.join(env["HOME"], ".kube", "config")
    return [default] if os.path.exists(default) else []


def resolved_user(chosen, env):
    """The kubeconfig user the call would authenticate as, or "" when unknown.

    `config view` reads files and contacts nothing, and it catches an admin file
    that was copied or renamed, which a path check cannot.
    """
    real = real_tool("kubectl")
    if real is None:
        return ""
    command = ["kubectl", "config", "view", "--minify",
               "-o", "jsonpath={.contexts[0].context.user}"]
    for kind, value in chosen:
        if kind == "path":
            command += ["--kubeconfig", value]
        elif kind == "context":
            command += ["--context", value]
    try:
        # argv[0] stays `kubectl`, which a multicall binary such as k3s dispatches on.
        done = subprocess.run(command, executable=real, env=env, capture_output=True,
                              stdin=subprocess.DEVNULL, text=True, timeout=10)
    except (OSError, subprocess.SubprocessError):
        return ""
    return done.stdout.strip() if done.returncode == 0 else ""


def admin_credential(config, tool, args, env):
    """What makes this call an admin one, in words, or None."""
    chosen = selection(args)
    if tool == "helm" and env.get("HELM_KUBECONTEXT"):
        if not any(kind == "context" for kind, _ in chosen):
            chosen.append(("context", env["HELM_KUBECONTEXT"]))
    admin = set().union(*(expanded(p, env) for p in config["path"]))
    for name in named_files(chosen, env):
        if expanded(name, env) & admin:
            return f"{name} is an admin kubeconfig"
    for kind, value in chosen:
        if kind != "path" and value in config[kind]:
            return f"{value} is an admin {kind}"
    if config["user"]:
        user = resolved_user(chosen, env)
        if user in config["user"]:
            return f"it would authenticate as the admin user {user}"
    return None


def refusal(tool, args, env):
    """The message this call is refused with, or None."""
    path = config_path()
    try:
        config = read_config(path)
    except (OSError, UnicodeError):
        # A config that is there and unreadable is a broken install, not no policy.
        return f"the config at {path} cannot be read, so no credential can be ruled out"
    if config is None:
        return None
    role = env.get(ROLE_ENV, "")
    if role in config["role"]:
        return None
    what = admin_credential(config, tool, args, env)
    if what is None:
        return None
    text = " ".join(config["message"]) or (
        f"Admin cluster credentials are for these roles: {', '.join(config['role'])}.")
    return f"{what} and this seat's role is {role or 'unknown'}. {text}"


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
    tool, args = argv[1], argv[2:]
    if tool not in TOOLS:
        sys.stderr.write(f"kube guard: {tool} is not a tool it fronts\n")
        return 2
    real = real_tool(tool)
    if real is None:
        sys.stderr.write(f"{tool}: no real {tool} on PATH\n")
        return 127
    reason = refusal(tool, args, dict(os.environ))
    if reason:
        sys.stderr.write(f"{tool}: refused by umbra kube guard, {reason} (COI-4923)\n")
        span("kube", reason, tool, next((a for a in args if not a.startswith("-")), ""), reason=True)
        return 2
    os.execv(real, [tool, *args])


if __name__ == "__main__":
    sys.exit(main(sys.argv))
