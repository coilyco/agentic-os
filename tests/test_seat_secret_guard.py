"""Tests for the seat secret guard (COI-4855). Every secret here is made up."""

from __future__ import annotations

import importlib.util
import json
import os
import stat
import subprocess
import sys
from pathlib import Path

import pytest

SCRIPT = Path(__file__).parents[1] / "scripts" / "seat_secret_guard.py"
SPEC = importlib.util.spec_from_file_location("seat_secret_guard", SCRIPT)
assert SPEC and SPEC.loader
GUARD = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(GUARD)

# Joined at run time, so no tracked line is shaped like a real token.
FAKE_GH = "gho_" + "a1B2" * 9
FAKE_OPAQUE = "not-a-shaped-value-" + "0123456789"

REFUSED = [
    # The done-when, and the shape of the incident.
    "env | grep GH_TOKEN",
    "env",
    "env 2>&1 | grep -i token",
    "env -0 | tr '\\0' '\\n'",
    "env > /tmp/dump",
    "cd /tmp && env | sort",
    "# look for the token\nenv | grep TOKEN",
    "X=$(env)",
    'echo "$(env | grep TOKEN)"',
    'echo "$(echo $GH_TOKEN)"',
    'echo "n=$(env | grep -c "TOKEN")"',
    "printenv",
    "printenv GH_TOKEN",
    "printenv HOME LINEAR_MCP_AUTHORIZATION",
    "set",
    "set | grep KEY",
    "export",
    "export -p",
    "declare -p",
    "declare -x | grep SECRET",
    "declare -p GH_TOKEN",
    "echo $GH_TOKEN",
    'echo "token=${GH_TOKEN}"',
    'echo "${GH_TOKEN:-unset}"',
    "printf '%s' \"$AWS_SECRET_ACCESS_KEY\"",
    "cat /proc/self/environ",
    "tr '\\0' '\\n' < /proc/1234/environ",
    "bash -c 'env | grep TOKEN'",
    "eval 'printenv GH_TOKEN'",
    "ssh kai@kai-server env",
    "ssh -o BatchMode=yes host 'printenv | grep KEY'",
    "kubectl exec pod -- env",
    "env FOO=1 printenv GH_TOKEN",
    "sudo -u kai env",
    "timeout 5 env",
    "if env | grep -q GH_TOKEN; then echo y; fi",
    "bash <<'EOF'\nenv\nEOF",
    "echo $((1<<n))\nenv",
    "cat <<EOF\nno terminator\nenv",
    # An array is judged where it runs, so these still print the environment (COI-5552).
    'x=(env); "${x[@]}"',
    'x=(env -0); ${x[*]}',
    'x=(env); "${x[0]}"',
    'x=(env); echo "$("${x[@]}")"',
    'x=(env); eval \'"${x[@]}"\'',
    'x=(env -i); sudo "${x[@]}"',
    "x=(`env`)",
    'x=(<(env)); cat "${x[@]}"',
    'x=(env); x=(ls); "${x[@]}"',
    'f=(/proc/self/environ); cat "${f[@]}"',
    't=("$GH_TOKEN"); echo "${t[@]}"',
    'x=(env); y="${x[@]}"; $y',
    'x=(env); out=$("${x[@]}")',
    # A message must not hide a read of the path (COI-5552).
    'treehouse send eng-platform "read this: $(cat /proc/self/environ)"',
    'git commit -m "on `cat /proc/self/environ` now"',
    "treehouse send eng-platform 'all good' < /proc/self/environ",
    "gh pr create --body-file /proc/self/environ",
    "python3 -c 'print(open(\"/proc/self/environ\").read())'",
    'echo "see /proc/self/environ" | xargs -n1 cat',
    "cat <<EOF\n$(env)\nEOF",
    # A `case` arm or a comment holds a `)` that closes nothing (COI-5556).
    "cat <<X\n$(case a in a) env;; esac)\nX",
    "cat <<X\n$(true # )\nenv\n)\nX",
    'cat <<X\n$(case "$y" in b) ls;; *) env;; esac)\nX',
    "cat <<X\n$(case a in (a) env;; esac)\nX",
    "cat <<X\n$(if true; then case a in a) env;; esac; fi)\nX",
    "cat <<X\n$(env | grep case in)\nX",
    "echo $(case a in a) env;; esac)",
    "cat <<EOF\nit's `cat /proc/self/environ`\nEOF",
]

