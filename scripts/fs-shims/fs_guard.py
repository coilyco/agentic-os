"""Refuse rm, find and mv when they would touch a path outside the session shadow.

The rm, find and mv stubs beside this file call it as `fs_guard.py <tool> <args>`.
A path inside the shadow, the scratchpad or AOS_FS_GUARD_ROOTS runs the real tool,
as does a file fs-guard.txt grants the role. Any other exits 2. With no root set it is
inert, because the dev-base image carries it for CI jobs too. The mktemp stub is not
a guard: it keeps macOS mktemp inside TMPDIR. Why a script, and what it misses:
tooling-aosguard references/fs-shims.md.
"""
import datetime
import getopt
import os
import shutil
import sys

# find predicates that remove, rewrite or run something. Without one, find only reads.
FIND_WRITES = {
    "-delete", "-exec", "-execdir", "-ok", "-okdir",
    "-fprint", "-fprint0", "-fprintf", "-fls",
}
# find predicates whose next word is a file they write.
FIND_OUTPUTS = {"-fprint", "-fprint0", "-fprintf", "-fls"}
# The env var naming the seat's role, which a grant is held against.
ROLE_ENV = "AGENT_GIT_ATTRIBUTION_ROLE"
# A grant covers a plain call only, since --backup, -r or -t reaches past the named file.
PLAIN_FLAGS = {
    "mv": {"-f", "-v", "-n", "--force", "--verbose", "--no-clobber"},
    "rm": {"-f", "-v", "--force", "--verbose"},
}


def allowed_roots():
    """The roots a call may touch, or None when no launcher named any (guard inert)."""
    roots = []
    projects = os.environ.get("AOS_NATIVE_SESSION_PROJECTS", "")
    named = os.environ.get("AOS_FS_GUARD_ROOTS", "")
    if not projects and not named:
        return None
    if projects:
        # The shadow holds projects/, home/ and seat/ side by side.
        roots.append(os.path.dirname(os.path.realpath(projects)))
    roots += [os.path.realpath(r) for r in named.split(os.pathsep) if r]
    uid = os.getuid()
    for scratch in (f"/private/tmp/claude-{uid}", f"/tmp/claude-{uid}"):
        if os.path.isdir(scratch):
            roots.append(os.path.realpath(scratch))
    home = os.path.realpath(os.path.expanduser("~"))
    # A mis-set variable must not turn "inside the shadow" into "anywhere".
    return [r for r in roots if r not in ("/", home)]


def resolve(path):
    """Absolute path with the parent's symlinks followed and the leaf's left alone.

    rm and mv act on a symlink, not its target, so following the leaf would
    approve a link inside the shadow that points out of it. join, not abspath:
    abspath collapses `link/..` as text and names a file the tool will not touch.
    """
    head, leaf = os.path.split(os.path.join(os.getcwd(), path))
    if leaf in ("", ".", ".."):
        return os.path.realpath(os.path.join(head, leaf))
    return os.path.join(os.path.realpath(head), leaf)


def inside(path, roots):
    return any(os.path.commonpath([path, root]) == root for root in roots)


def unexpired(stamp):
    """Whether a grant's UTC end is still ahead. A stamp that does not parse has ended."""
    try:
        until = datetime.datetime.strptime(stamp, "%Y-%m-%dT%H:%MZ")
    except ValueError:
        return False
    utc = datetime.timezone.utc
    return datetime.datetime.now(utc) < until.replace(tzinfo=utc)


def grants():
    """The (use, file) pairs this seat's role holds. No readable config grants nothing."""
    role = os.environ.get(ROLE_ENV, "")
    config = os.path.join(os.path.expanduser("~"), ".config", "agentic-os", "fs-guard.txt")
    try:
        with open(config, encoding="utf-8") as handle:
            lines = [line.strip().split(None, 3) for line in handle]
    except (OSError, UnicodeError):
        return set()
    return {
        (words[0], resolve(words[3])) for words in lines
        if len(words) == 4 and words[0] in ("write", "delete") and words[1] == role
        and unexpired(words[2]) and os.path.isabs(words[3])
    }


def uses(tool, args):
    """The grant each operand of a plain rm, or a two-operand mv, would need."""
    words, flags_done = [], False
    for arg in args:
        if not flags_done and arg == "--":
            flags_done = True
        elif not flags_done and arg.startswith("-") and arg != "-":
            if arg not in PLAIN_FLAGS.get(tool, ()):
                return {}
        else:
            words.append(arg)
    if tool == "rm":
        return dict.fromkeys(words, "delete")
    # Only a regular file moves under a grant, so no directory or link takes the name.
    if tool == "mv" and len(words) == 2:
        if os.path.isfile(words[0]) and not os.path.islink(words[0]):
            return {words[0]: "delete", words[1]: "write"}
    return {}


def granted(tool, args, path):
    """Whether a role grant admits this operand. Never a directory, or a link to one."""
    use = uses(tool, args).get(path)
    if use is None or os.path.isdir(path):
        return False
    return (use, resolve(path)) in grants()


