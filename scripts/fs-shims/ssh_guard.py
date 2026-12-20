"""Refuse ssh, scp and sftp to a fleet host from a seat whose role may not reach one.

The stubs beside this file call it as `ssh_guard.py <tool> <args>`. Which hosts
are fleet hosts and which roles may reach them come from the user's own config,
and with no config it refuses nothing.
Reference: tooling-aosguard references/ssh-shim.md.
"""
import fnmatch
import ipaddress
import os
import shutil
import subprocess
import sys
from urllib.parse import urlsplit

ROLE_ENV = "AGENT_GIT_ATTRIBUTION_ROLE"
TOOLS = ("ssh", "scp", "sftp")
# Where a tool lives when the caller passes no PATH.
FALLBACKS = ("/usr/bin", "/usr/local/bin", "/opt/homebrew/bin", "/bin")
# The options of scp and sftp that take a value, and those that change where a name leads.
COPY_VALUE = {"scp": set("cDFiJloPSX"), "sftp": set("BbcDFiJloPRSsX")}
ROUTING = set("FJo")


def config_path():
    return os.path.join(os.path.expanduser("~"), ".config", "agentic-os", "ssh-guard.txt")


def read_config(path):
    """The (roles, host patterns, message) of the config, or None when there is none."""
    if not os.path.lexists(path):
        return None
    roles, hosts, message = [], [], None
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            key, _, value = line.strip().partition(" ")
            value = value.strip()
            if key == "role" and value:
                roles.append(value)
            elif key == "host" and value:
                hosts.append(value.lower())
            elif key == "message" and value:
                message = value
    return roles, hosts, message


def real_tool(tool):
    """The tool that follows this guard on PATH, and that PATH without the guard."""
    shim_dir = os.path.dirname(os.path.realpath(__file__))
    parts = [p for p in os.environ.get("PATH", "").split(os.pathsep) if p]
    kept = os.pathsep.join(p for p in parts if os.path.realpath(p) != shim_dir)
    found = shutil.which(tool, path=kept)
    if found is None:
        found = next((os.path.join(d, tool) for d in FALLBACKS
                      if os.access(os.path.join(d, tool), os.X_OK)), None)
    return found, kept


def split_copy(tool, args):
    """The routing options and the operands of one scp or sftp call."""
    routing, operands, i = [], [], 0
    while i < len(args):
        arg = args[i]
        if arg == "--":
            operands += args[i + 1:]
            break
        if not arg.startswith("-") or arg == "-":
            operands.append(arg)
        else:
            for pos, char in enumerate(arg[1:], 1):
                if char not in COPY_VALUE[tool]:
                    continue
                value = arg[pos + 1:]
                if not value and i + 1 < len(args):
                    i += 1
                    value = args[i]
                if char in ROUTING:
                    routing += [f"-{char}", value]
                break
        i += 1
    return routing, operands


def copy_destination(tool, operand):
    """The `[user@]host` one operand names, or None for a local path."""
    if operand.startswith(("scp://", "sftp://")):
        parts = urlsplit(operand)
        return parts.netloc.rsplit(":", 1)[0] if parts.port else parts.netloc
    if "]:" in operand and (operand.startswith("[") or "@[" in operand):
        user, _, rest = operand.partition("[")
        return user + rest.partition("]")[0]
    head, colon, _ = operand.partition(":")
    if colon and head and "/" not in head:
        return head
    # sftp takes a bare host, where scp would read it as a file.
    return operand if tool == "sftp" else None


def resolutions(tool, real, args):
    """One `ssh -G` argument list per destination of the call."""
    if tool == "ssh":
        return [args]
    routing, operands = split_copy(tool, args)
    if tool == "sftp":
        operands = operands[:1]
    found = (copy_destination(tool, operand) for operand in operands)
    return [[*routing, "--", destination] for destination in found if destination]


def reached(real_ssh, args, env):
    """Every host name ssh would use for these arguments: the target and any jumps.

    `ssh -G` prints the resolved config without connecting, so an alias, a URI
    and `-o HostName=` all answer with the real name.
    """
    try:
        done = subprocess.run([real_ssh, "-G", *args], env=env, capture_output=True,
                              stdin=subprocess.DEVNULL, text=True, timeout=10)
    except (OSError, subprocess.SubprocessError):
        return []
    if done.returncode != 0:
        return []
    names = []
    for line in done.stdout.splitlines():
        key, _, value = line.partition(" ")
        if key in ("host", "hostname"):
            names.append(value)
        elif key == "proxyjump" and value != "none":
            for hop in value.split(","):
                hop = hop.removeprefix("ssh://").rpartition("@")[2]
                names.append(hop.strip("[]") if hop.count(":") > 1 else hop.partition(":")[0])
    return names


def is_address(name):
    try:
        ipaddress.ip_address(name)
    except ValueError:
        return False
    return True


def fleet_host(names, patterns):
    """The first name a pattern covers, by its whole or its first label."""
    for name in names:
        lowered = name.lower().rstrip(".")
        forms = [lowered] if is_address(lowered) else [lowered, lowered.partition(".")[0]]
        if any(fnmatch.fnmatchcase(form, pattern) for form in forms for pattern in patterns):
            return name
    return None


def refusal(tool, args, env):
    """The message this call is refused with, or None."""
    path = config_path()
    try:
        config = read_config(path)
    except (OSError, UnicodeError):
        # A config that is there and unreadable is a broken install, not no policy.
        return f"the config at {path} cannot be read, so no fleet host can be ruled out"
    if config is None:
        return None
    roles, patterns, message = config
    role = os.environ.get(ROLE_ENV, "")
    if role in roles or not patterns:
        return None
    real_ssh, _ = real_tool("ssh")
    if real_ssh is None:
        return None
    for call in resolutions(tool, real_ssh, args):
        host = fleet_host(reached(real_ssh, call, env), patterns)
        if host:
            text = message or f"ssh to fleet hosts is for these roles: {', '.join(roles)}."
            return f"{host} is a fleet host and this seat's role is {role or 'unknown'}. {text}"
    return None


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
        sys.stderr.write(f"ssh guard: {tool} is not a tool it fronts\n")
        return 2
    real, kept = real_tool(tool)
    if real is None:
        sys.stderr.write(f"{tool}: no real {tool} on PATH\n")
        return 127
    reason = refusal(tool, args, dict(os.environ))
    if reason:
        sys.stderr.write(f"{tool}: refused by umbra ssh guard, {reason} (COI-4819)\n")
        span("ssh", reason, tool, reason=True)
        return 2
    # PATH keeps the guard, so an ssh that rsync or a ProxyCommand starts meets it too.
    os.execv(real, [tool, *args])


if __name__ == "__main__":
    sys.exit(main(sys.argv))
