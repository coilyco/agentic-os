"""Tests for refusal spans from the Python guards (COI-5420).

A local HTTP server stands in for the collector, so every case reads the span a
real guard process sent. Nothing here reaches a network beyond loopback.
"""

from __future__ import annotations

import json
import os
import subprocess
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parent.parent
SHIMS = ROOT / "scripts" / "fs-shims"
INSTALL = SHIMS / "install.sh"
sys.path.insert(0, str(SHIMS))
import refusal_span  # noqa: E402

ATTR_ENV = "seat.name=SPAN_TEST_SEAT,seat.role=SPAN_TEST_ROLE,seat.none=SPAN_TEST_NOPE"


class Collector:
    def __init__(self) -> None:
        self.bodies: list[dict] = []
        self.headers: list[dict] = []
        outer = self

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self) -> None:  # noqa: N802 - http.server's name
                size = int(self.headers.get("Content-Length", 0))
                outer.bodies.append(json.loads(self.rfile.read(size)))
                outer.headers.append({k.lower(): v for k, v in self.headers.items()})
                self.send_response(200)
                self.end_headers()

            def log_message(self, *args: object) -> None:
                pass

        self.server = HTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.server.server_port}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def wait(self, seconds: float = 8.0) -> dict:
        deadline = time.time() + seconds
        while time.time() < deadline:
            if self.bodies:
                return self.bodies[0]
            time.sleep(0.05)
        raise AssertionError("no span reached the collector")

    def close(self) -> None:
        self.server.shutdown()


@pytest.fixture
def collector():
    c = Collector()
    yield c
    c.close()


def telemetry_env(url: str) -> dict[str, str]:
    return {
        "OTEL_EXPORTER_OTLP_ENDPOINT": url,
        "OTEL_EXPORTER_OTLP_HEADERS": "x-honeycomb-team=test-key",
        "UMBRA_OTEL_ATTR_ENV": ATTR_ENV,
        "SPAN_TEST_SEAT": "keen-beetle",
        "SPAN_TEST_ROLE": "eng-platform",
    }


def attrs(body: dict) -> dict[str, object]:
    span = body["resourceSpans"][0]["scopeSpans"][0]["spans"][0]
    return {a["key"]: next(iter(a["value"].values())) for a in span["attributes"]}


def resource(body: dict) -> dict[str, object]:
    rows = body["resourceSpans"][0]["resource"]["attributes"]
    return {a["key"]: next(iter(a["value"].values())) for a in rows}


def test_endpoint_follows_the_standard_variables() -> None:
    assert refusal_span.endpoint({}) == ""
    assert refusal_span.endpoint({"OTEL_EXPORTER_OTLP_ENDPOINT": "http://h:1/"}) == "http://h:1/v1/traces"
    assert refusal_span.endpoint({"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://h:1/t"}) == "http://h:1/t"
    on = {"OTEL_EXPORTER_OTLP_ENDPOINT": "http://h:1"}
    assert refusal_span.endpoint({**on, "OTEL_SDK_DISABLED": "true"}) == ""
    assert refusal_span.endpoint({**on, "OTEL_TRACES_EXPORTER": "none"}) == ""


def test_endpoint_falls_back_to_the_umbra_variable() -> None:
    fallback = {"UMBRA_OTEL_ENDPOINT": "http://u:2/"}
    assert refusal_span.endpoint(fallback) == "http://u:2/v1/traces"
    assert refusal_span.endpoint({**fallback, "OTEL_TRACES_EXPORTER": "none"}) == "http://u:2/v1/traces"
    assert refusal_span.endpoint({**fallback, "OTEL_EXPORTER_OTLP_ENDPOINT": "http://h:1"}) == "http://h:1/v1/traces"
    assert refusal_span.endpoint({**fallback, "OTEL_SDK_DISABLED": "true"}) == ""


def test_payload_marks_a_refusal_the_way_umbra_does() -> None:
    env = telemetry_env("http://127.0.0.1:1")
    body = refusal_span.payload("git", "no-verify", "git", "commit", env)
    span = body["resourceSpans"][0]["scopeSpans"][0]["spans"][0]
    assert span["status"] == {"code": 1}, "a refusal is a successful boundary, never an error"
    got = attrs(body)
    assert got["umbra.refused"] is True
    assert got["umbra.outcome"] == "refused"
    assert got["umbra.verb"] == "git.git.commit"
    assert got["guard.rule"] == "no-verify"
    res = resource(body)
    assert res["service.name"] == "aos-guard-git"
    assert res["seat.name"] == "keen-beetle" and res["seat.role"] == "eng-platform"
    assert "seat.none" not in res, "an unset variable adds no attribute"
    assert res["host.name"]


