#!/usr/bin/env python3
"""Claude hook: refuse a seat's read of a private key or the AWS credentials (COI-5834).

PreToolUse on Bash, Read and Grep. The shadow home links the operator's real `.ssh` and
`.aws`, and a seat runs as the operator's own user, so the keys sit one path away. This
names the read before it runs. It is a refusal with a reason, never a permission boundary:
an absolute path through another program passes. Fails open, so a broken guard stops no
seat. Limits: tooling-aosguard references/key-guard.md.
"""
from __future__ import annotations

import json
import os
import re
import shlex
import sys
from pathlib import Path, PurePosixPath

sys.path.insert(0, str(Path(__file__).resolve().parent))
from seat_shell_words import split_substitutions, strip_comments, strip_heredocs  # noqa: E402

# A `.ssh` or `.aws` path component, then what follows it. A name ahead of the dot, such
# as `foo.ssh`, is another directory.
COMPONENT = re.compile(r"(?<![\w.-])\.(ssh|aws)(?:/([^\s'\"]*))?")
# Under `.ssh` these are public or harmless, and every other name is a key or may be one.
SSH_PUBLIC = re.compile(r"\.pub$|^known_hosts|^config$|^authorized_keys")
AWS_SECRET = re.compile(r"^(credentials[^/]*|sso(/.*)?|cli(/.*)?)$")
GLOB = re.compile(r"[*?\[]")
PRIVATE_KEY = re.compile(rb"-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----")
SNIFF_BYTES = 80
# Naming the path is all these do. None of them opens the file.
METADATA = {"ls", "stat", "test", "[", "[[", "readlink", "realpath", "dirname", "basename"}
SSH_TOOLS = {"ssh", "scp", "sftp"}
# Text a command sends and never opens as a path. Only a word with a space in it counts.
MESSAGE_FLAGS = {"git": re.compile(r"-[a-zA-Z]*m|--message"), "gh": re.compile(r"-[bt]|--body|--title")}
WRAPPERS = {"command", "builtin", "exec", "nohup", "time", "nice", "env", "sudo", "timeout"}
SHELLS = {"sh", "bash", "zsh", "dash", "ksh"}
OPERATORS = set(";&|()<>")

REASON = (
    "refused by the seat key guard (COI-5834): {why}. This seat runs as the operator's own "
    "user, so its home links the operator's `.ssh` and `.aws`, and a read here puts a "
    "private key in the transcript. Push with the seat's GitHub App token or its deploy key, "
    "reach AWS through `aosguard`, and name `ssh -i <key>` only for a key made for this seat."
)


def _locations(path: str) -> list[str]:
    """What a word names: itself with `~` and `$HOME` read as the home directory."""
    home = os.environ.get("HOME", "")
    seen = [path]
    if home and path.startswith(("$HOME", "${HOME}", "~")):
        seen.append(re.sub(r"^(\$HOME|\$\{HOME\}|~)", home, path, count=1))
    return seen


def protected_in(text: str) -> str:
    """What a path or word names that must not be read, or an empty string."""
    for match in COMPONENT.finditer(text):
        kind, rest = match.group(1), match.group(2)
        first = (rest or "").split("/")[0]
        deeper = bool(rest) and "/" in rest.rstrip("/")
        if not first:
            return f"the whole `.{kind}` directory"
        if kind == "ssh":
            if GLOB.search(first) and not first.endswith(".pub"):
                return f"`.ssh/{first}`, which can match a private key"
            if deeper or not SSH_PUBLIC.search(first):
                return f"`.ssh/{first}`, a private key"
        elif AWS_SECRET.match(rest.rstrip("/")) or GLOB.search(first):
            return f"`.aws/{first}`, the AWS credentials"
    return ""


def _sniff(path: str, cwd: str) -> str:
    """A private key under any name: its first line says so."""
    try:
        target = Path(path).expanduser()
        target = target if target.is_absolute() else Path(cwd) / target
        if not target.is_file():
            return ""
        with target.open("rb") as handle:
            head = handle.read(SNIFF_BYTES)
    except (OSError, ValueError):
        return ""
    return f"`{path}`, which holds a private key" if PRIVATE_KEY.search(head) else ""


def named_path(path: str, cwd: str) -> str:
    """The reason to refuse a path a tool is about to open, or an empty string."""
    for candidate in _locations(path):
        reason = protected_in(candidate)
        if reason:
            return reason
    expanded = os.path.expanduser(path)
    resolved = os.path.realpath(expanded if os.path.isabs(expanded) else os.path.join(cwd, expanded))
    return protected_in(resolved) or _sniff(resolved, cwd)


def _words(text: str) -> list[str]:
    text = text.replace("`", " ; ").replace("\n", " ; ")
    try:
        lexer = shlex.shlex(text, posix=True, punctuation_chars=True)
        lexer.whitespace_split = True
        lexer.commenters = ""
        return list(lexer)
    except ValueError:
        return text.split()


