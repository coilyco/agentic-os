#!/usr/bin/env python3
"""Claude hook: keep secret environment values out of a seat's transcript (COI-4855).

PreToolUse refuses a Bash command that would print the environment. PostToolUse
replaces secret values in the output of a command that ran. One script, both events.
Fails open, so a broken guard stops no seat. Limits: references/secret-guard.md.
"""
from __future__ import annotations

import json
import os
import re
import shlex
import sys
from pathlib import Path, PurePosixPath

sys.path.insert(0, str(Path(__file__).resolve().parent))
from seat_shell_words import (  # noqa: E402
    array_spans,
    expanding_heredocs,
    expands_nothing,
    split_substitutions,
    strip_comments,
    strip_heredocs,
)

SECRET_NAME = re.compile(r"TOKEN|SECRET|PASSWORD|PASSWD|KEY|AUTHORIZATION|CREDENTIAL", re.I)
# Names that match above and hold a setting, a count or a path.
PLAIN_NAME = re.compile(r"^GIT_CONFIG_KEY_\d+$|KEYRING|TOKENS$|_(PATH|FILE|DIR|SOCK)$", re.I)
TOKEN_SHAPES = re.compile(
    r"gh[opsur]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|(?:AKIA|ASIA)[0-9A-Z]{16}"
    r"|lin_(?:api|oauth)_[A-Za-z0-9]{32,}"
    r"|sk-ant-[A-Za-z0-9_-]{20,}|eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}"
)
# `$X`, `${X}` and `${X:-y}` print the value. `${X:+y}` and `${#X}` do not.
EXPANSION = re.compile(r"(?<!\\)\$(?:([A-Za-z_]\w*)|\{([A-Za-z_]\w*)(?:\}|:?[-=?]))")
ENVIRON_FILE = re.compile(r"/proc/[^/\s]+/environ")
OPERATORS = set(";&|()<>")
MESSAGE_FLAGS = {
    "git": re.compile(r"-[a-zA-Z]*m|--message"),
    "gh": re.compile(r"-[bt]|--body|--title"),
}
KEYWORDS = {"if", "then", "do", "while", "until", "else", "elif", "!", "{", "}"}
WRAPPERS = {"command", "builtin", "exec", "nohup", "time", "nice", "caffeinate", "sudo", "timeout"}
SHELLS = {"sh", "bash", "zsh", "dash", "ksh"}
SSH_VALUE_OPTIONS = {"-b", "-c", "-D", "-E", "-e", "-F", "-I", "-i", "-J", "-L", "-l", "-m", "-O", "-o", "-p", "-Q", "-R", "-S", "-W", "-w"}

REASON = (
    "refused: {why} would print secret values into this transcript (COI-4855). Check that "
    'a variable is set with `[ -n "$NAME" ] && echo set`, list names alone with '
    "`compgen -e`, and read one plain setting with `printenv NAME`. Hand a secret to a "
    "program through its environment or a pipe, never through the output."
)
REDACTED = "<REDACTED>"
# A parameter a command fetches itself is in no variable and has no token shape.
SSM_FETCH = re.compile(r"\bssm[\s\\]+get-parameter")
JSON_VALUE = re.compile(r'("Value"\s*:\s*")(?:\\.|[^"\\\n])*(?=")')
# `--output text` rows end in the value and then the version.
TEXT_VALUE = re.compile(r"^(PARAMETERS?\t(?:[^\t\n]*\t)*)[^\t\n]*(?=\t[^\t\n]*$)", re.M)
SHOWN_WHEN_HIDDEN = ("An error occurred (", "aws: error:", "seat_redact_shell: ")


def is_secret_name(name: str) -> bool:
    return bool(SECRET_NAME.search(name)) and not PLAIN_NAME.search(name)