def test_host_name_is_lowercase_whichever_source_names_it() -> None:
    env = {**telemetry_env("http://127.0.0.1:1"), "UMBRA_OTEL_ATTR_ENV": "host.name=SPAN_TEST_NODE", "SPAN_TEST_NODE": "KAI-SERVER"}
    assert resource(refusal_span.payload("fs", "outside-shadow", "rm", "", env))["host.name"] == "kai-server"
    bare = {k: v for k, v in env.items() if k != "SPAN_TEST_NODE"}
    host = resource(refusal_span.payload("fs", "outside-shadow", "rm", "", bare))["host.name"]
    assert host == host.lower() and host


@pytest.mark.parametrize(
    ("guard", "reason", "slug"),
    [
        ("git", "--no-verify on `commit`", "no-verify"),
        ("git", "core.hooksPath on the command line", "hooks-path"),
        ("git", "the forcing refspec +main", "force"),
        ("git", "a surprise nobody listed", "other"),
        ("kube", "x is an admin kubeconfig", "admin-credential"),
        ("ssh", "h is a fleet host and this seat's role is r", "fleet-host-role"),
    ],
)
def test_classify_gives_a_stable_slug(guard: str, reason: str, slug: str) -> None:
    assert refusal_span.classify(guard, reason) == slug


def test_emit_delivers_one_span_with_the_configured_header(collector, monkeypatch) -> None:
    for key, value in telemetry_env(collector.url).items():
        monkeypatch.setenv(key, value)
    refusal_span.emit("fs", "outside-shadow", "rm")
    got = attrs(collector.wait())
    assert got["guard.layer"] == "fs" and got["guard.rule"] == "outside-shadow"
    assert collector.headers[0]["x-honeycomb-team"] == "test-key"


def test_emit_without_an_endpoint_starts_nothing(monkeypatch) -> None:
    monkeypatch.delenv("OTEL_EXPORTER_OTLP_ENDPOINT", raising=False)
    monkeypatch.delenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", raising=False)

    def boom(*args: object, **kwargs: object) -> None:
        raise AssertionError("started a process with no collector configured")

    monkeypatch.setattr(subprocess, "Popen", boom)
    refusal_span.emit("fs", "outside-shadow", "rm")


def test_emit_never_raises_when_the_process_cannot_start(monkeypatch) -> None:
    monkeypatch.setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")

    def boom(*args: object, **kwargs: object) -> None:
        raise OSError("no fork")

    monkeypatch.setattr(subprocess, "Popen", boom)
    refusal_span.emit("fs", "outside-shadow", "rm")


def test_a_dead_collector_does_not_slow_the_refusal(monkeypatch) -> None:
    monkeypatch.setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://10.255.255.1:9")
    start = time.monotonic()
    refusal_span.emit("fs", "outside-shadow", "rm")
    assert time.monotonic() - start < 1.0


@pytest.fixture
def shims(tmp_path: Path) -> Path:
    dest = tmp_path / "shims"
    subprocess.run(["sh", str(INSTALL), str(dest)], check=True, capture_output=True)
    assert (dest / "refusal_span.py").is_file(), "install.sh must copy the telemetry module"
    return dest


def test_an_fs_shim_refusal_reaches_the_collector_and_keeps_exit_2(collector, shims, tmp_path) -> None:
    shadow = tmp_path / "shadow"
    (shadow / "projects").mkdir(parents=True)
    victim = tmp_path / "elsewhere" / "decoy"
    victim.mkdir(parents=True)
    env = {
        **os.environ,
        **telemetry_env(collector.url),
        "AOS_NATIVE_SESSION_PROJECTS": str(shadow / "projects"),
        "PATH": f"{shims}{os.pathsep}/usr/bin:/bin",
    }
    run = subprocess.run([str(shims / "rm"), "-rf", str(victim)], env=env, capture_output=True, text=True)
    assert run.returncode == 2 and victim.exists()
    got = attrs(collector.wait())
    assert got["guard.layer"] == "fs" and got["guard.rule"] == "outside-shadow"
    assert resource(collector.bodies[0])["seat.name"] == "keen-beetle"


def test_a_shim_in_a_seat_without_otel_endpoint_still_reaches_the_collector(collector, shims, tmp_path) -> None:
    (tmp_path / "shadow" / "projects").mkdir(parents=True)
    victim = tmp_path / "elsewhere" / "decoy"
    victim.mkdir(parents=True)
    seat = telemetry_env(collector.url)
    seat["UMBRA_OTEL_ENDPOINT"] = seat.pop("OTEL_EXPORTER_OTLP_ENDPOINT")
    env = {
        **{k: v for k, v in os.environ.items() if not k.startswith("OTEL_")},
        **seat,
        "OTEL_TRACES_EXPORTER": "none",
        "AOS_NATIVE_SESSION_PROJECTS": str(tmp_path / "shadow" / "projects"),
        "PATH": f"{shims}{os.pathsep}/usr/bin:/bin",
    }
    run = subprocess.run([str(shims / "rm"), "-rf", str(victim)], env=env, capture_output=True, text=True)
    assert run.returncode == 2 and victim.exists()
    assert attrs(collector.wait())["guard.layer"] == "fs"