def _segments(words: list[str]) -> list[list[str]]:
    """Each simple command, with its redirection operators dropped and operands kept."""
    segments: list[list[str]] = []
    current: list[str] = []
    for word in words:
        if not (word and set(word) <= OPERATORS):
            current.append(word)
        elif set(word) & set("<>") and not set(word) & set("()"):
            if current and current[-1].isdigit():
                current.pop()
        elif current:
            segments.append(current)
            current = []
    return [*segments, current] if current else segments


def _command_index(words: list[str]) -> int:
    index = 0
    wrapped = False
    while index < len(words):
        word = words[index]
        head, separator, _ = word.partition("=")
        if PurePosixPath(word).name in WRAPPERS:
            wrapped = True
        elif separator and head.isidentifier():
            pass
        elif wrapped and (word.startswith("-") or re.fullmatch(r"\d+[smhd]?", word)):
            pass
        else:
            break
        index += 1
    return index


def _identity_operands(arguments: list[str]) -> set[int]:
    """Positions an ssh tool takes as the key to use, which it opens and never prints."""
    allowed: set[int] = set()
    for position, word in enumerate(arguments):
        if word == "-i" and position + 1 < len(arguments):
            allowed.add(position + 1)
        elif re.match(r"-i.+", word):
            allowed.add(position)
        elif re.match(r"(-o)?IdentityFile=", word, re.I):
            allowed.add(position)
        elif word == "-o" and position + 1 < len(arguments) and re.match(r"IdentityFile", arguments[position + 1], re.I):
            allowed.add(position + 1)
    return allowed


def _prose_operands(name: str, arguments: list[str]) -> set[int]:
    """Positions of arguments that are message text, which no command opens as a path."""
    if name in ("treectl", "treehouse", "aterm") and arguments[:1] == ["send"]:
        positions = set(range(1, len(arguments)))
    elif name in MESSAGE_FLAGS:
        positions = {i + 1 for i, word in enumerate(arguments[:-1]) if MESSAGE_FLAGS[name].fullmatch(word)}
    else:
        return set()
    return {i for i in positions if any(map(str.isspace, arguments[i]))}


def _inspect(command: str, cwd: str, found: list[str]) -> None:
    outer, inners = split_substitutions(strip_comments(strip_heredocs(command)))
    for inner in inners:
        _inspect(inner, cwd, found)
    for words in _segments(_words(outer)):
        index = _command_index(words)
        if index >= len(words):
            continue
        name, arguments = PurePosixPath(words[index]).name, words[index + 1:]
        if name in SHELLS:
            for position, flag in enumerate(arguments[:-1]):
                if re.fullmatch(r"-[a-zA-Z]*c[a-zA-Z]*", flag):
                    _inspect(arguments[position + 1], cwd, found)
        elif name == "eval":
            _inspect(" ".join(arguments), cwd, found)
        allowed = _identity_operands(arguments) if name in SSH_TOOLS else _prose_operands(name, arguments)
        for position, word in enumerate(arguments):
            if position in allowed or name in METADATA:
                continue
            reason = named_path(word, cwd)
            if reason:
                found.append(reason)
                return


def refusal(payload: dict) -> str:
    """The reason to refuse this tool call, or an empty string to let it run."""
    tool, given = payload.get("tool_name"), payload.get("tool_input") or {}
    cwd = payload.get("cwd") if isinstance(payload.get("cwd"), str) else os.getcwd()
    found: list[str] = []
    if tool == "Bash" and isinstance(given.get("command"), str):
        _inspect(given["command"], cwd, found)
    elif tool == "Read" and isinstance(given.get("file_path"), str):
        reason = named_path(given["file_path"], cwd)
        found += [reason] if reason else []
    elif tool == "Grep" and isinstance(given.get("path"), str):
        reason = named_path(given["path"], cwd)
        found += [reason] if reason else []
    return REASON.format(why=found[0]) if found else ""


def span(rule: str, tool: str) -> None:
    """Report a refusal to telemetry. A failure to do so never changes the refusal."""
    try:
        sys.path.insert(0, str(Path(__file__).resolve().parent / "fs-shims"))
        from refusal_span import emit

        emit("key-guard", rule, "claude-hook", tool)
    except BaseException:  # noqa: BLE001 - telemetry is best effort
        pass


def main() -> int:
    try:
        payload = json.load(sys.stdin)
        reason = refusal(payload) if isinstance(payload, dict) else ""
    except Exception as error:  # noqa: BLE001 - a broken guard fails open
        print(f"seat_key_guard: passed the call, it could not read it: {error}", file=sys.stderr)
        return 0
    if reason:
        print(reason, file=sys.stderr)
        span("key-read", str(payload.get("tool_name", "")))
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