def _words(text: str) -> list[str]:
    text = text.replace("`", " ; ").replace("\n", " ; ")
    try:
        lexer = shlex.shlex(text, posix=True, punctuation_chars=True)
        lexer.whitespace_split = True
        lexer.commenters = ""
        return list(lexer)
    except ValueError:
        return text.split()


def _segments(words: list[str]) -> list[tuple[list[str], bool]]:
    """Each simple command, and whether its stdout goes to a pipe or a file."""
    segments: list[tuple[list[str], bool]] = []
    current: list[str] = []
    elsewhere = False
    index = 0
    while index < len(words):
        word = words[index]
        index += 1
        if not (word and set(word) <= OPERATORS):
            current.append(word)
        elif set(word) & set("<>") and not set(word) & set("()"):
            descriptor = current.pop() if current and current[-1].isdigit() else ""
            target = words[index] if index < len(words) else ""
            index += 1
            to_descriptor = word == ">&" and target.isdigit()
            if ">" in word and descriptor != "2" and not to_descriptor:
                elsewhere = True
        else:
            if current:
                segments.append((current, elsewhere or word in {"|", "|&"}))
            current, elsewhere = [], False
    if current:
        segments.append((current, elsewhere))
    return segments


def _splice(words: list[str], arrays: dict[str, list[str]]) -> list[str]:
    """Words with each `${name[@]}` of a stored array replaced by what it holds."""
    spliced: list[str] = []
    for word in words:
        use = re.fullmatch(r"\$\{([A-Za-z_]\w*)\[[@*]\]\}", word)
        spliced += arrays.get(use.group(1), [word]) if use else [word]
    return spliced


def _take_arrays(
    outer: str, inners: list[str], whole: str, arrays: dict[str, list[str]]
) -> str:
    """Empty each array used only as a whole word, so it is judged where it runs."""
    spans = array_spans(outer)
    if not spans:
        return outer
    names = [name for _, _, name, _ in spans]
    seen = [word for text in (outer, *inners) for word in _words(text)]
    kept, last = [], 0
    for start, end, name, body in spans:
        words = [word for word in _words(body) if word != ";"]
        uses = len(re.findall(rf"\$\{{?[#!]?{name}\b", whole))
        exact = rf"\$\{{#?{name}\[[@*]\]\}}"
        # Anything else stays in the line, judged as a command as before.
        if names.count(name) > 1 or "`" in body or any(w and set(w) <= OPERATORS for w in words):
            continue
        if uses == sum(bool(re.fullmatch(exact, word)) for word in seen):
            arrays[name] = _splice(words, arrays)
            kept.append(f"{outer[last:start]}{name}=")
            last = end
    return "".join([*kept, outer[last:]])


def _prose(words: list[str]) -> list[str]:
    """Arguments that are text to send, which no command opens as a path."""
    index = _command_index(words)
    if index >= len(words):
        return []
    name, arguments = PurePosixPath(words[index]).name, words[index + 1:]
    if name in ("treectl", "treehouse", "aterm") and arguments[:1] == ["send"]:
        texts = arguments[1:]
    else:
        flags = MESSAGE_FLAGS.get(name)
        pairs = zip(arguments, arguments[1:]) if flags else []
        texts = [value for flag, value in pairs if flags.fullmatch(flag)]
    return [text for text in texts if any(map(str.isspace, text))]


def _reads_environ(words: list[str], command: str) -> bool:
    mentions = sum(bool(ENVIRON_FILE.search(word)) for word in words)
    # No message is exempt beside an expansion, which can make quoting read wrong.
    if not mentions or not expands_nothing(command):
        return bool(mentions)
    prose = [word for segment, _ in _segments(words) for word in _prose(segment)]
    return mentions > sum(bool(ENVIRON_FILE.search(word)) for word in prose)