def find_operands(args):
    """The start points of a find, after its leading options, and the files it writes."""
    i = 0
    while i < len(args) and (args[i] in ("-H", "-L", "-P", "-D") or args[i].startswith("-O")):
        i += 2 if args[i] == "-D" else 1
    paths = []
    while i < len(args) and not (args[i].startswith("-") or args[i] in ("(", "!", ")", ",")):
        paths.append(args[i])
        i += 1
    written = [args[j + 1] for j in range(len(args) - 1) if args[j] in FIND_OUTPUTS]
    return (paths or ["."]) + written


def mv_flag_value(args, i):
    """The path the mv flag at args[i] carries, or None, and the last word it used."""
    arg = args[i]
    if arg.startswith("--"):
        name, has_value, value = arg[2:].partition("=")
        target = bool(name) and "target-directory".startswith(name)
        suffix = len(name) >= 2 and "suffix".startswith(name)
        if not (target or suffix):
            return None, i
        if not has_value and i + 1 < len(args):
            i += 1
            value = args[i]
        return (value if target else None), i
    # A cluster such as -vtDIR: the first t or S takes the rest, or the next word.
    for pos, char in enumerate(arg[1:], 1):
        if char in "tS":
            value = arg[pos + 1:]
            if not value and i + 1 < len(args):
                i += 1
                value = args[i]
            return (value if char == "t" else None), i
    return None, i


def operands(tool, args):
    """The paths a call touches."""
    if tool == "find":
        return find_operands(args)
    paths, flags_done, i = [], False, 0
    while i < len(args):
        arg = args[i]
        if flags_done or not arg.startswith("-") or arg == "-":
            paths.append(arg)
        elif arg == "--":
            flags_done = True
        elif tool == "mv":
            value, i = mv_flag_value(args, i)
            if value:
                paths.append(value)
        i += 1
    return paths


def real_tool(tool):
    """The tool and the PATH to run it with: only what follows this guard's own directory.

    Another install of this guard, or a wrapper, that stayed in the child's PATH
    would be found again, and each skipping only its own directory loops.
    """
    shim_dir = os.path.dirname(os.path.realpath(__file__))
    parts = [p for p in os.environ.get("PATH", "").split(os.pathsep) if p]
    at = [i for i, p in enumerate(parts) if os.path.realpath(p) == shim_dir]
    rest = parts[at[0] + 1:] if at else parts
    kept = os.pathsep.join(p for p in rest if os.path.realpath(p) != shim_dir)
    found = shutil.which(tool, path=kept)
    if found is None:
        # No PATH at all, as some children run: try the system locations.
        found = next((p for d in ("/bin", "/usr/bin", "/usr/local/bin")
                      for p in [os.path.join(d, tool)]
                      if os.access(p, os.X_OK) and os.path.realpath(d) != shim_dir), None)
    return found, kept


def mktemp_args(args, roots):
    """The arguments that keep a bare or `-t` mktemp inside TMPDIR on macOS.

    macOS mktemp takes confstr(_CS_DARWIN_USER_TEMP_DIR) for those two forms and
    ignores TMPDIR, so the temp file lands outside the roots. A template operand
    or an explicit -p is the caller's choice and passes through.
    """
    tmpdir = os.environ.get("TMPDIR", "")
    if sys.platform != "darwin" or not roots or not tmpdir:
        return args
    if not inside(os.path.realpath(tmpdir), roots):
        return args
    try:
        opts, operands = getopt.getopt(args, "dp:qt:u")
    except getopt.GetoptError:
        return args
    if operands or any(flag == "-p" for flag, _ in opts):
        return args
    return ["-p", tmpdir, *args]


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
    real, kept = real_tool(tool)
    if real is None:
        sys.stderr.write(f"{tool}: no real {tool} on PATH\n")
        return 127
    roots = allowed_roots()
    if tool == "mktemp":
        os.execve(real, [tool, *mktemp_args(args, roots)], {**os.environ, "PATH": kept})
    reads_only = tool == "find" and not FIND_WRITES.intersection(args)
    paths = [] if roots is None or reads_only else operands(tool, args)
    if tool == "find" and roots is not None and not reads_only and "-files0-from" in args:
        sys.stderr.write(
            "find: refused by umbra fs guard, -files0-from takes the start points from a "
            "file, so they cannot be checked (COI-2724).\n"
        )
        span("fs", "files0-from", tool)
        return 2
    for path in paths:
        if not (roots and inside(resolve(path), roots)) and not granted(tool, args, path):
            sys.stderr.write(
                f"{tool}: refused by umbra fs guard, {path!r} is outside the session shadow "
                "and the scratchpad (COI-2724). Work on a copy inside the shadow, or hand "
                "the operation to Kai. This is a PATH shim for rm, mv and find, not a floor: "
                "cp, touch, tee and redirection are not checked.\n"
            )
            span("fs", "outside-shadow", tool)
            return 2
    os.execve(real, [tool, *args], {**os.environ, "PATH": kept})


if __name__ == "__main__":
    sys.exit(main(sys.argv))
