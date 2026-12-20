"""Shell-line reading shared by the seat guard hooks."""

from __future__ import annotations

import re

# `<<EOF`, not the here-string `<<<` or an arithmetic shift.
HEREDOC = re.compile(r"(?<![<\d$(])<<(?!<)-?[ \t]*(['\"]?)([A-Za-z_]\w*)\1")
SHELL_READERS = re.compile(r"(?:^|[;&|(]\s*)(?:\S*/)?(?:bash|sh|zsh|dash|ksh|ssh)\b")


def strip_comments(command: str) -> str:
    """Drop shell comments, so one cannot swallow the lines a guard reads after it."""
    kept: list[str] = []
    quote = ""
    escaped = in_comment = False
    previous = "\n"
    for char in command:
        if in_comment:
            if char != "\n":
                continue
            in_comment = False
        if escaped:
            escaped = False
        elif char == "\\" and quote != "'":
            escaped = True
        elif quote:
            quote = "" if char == quote else quote
        elif char in "'\"":
            quote = char
        elif char == "#" and previous in " \t\n;&|(":
            in_comment = True
            continue
        kept.append(char)
        previous = char
    return "".join(kept)


def strip_heredocs(command: str) -> str:
    """Drop heredoc bodies, which are data, unless a shell reads them."""
    lines = command.split("\n")
    kept: list[str] = []
    index = 0
    while index < len(lines):
        line = lines[index]
        kept.append(line)
        index += 1
        for match in HEREDOC.finditer(line):
            closing = match.group(2)
            end = next((n for n in range(index, len(lines)) if lines[n].strip() == closing), None)
            if end is None:
                continue
            if SHELL_READERS.search(line[: match.start()]):
                kept.extend(lines[index:end])
            index = end + 1
    return "\n".join(kept)


def split_substitutions(command: str) -> tuple[str, list[str]]:
    """The line with each `$(...)` blanked, and what each one runs."""
    outer: list[str] = []
    inners: list[str] = []
    single = False
    double = False
    index = 0
    while index < len(command):
        char = command[index]
        if char == "\\" and not single:
            outer.append(command[index : index + 2])
            index += 2
            continue
        if char == "'" and not double:
            single = not single
        elif char == '"' and not single:
            double = not double
        elif not single and command.startswith("$(", index) and not command.startswith("$((", index):
            end = _closing(command, index + 2)
            if end:
                inners.append(command[index + 2 : end])
                outer.append("_SUBSTITUTED_")
                index = end + 1
                continue
        outer.append(char)
        index += 1
    return "".join(outer), inners


ARRAY_HEAD = re.compile(r"(?<![^\s;&|(])([A-Za-z_]\w*)=\(")


def array_spans(command: str) -> list[tuple[int, int, str, str]]:
    """Each unquoted `name=(body)`: where it starts, where it ends, the name and the body."""
    spans: list[tuple[int, int, str, str]] = []
    single = double = False
    index = 0
    while index < len(command):
        char = command[index]
        if char == "\\" and not single:
            index += 2
            continue
        if char == "'" and not double:
            single = not single
        elif char == '"' and not single:
            double = not double
        elif not single and not double:
            head = ARRAY_HEAD.match(command, index)
            end = _closing(command, head.end()) if head else 0
            if head and end:
                spans.append((index, end + 1, head.group(1), command[head.end() : end]))
                index = end + 1
                continue
        index += 1
    return spans


def backtick_bodies(command: str) -> list[str]:
    """What each backtick pair outside single quotes runs."""
    ticks: list[int] = []
    single = double = False
    index = 0
    while index < len(command):
        char = command[index]
        if char == "\\" and not single:
            index += 2
            continue
        if char == "'" and not double:
            single = not single
        elif char == '"' and not single:
            double = not double
        elif char == "`" and not single:
            ticks.append(index)
        index += 1
    return [command[a + 1 : b] for a, b in zip(ticks[::2], ticks[1::2])]


def _closing(command: str, start: int) -> int:
    """The index of the `)` that closes a substitution opened just before start, else 0."""
    depth, quote, index = 1, "", start
    while index < len(command):
        char = command[index]
        if char == "\\" and quote != "'":
            index += 2
            continue
        if quote:
            quote = "" if char == quote else quote
        elif char in "'\"":
            quote = char
        else:
            depth += {"(": 1, ")": -1}.get(char, 0)
            if depth == 0:
                return index
        index += 1
    return 0