def _inspect(command: str, found: list[str], inherited: dict[str, list[str]] | None = None) -> None:
    outer, inners = split_substitutions(strip_comments(strip_heredocs(command)))
    arrays = dict(inherited or {})
    outer = _take_arrays(outer, inners, command, arrays)
    for body, runs in expanding_heredocs(command):
        if ENVIRON_FILE.search(body):
            found.append("reading a process environment file")
        inners += runs
    for inner in inners:
        _inspect(inner, found, arrays)
    words = _splice(_words(outer), arrays)
    if _reads_environ(words, command):
        found.append("reading a process environment file")
    for segment, elsewhere in _segments(words):
        _inspect_words(segment, elsewhere, found, arrays)


def _inspect_words(
    words: list[str], elsewhere: bool, found: list[str], arrays: dict[str, list[str]]
) -> None:
    # `kubectl exec pod -- env`. A `--` elsewhere mostly precedes paths.
    if "--" in words and "exec" in words:
        _inspect_words(words[words.index("--") + 1:], elsewhere, found, arrays)
    index = _command_index(words)
    if index >= len(words):
        return
    name, arguments = PurePosixPath(words[index]).name, words[index + 1:]
    if name == "env":
        _env(arguments, elsewhere, found, arrays)
    elif name in SHELLS:
        for position, flag in enumerate(arguments[:-1]):
            if re.fullmatch(r"-[a-zA-Z]*c[a-zA-Z]*", flag):
                _inspect(arguments[position + 1], found)
    elif name == "eval":
        _inspect(" ".join(arguments), found, arrays)
    elif name == "ssh":
        _inspect(" ".join(_remote_command(arguments)), found)
    elif name in {"tmux", "screen", "script", "su", "watch"}:
        for argument in arguments:
            if len(argument.split()) > 1:
                _inspect(argument, found)
    else:
        why = _why(name, arguments, elsewhere)
        if why:
            found.append(why)


def _command_index(words: list[str]) -> int:
    """Skip assignments, shell keywords and plain wrappers to the command word."""
    index = 0
    wrapped = False
    while index < len(words):
        word = words[index]
        head, separator, _ = word.partition("=")
        if PurePosixPath(word).name in WRAPPERS:
            wrapped = True
        elif word in KEYWORDS or (separator and head.isidentifier()):
            pass
        elif wrapped and (word.startswith("-") or re.fullmatch(r"\d+[smhd]?", word)):
            index += 1 if word in {"-u", "-g"} else 0
        else:
            break
        index += 1
    return index


def _env(
    arguments: list[str], elsewhere: bool, found: list[str], arrays: dict[str, list[str]]
) -> None:
    index = 0
    while index < len(arguments):
        word = arguments[index]
        if word in {"-S", "--split-string"}:
            _inspect(" ".join(arguments[index + 1:]), found)
            return
        if word in {"-u", "-C", "-P", "--unset", "--chdir"}:
            index += 1
        elif word in {"--help", "--version"}:
            return
        elif not (word.startswith("-") or ("=" in word and word.partition("=")[0].isidentifier())):
            _inspect_words(arguments[index:], elsewhere, found, arrays)
            return
        index += 1
    found.append("`env` with no command")


def _remote_command(arguments: list[str]) -> list[str]:
    index = 0
    while index < len(arguments) and arguments[index].startswith("-"):
        index += 2 if arguments[index] in SSH_VALUE_OPTIONS else 1
    return arguments[index + 1:]


def _why(name: str, arguments: list[str], elsewhere: bool) -> str:
    options = [word for word in arguments if word.startswith("-")]
    names = [word.partition("=")[0] for word in arguments if not word.startswith("-")]
    if set(options) & {"--help", "--version"}:
        return ""
    if name == "printenv":
        if not names:
            return "`printenv` with no name"
        return "`printenv` of a secret" if any(map(is_secret_name, names)) else ""
    if name == "set":
        return "" if arguments else "a bare `set`"
    if name in {"export", "declare", "typeset"}:
        letters = "".join(option[1:] for option in options)
        if not names and not set(letters) & set("fF"):
            return f"`{name}` listing every variable"
        return f"`{name} -p` of a secret" if "p" in letters and any(map(is_secret_name, names)) else ""
    if name in {"echo", "printf"} and not elsewhere and "-v" not in options:
        for word in arguments:
            for plain, braced in EXPANSION.findall(word):
                # Environment secrets are upper case. `$key` is a loop variable.
                if (plain or braced).isupper() and is_secret_name(plain or braced):
                    return f"`{name}` of `${plain or braced}`"
    return ""