PASSED = [
    '[ -n "$GH_TOKEN" ] && echo set',
    'test -n "${GH_TOKEN:-}" && echo "GH_TOKEN is set"',
    'echo "${GH_TOKEN:+set}"',
    'echo "${#GH_TOKEN}"',
    "echo GH_TOKEN",
    "echo $HOME $AOS_NATIVE_SESSION",
    "echo $CLAUDE_CODE_MAX_OUTPUT_TOKENS",
    "printenv AOS_NATIVE_SESSION",
    "compgen -e | grep TOKEN",
    "env FOO=bar python3 -V",
    "env -i PATH=/usr/bin make",
    "env -u GH_TOKEN git status",
    "set -euo pipefail",
    "set -- a b",
    "export FOO=bar",
    "export GH_TOKEN",
    "declare -a items=()",
    "declare -F",
    'printf \'header = "Authorization: Bearer %s"\' "$GH_TOKEN" | curl -K - https://example.test',
    'echo "$GH_TOKEN" > "$TMPDIR/value"',
    "curl -H @- <<EOF\nAuthorization: token $GH_TOKEN\nEOF",
    "git commit -m 'refuse env | grep GH_TOKEN'",
    "grep -rn env scripts/",
    "ls  # env",
    'echo "hits=$(grep -c "$GH_TOKEN" log)"',
    'for key in a b; do echo "$key"; done',
    "echo '$(env)'",
    "python3 - <<'EOF'\nseen = set()\nEOF",
    "cat <<X\n$(case a in a) echo hi;; esac)\nenv stays text here\nX",
    "cat <<X\n$(date # )\n)\nenv stays text here\nX",
    "cat <<X\n$(echo ${#HOME} $#)\nenv stays text here\nX",
    "cat > x.sh <<'EOF'\ncat <<X\n$(env)\nX\nEOF",
    "git commit -m \"$(cat <<'EOF'\nfix: what env prints\n\nset\nEOF\n)\"",
    "git log --oneline -- env set",
    # An array assignment runs nothing (COI-5552).
    'base=(env -i HOME=/h PATH=/usr/bin); "${base[@]}" git ls-remote origin',
    'base=(\n  env -i\n  HOME=/h\n)\n"${base[@]}" TOKEN_ONLY=1 git status',
    "unused=(env)",
    'run=(env FOO=1 make); echo "${#run[@]}"; "${run[@]}"',
    'base=(env -i HOME=/h); ref=$("${base[@]}" git rev-parse HEAD)',
]


SENDERS = ["treehouse send eng-platform", "git commit -m", "gh pr create --body"]
# What the shell expands inside a message. Each one must stay refused (COI-5552).
EXPANDED = {
    "dollar_paren": '"x $(cat /proc/self/environ)"',
    "redirect": '"x $(< /proc/self/environ)"',
    "backtick": '"x `cat /proc/self/environ`"',
    "arithmetic": '"x $(( $(cat /proc/self/environ) ))"',
    "case_paren": '"$(case a in a) cat /proc/self/environ;; esac)"',
    "comment_paren": '"$(true # )\ncat /proc/self/environ\n)"',
    "default": '"x ${f:-/proc/self/environ}"',
    "nested_heredoc": '"$(cat <<EOF\n$(cat /proc/self/environ)\nEOF\n)"',
    "heredoc_case_paren": '"$(cat <<EOF\n$(case a in a) cat /proc/self/environ;; esac)\nEOF\n)"',
    "heredoc_comment_paren": '"$(cat <<EOF\n$(true # )\ncat /proc/self/environ\n)\nEOF\n)"',
    "quote_parity": '"$(true # )\necho "x "; case a in a) cat /proc/self/environ;; esac\n)"',
}
LITERAL = {
    "single": "'the guard refused /proc/self/environ here'",
    "single_shaped": "'never write $(cat /proc/self/environ) or `/proc/1/environ`'",
    "double": '"the guard refused /proc/self/environ here"',
    "two_lines": '"first line\nthen /proc/self/environ"',
}
ASSIGNED = {
    "variable": 'f=/proc/self/environ; {} "x $f"',
    "variable_cat": 'f=/proc/self/environ; {} "x $(cat $f)"',
    "array": 'f=(/proc/self/environ); {} "x ${f[@]}"',
}


@pytest.mark.parametrize("sender", SENDERS)
@pytest.mark.parametrize("shape", EXPANDED)
def test_an_expansion_in_a_message_is_refused(sender: str, shape: str) -> None:
    assert "COI-4855" in GUARD.refusal(f"{sender} {EXPANDED[shape]}")


