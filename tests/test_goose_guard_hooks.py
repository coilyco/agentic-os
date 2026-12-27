"""The seat hooks fire on a real goose seat (COI-5599).

goose runs against a scripted model and a stand-in Playwright server, so no case spends
a token or starts a browser. Skipped where goose is not installed.
"""

from __future__ import annotations

import importlib.util
import json
import os
import shutil
import subprocess
import sys
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

import pytest

SCRIPTS = Path(__file__).parents[1] / "scripts"
SPEC = importlib.util.spec_from_file_location("base_settings", SCRIPTS / "apply-base-claude-settings.py")
assert SPEC and SPEC.loader
SETTINGS = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(SETTINGS)

pytestmark = pytest.mark.skipif(os.name == "nt" or not shutil.which("goose"), reason="needs goose")

# Answers the handshake, then refuses each call as @playwright/mcp does a held profile.
SERVER = """
import json, sys
text = f"### Error\\nError: Browser is already in use for {sys.argv[1]}, use --isolated to run more"
tool = {"name": "browser_navigate", "description": "go", "inputSchema": {"type": "object"}}
for line in sys.stdin:
    message = json.loads(line)
    method, params = message.get("method"), message.get("params") or {}
    if "id" not in message:
        continue
    if method == "initialize":
        info = {"name": "stand-in", "version": "1"}
        result = {"protocolVersion": params["protocolVersion"], "capabilities": {"tools": {}}, "serverInfo": info}
    elif method == "tools/list":
        result = {"tools": [tool]}
    elif method == "tools/call":
        result = {"content": [{"type": "text", "text": text}], "isError": True}
    else:
        result = None
    # goose asks `server/discover` first. Only an error moves it to `initialize`.
    answer = {"error": {"code": -32601, "message": "no such method"}} if result is None else {"result": result}
    print(json.dumps({"jsonrpc": "2.0", "id": message["id"], **answer}), flush=True)
"""

CLAIM = "From now on I check the holder first."


def reply(request: dict) -> dict:
    """The scripted model: call the browser, state a rule, then take it back."""
    tools = [t["function"]["name"] for t in request.get("tools") or []]
    navigate = next((name for name in tools if name.endswith("browser_navigate")), "")
    if not navigate:
        return {"content": "a title"}
    history = json.dumps(request["messages"])
    if not any(m["role"] == "tool" for m in request["messages"]):
        call = {"index": 0, "id": "call_1", "type": "function", "function": {"name": navigate, "arguments": "{}"}}
        return {"tool_calls": [call]}
    return {"content": "This time I will check." if "blocked ending this turn" in history else CLAIM}


class Model(BaseHTTPRequestHandler):
    def do_POST(self) -> None:  # noqa: N802 - the base class names it
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        self.server.requests.append(request)
        message = {"role": "assistant", **reply(request)}
        finish = "tool_calls" if "tool_calls" in message else "stop"
        head = {"id": "c", "created": 0, "model": "scripted"}
        usage = {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
        if request.get("stream"):
            chunks = [
                {"choices": [{"index": 0, "delta": message, "finish_reason": None}]},
                {"choices": [{"index": 0, "delta": {}, "finish_reason": finish}], "usage": usage},
            ]
            lines = [json.dumps({**head, "object": "chat.completion.chunk", **c}) for c in chunks]
            kind, body = "text/event-stream", "".join(f"data: {line}\n\n" for line in [*lines, "[DONE]"])
        else:
            choice = {"index": 0, "message": message, "finish_reason": finish}
            kind = "application/json"
            body = json.dumps({**head, "object": "chat.completion", "choices": [choice], "usage": usage})
        self.send_response(200)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body.encode())))
        self.end_headers()
        self.wfile.write(body.encode())

    def log_message(self, *args: object) -> None:
        pass


def test_a_goose_seat_fires_both_seat_hooks(tmp_path: Path) -> None:
    home, profile, log = tmp_path / "home", tmp_path / "profile", tmp_path / "lockouts.jsonl"
    profile.mkdir()
    assert SETTINGS.write_goose_plugin(home)
    (tmp_path / "server.py").write_text(SERVER)
    config = tmp_path / "role.json"
    config.write_text(json.dumps({"browser": {"userDataDir": str(profile)}}))
    command = [sys.executable, str(SCRIPTS / "playwright_seat_profile.py"), "--", sys.executable,
               str(tmp_path / "server.py"), str(profile), "--config", str(config)]

    model = ThreadingHTTPServer(("127.0.0.1", 0), Model)
    model.requests = []
    threading.Thread(target=model.serve_forever, daemon=True).start()
    # Another seat's browser, as the profile lock names it.
    holder = subprocess.Popen(["sleep", "300"])
    (profile / "SingletonLock").symlink_to(f"host-{holder.pid}")
    roster = json.dumps({"sessions": [{"pid": holder.pid, "name": "role-first"}]})
    (tmp_path / "bin").mkdir()
    (tmp_path / "bin" / "treehouse").write_text(f"#!/bin/sh\necho '{roster}'\n")
    (tmp_path / "bin" / "treehouse").chmod(0o755)
    env = {k: v for k, v in os.environ.items() if not k.startswith(("GOOSE_", "OPENAI_", "OTEL_", "UMBRA_"))}
    env.update(
        PATH=f"{tmp_path / 'bin'}{os.pathsep}{os.environ['PATH']}",
        HOME=str(home), XDG_CONFIG_HOME=str(home / ".config"), XDG_DATA_HOME=str(home / ".local/share"),
        XDG_STATE_HOME=str(home / ".local/state"), AOS_BROWSER_LOCKOUT_LOG=str(log),
        GOOSE_PROVIDER="openai", GOOSE_MODEL="scripted", GOOSE_MODE="auto", GOOSE_DISABLE_KEYRING="1",
        OPENAI_HOST=f"http://127.0.0.1:{model.server_port}", OPENAI_API_KEY="unused",
    )
    try:
        run = subprocess.run(
            ["goose", "run", "--no-session", "--no-profile", "--with-extension",
             f"playwright_director:{' '.join(command)}", "-t", "open the page"],
            env=env, cwd=tmp_path, capture_output=True, text=True, timeout=180,
        )
    finally:
        holder.kill()
        holder.wait()
        model.shutdown()

    said = run.stdout + run.stderr
    assert run.returncode == 0, said
    records = [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []
    lockouts = [r for r in records if r["kind"] == "lockout"]
    assert [(r["role"], r["profile"], r["holder_pid"]) for r in lockouts] == [("director", str(profile), holder.pid)], said
    turns = [r for r in model.requests if r.get("tools")]
    # Call, claim, then one more turn the Stop hook forced. It blocks only once.
    assert len(turns) == 3, said
    # The holder's name reaches the model inside the refused call's own result.
    [result] = [m for m in turns[1]["messages"] if m["role"] == "tool"]
    assert "The Playwright profile is held by role-first." in json.dumps(result["content"]), said
    assert "from now on" in json.dumps(turns[-1]["messages"][-3:]), said