def refusal(command: str) -> str:
    """The reason to refuse this command, or an empty string to let it run."""
    found: list[str] = []
    _inspect(command, found)
    return REASON.format(why=found[0]) if found else ""


def secret_values() -> list[str]:
    """Secret values this seat holds, longest first so none is left half replaced."""
    values: set[str] = set()
    for name, value in os.environ.items():
        if not is_secret_name(name) or value.startswith(("/", "~")) or value.isdigit():
            continue
        # A header or a PEM block also leaks by its parts.
        parts = [value, *value.splitlines(), value.rsplit(" ", 1)[-1]]
        values.update(part for part in parts if len(part) >= 8 and not part.startswith("-----"))
    return sorted(values, key=len, reverse=True)


def fetch_mode(command: str) -> str:
    """What an SSM fetch hides: its value fields, or every line when it decrypts."""
    if not SSM_FETCH.search(command):
        return ""
    return "all" if "--with-decryption" in command else "value"


def _hidden(line: str) -> str:
    body = line.rstrip("\r\n")
    if not body or body.startswith(SHOWN_WHEN_HIDDEN):
        return line
    return REDACTED + line[len(body):]


def redact(text: str, values: list[str], mode: str = "") -> str:
    for value in values:
        text = text.replace(value, REDACTED)
    text = TOKEN_SHAPES.sub(REDACTED, text)
    if mode:
        text = TEXT_VALUE.sub(rf"\g<1>{REDACTED}", JSON_VALUE.sub(rf"\g<1>{REDACTED}", text))
    if mode == "all":
        text = "".join(map(_hidden, text.splitlines(keepends=True)))
    return text


def redacted_response(response: object, command: str = "") -> dict | None:
    """The Bash response with secrets replaced, or None when it held none."""
    if not isinstance(response, dict):
        return None
    values, mode = secret_values(), fetch_mode(command)
    cleaned = dict(response)
    for stream in ("stdout", "stderr"):
        if isinstance(cleaned.get(stream), str):
            cleaned[stream] = redact(cleaned[stream], values, mode)
    return None if cleaned == response else cleaned


def span(rule):
    """Report a refusal to telemetry. A failure to do so never changes the refusal."""
    try:
        sys.path.insert(0, str(Path(__file__).resolve().parent / "fs-shims"))
        from refusal_span import emit

        emit("secret-guard", rule, "claude-hook", "Bash")
    except BaseException:  # noqa: BLE001 - telemetry is best effort
        pass


def main() -> int:
    try:
        payload = json.load(sys.stdin)
        if payload.get("tool_name") != "Bash":
            return 0
        command = (payload.get("tool_input") or {}).get("command")
        if payload.get("hook_event_name") == "PostToolUse":
            ran = command if isinstance(command, str) else ""
            cleaned = redacted_response(payload.get("tool_response"), ran)
            if cleaned is not None:
                output = {"hookEventName": "PostToolUse", "updatedToolOutput": cleaned}
                print(json.dumps({"hookSpecificOutput": output}))
            return 0
        reason = refusal(command) if isinstance(command, str) else ""
    except Exception as error:  # noqa: BLE001 - a broken guard fails open
        print(f"seat_secret_guard: passed the call, it could not read it: {error}", file=sys.stderr)
        return 0
    if reason:
        print(reason, file=sys.stderr)
        span("secret-read")
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
