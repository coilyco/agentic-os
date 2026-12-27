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


def expanding_heredocs(command: str) -> list[tuple[str, list[str]]]:
    """Each unquoted heredoc body that runs something, with what it runs."""
    lines = command.split("\n")
    found: list[tuple[str, list[str]]] = []
    index = 0
    while index < len(lines):
        line = lines[index]
        index += 1
        for match in HEREDOC.finditer(line):
            quoted, closing = match.groups()
            end = next((n for n in range(index, len(lines)) if lines[n].strip() == closing), None)
            if end is None:
                continue
            # Skip the body either way, so a heredoc quoted inside one is only text.
            body, index = "\n".join(lines[index:end]), end + 1
            if quoted or not re.search(r"(?<!\\)(\$\((?!\()|`)", body):
                continue
            # A quote in the body is text, so it hides no substitution.
            inners = re.findall(r"(?<!\\)`([^`]*)`", body)
            for opened in re.finditer(r"(?<!\\)\$\((?!\()", body):
                close = _closing(body, opened.end())
                if close:
                    inners.append(body[opened.end() : close])
            found.append((body, inners))
    return found


def expands_nothing(command: str) -> bool:
    """True when no `$`, backtick, heredoc or comment sits outside single quotes."""
    quote = ""
    index = 0
    while index < len(command):
        char = command[index]
        if char == "\\" and quote != "'":
            index += 2
            continue
        if quote == "'":
            quote = "" if char == "'" else quote
        elif char in "$`" or (not quote and (char == "#" or command.startswith("<<", index))):
            return False
        elif quote:
            quote = "" if char == quote else quote
        elif char in "'\"":
            quote = char
        index += 1
    return not quote


CASE_HEAD = re.compile(r"case\s+(\"[^\"]*\"|'[^']*'|\$\([^()]*\)|\S+)\s+in(?=\s|$)")
ESAC = re.compile(r"esac(?![\w-])")
AFTER_KEYWORD = re.compile(r"(?<![\w-])(then|do|else)$")


def _starts_command(before: str) -> bool:
    before = before.rstrip(" \t")
    return not before or before[-1] in "\n;&|({)" or bool(AFTER_KEYWORD.search(before))


def _closing(command: str, start: int) -> int:
    """The index of the `)` that closes a substitution opened just before start, else 0."""
    depth, quote, index = 1, "", start
    # One entry per open `case`, true while the next bare `)` ends one of its patterns.
    cases: list[bool] = []
    while index < len(command):
        char = command[index]
        if char == "\\" and quote != "'":
            index += 2
            continue
        if quote:
            quote = "" if char == quote else quote
        elif char in "'\"":
            quote = char
        elif char == "#" and (index == start or command[index - 1] in " \t\n;&|()"):
            index = command.find("\n", index)
            if index < 0:
                return 0
            continue
        elif (head := CASE_HEAD.match(command, index)) and _starts_command(command[start:index]):
            cases.append(True)
            index = head.end()
            continue
        elif cases and ESAC.match(command, index) and _starts_command(command[start:index]):
            cases.pop()
        elif cases and command.startswith((";;", ";&"), index):
            cases[-1] = True
            index += 2
            continue
        elif char == ")" and cases and cases[-1]:
            cases[-1] = False
        else:
            if char == "(" and cases:
                cases[-1] = False
            depth += {"(": 1, ")": -1}.get(char, 0)
            if depth == 0:
                return index
        index += 1
    return 0