def test_an_aws_shim_refusal_reaches_the_collector(collector, shims, tmp_path) -> None:
    fake = tmp_path / "bin"
    fake.mkdir()
    (fake / "aws").write_text('#!/bin/sh\necho RAN\n')
    (fake / "aws").chmod(0o755)
    env = {
        **os.environ,
        **telemetry_env(collector.url),
        "AGENT_GIT_ATTRIBUTION_ROLE": "builder",
        "PATH": f"{shims}{os.pathsep}{fake}{os.pathsep}/usr/bin:/bin",
    }
    run = subprocess.run(
        [str(shims / "aws"), "ssm", "delete-parameter", "--name", "/throwaway"],
        env=env, capture_output=True, text=True,
    )
    assert run.returncode == 2 and "RAN" not in run.stdout
    assert attrs(collector.wait())["guard.rule"] == "ssm-delete-parameter"


@pytest.mark.parametrize("variable", ["OTEL_EXPORTER_OTLP_ENDPOINT", "UMBRA_OTEL_ENDPOINT"])
def test_the_go_seat_guard_sends_the_same_span(collector, seatguard_binary, tmp_path, variable) -> None:
    config = tmp_path / ".config" / "agentic-os" / "kube-guard.txt"
    config.parent.mkdir(parents=True)
    config.write_text("role keeper\ncontext boss-context\n")
    (tmp_path / "kubectl").symlink_to(seatguard_binary)
    fake = tmp_path / "bin"
    fake.mkdir()
    (fake / "kubectl").write_text("#!/bin/sh\necho RAN\n")
    (fake / "kubectl").chmod(0o755)
    env = {**telemetry_env(collector.url), "HOME": str(tmp_path), "PATH": str(fake)}
    env[variable] = env.pop("OTEL_EXPORTER_OTLP_ENDPOINT")
    if variable == "UMBRA_OTEL_ENDPOINT":
        env["OTEL_TRACES_EXPORTER"] = "none"  # as a claude seat's launcher sets it
    run = subprocess.run(
        [str(tmp_path / "kubectl"), "-v=1", "get", "--context", "boss-context"],
        env=env, capture_output=True, text=True,
    )
    assert run.returncode == 2 and "RAN" not in run.stdout
    body = collector.wait()
    expected = refusal_span.payload("kube", "admin-credential", "kubectl", "get", env)
    assert attrs(body) == attrs(expected)
    assert resource(body) == resource(expected)
    span = body["resourceSpans"][0]["scopeSpans"][0]["spans"][0]
    assert span["status"] == {"code": 1} and span["name"] == "kube refused"
    assert collector.headers[0]["x-honeycomb-team"] == "test-key"


def test_a_claude_hook_refusal_reaches_the_collector(collector) -> None:
    payload = {"tool_name": "Bash", "tool_input": {"command": "env -i HOME=/tmp/scratch claude"}}
    env = {
        **os.environ,
        **telemetry_env(collector.url),
        "HOME": "/Users/seat",
        "CLAUDE_CONFIG_DIR": "/Users/seat/.claude-seats",
    }
    env.pop("XDG_CONFIG_HOME", None)
    run = subprocess.run(
        [sys.executable, str(ROOT / "scripts" / "seat_login_guard.py")],
        input=json.dumps(payload), env=env, capture_output=True, text=True,
    )
    assert run.returncode == 2
    got = attrs(collector.wait())
    assert got["guard.layer"] == "login-guard" and got["guard.rule"] == "login-var"


def test_a_rule_claim_block_reaches_the_collector_and_still_blocks(collector) -> None:
    payload = {"hook_event_name": "Stop", "last_assistant_message": "From now on I will ask first."}
    run = subprocess.run(
        [sys.executable, "-I", str(ROOT / "scripts" / "seat_rule_claim_guard.py")],
        input=json.dumps(payload), env={**os.environ, **telemetry_env(collector.url)},
        capture_output=True, text=True,
    )
    assert json.loads(run.stdout)["decision"] == "block"
    got = attrs(collector.wait())
    assert got["guard.layer"] == "rule-claim-guard" and got["guard.rule"] == "uncited-rule-claim"