@pytest.mark.parametrize("sender", SENDERS)
@pytest.mark.parametrize("shape", LITERAL)
def test_a_literal_message_naming_the_path_runs(sender: str, shape: str) -> None:
    assert GUARD.refusal(f"{sender} {LITERAL[shape]}") == ""


@pytest.mark.parametrize("sender", SENDERS)
@pytest.mark.parametrize("shape", ASSIGNED)
def test_a_message_expanding_an_assigned_path_is_refused(sender: str, shape: str) -> None:
    command = ASSIGNED[shape].replace("{}", sender)
    assert "COI-4855" in GUARD.refusal(command)


@pytest.mark.parametrize("command", REFUSED)
def test_a_command_that_would_print_secrets_is_refused(command: str) -> None:
    assert "COI-4855" in GUARD.refusal(command), command


@pytest.mark.parametrize("command", PASSED)
def test_a_command_that_prints_no_secret_runs(command: str) -> None:
    assert GUARD.refusal(command) == "", command


@pytest.fixture
def secrets(monkeypatch: pytest.MonkeyPatch) -> None:
    for name in list(os.environ):
        if GUARD.is_secret_name(name):
            monkeypatch.delenv(name)
    monkeypatch.setenv("GH_TOKEN", FAKE_GH)
    monkeypatch.setenv("LINEAR_MCP_AUTHORIZATION", f"Bearer {FAKE_OPAQUE}")
    monkeypatch.setenv("ATERM_PROVISION_SECRET_FILE", "/etc/aterm/treehouse/secret")


def test_held_values_and_token_shapes_are_replaced(secrets: None) -> None:
    other = "ghp_" + "Z9y8" * 9
    response = {"stdout": f"a={FAKE_GH} b={FAKE_OPAQUE} c={other}", "stderr": "", "interrupted": False, "isImage": False}

    cleaned = GUARD.redacted_response(response)

    assert cleaned == {**response, "stdout": "a=<REDACTED> b=<REDACTED> c=<REDACTED>"}


def test_a_linear_key_the_seat_does_not_hold_is_replaced_by_its_shape(secrets: None) -> None:
    # A command can fetch one itself, so no variable of the seat's carries it.
    keys = [f"lin_{kind}_" + "Q7r2" * 10 for kind in ("api", "oauth")]
    response = {"stdout": " ".join(keys), "stderr": "", "interrupted": False, "isImage": False}

    assert GUARD.redacted_response(response)["stdout"] == "<REDACTED> <REDACTED>"


def test_output_with_no_secret_is_left_alone(secrets: None) -> None:
    response = {"stdout": "/etc/aterm/treehouse/secret is a path", "stderr": "", "interrupted": False}

    assert GUARD.redacted_response(response) is None


def run_hook(payload: dict) -> subprocess.CompletedProcess[str]:
    env = {**os.environ, "GH_TOKEN": FAKE_GH}
    return subprocess.run([sys.executable, str(SCRIPT)], input=json.dumps(payload), env=env, capture_output=True, text=True, check=False)


def test_the_hook_refuses_before_and_redacts_after() -> None:
    assert SCRIPT.stat().st_mode & stat.S_IXUSR

    before = run_hook({"hook_event_name": "PreToolUse", "tool_name": "Bash", "tool_input": {"command": "env | grep GH_TOKEN"}})
    assert before.returncode == 2
    assert FAKE_GH not in before.stdout + before.stderr

    response = {"stdout": f"{FAKE_GH}\n", "stderr": "", "interrupted": False, "isImage": False}
    after = run_hook({"hook_event_name": "PostToolUse", "tool_name": "Bash", "tool_response": response})
    assert after.returncode == 0
    assert json.loads(after.stdout)["hookSpecificOutput"]["updatedToolOutput"]["stdout"] == "<REDACTED>\n"


def test_input_it_cannot_read_passes() -> None:
    result = subprocess.run([sys.executable, str(SCRIPT)], input="not json", capture_output=True, text=True, check=False)

    assert result.returncode == 0


def test_the_hook_hides_a_parameter_the_command_fetched() -> None:
    fetch = "aws ssm get-parameter --name /a/b --with-decryption --query Parameter.Value"
    note = "seat_redact_shell: output hidden\n"
    cleaned = GUARD.redacted_response({"stdout": "made-up-plain\n", "stderr": note}, fetch)
    assert cleaned == {"stdout": "<REDACTED>\n", "stderr": note}
    assert GUARD.redacted_response({"stdout": "made-up-plain\n"}, "aws s3 ls") is None
