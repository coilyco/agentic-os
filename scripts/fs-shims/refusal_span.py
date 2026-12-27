"""One OTLP span per guard refusal, sent so that telemetry never touches the guard.

`emit` does nothing unless an endpoint variable names a collector. Then it
starts a detached child that posts the span and returns at once (COI-5420). Stdlib
only, because the shims run under `python3 -I`. Config, keys and contract:
.agents/skills/tooling-aosguard/references/refusal-telemetry.md
"""

from __future__ import annotations

import json
import os
import secrets
import socket
import subprocess
import sys
import time
import urllib.request

ATTR_ENV = "UMBRA_OTEL_ATTR_ENV"
# umbra's name for the endpoint, which survives a launcher clearing the OTEL_ ones.
FALLBACK_ENV = "UMBRA_OTEL_ENDPOINT"
SEND_TIMEOUT = 3.0
SCOPE = "aos.guard"


def endpoint(env=None) -> str:
    """The traces URL, or an empty string when export is not configured."""
    env = os.environ if env is None else env
    if env.get("OTEL_SDK_DISABLED", "").strip().lower() == "true":
        return ""
    fallback = env.get(FALLBACK_ENV, "").strip()
    # A launcher sets exporter=none for its own telemetry, not for this one.
    if not fallback and env.get("OTEL_TRACES_EXPORTER", "").strip().lower() == "none":
        return ""
    direct = env.get("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "").strip()
    if direct:
        return direct
    base = env.get("OTEL_EXPORTER_OTLP_ENDPOINT", "").strip() or fallback
    return base.rstrip("/") + "/v1/traces" if base else ""


def attrs_from_env(env=None) -> dict[str, str]:
    """Resolve "key=VAR,key=VAR" against the environment, leaving unset ones out."""
    env = os.environ if env is None else env
    out: dict[str, str] = {}
    for pair in env.get(ATTR_ENV, "").split(","):
        key, _, name = pair.strip().partition("=")
        key, name = key.strip(), name.strip()
        value = env.get(name, "").strip() if key and name else ""
        if value:
            out[key] = value
    return out


def _value(value) -> dict:
    if isinstance(value, bool):
        return {"boolValue": value}
    if isinstance(value, int):
        return {"intValue": str(value)}
    return {"stringValue": str(value)}


def _pairs(mapping: dict) -> list[dict]:
    return [{"key": k, "value": _value(v)} for k, v in mapping.items()]


def payload(layer: str, rule: str, tool: str = "", verb: str = "", env=None) -> dict:
    """The OTLP/JSON body for one refusal."""
    env = os.environ if env is None else env
    now = time.time_ns()
    resource = {"service.name": f"aos-guard-{layer}", "host.name": socket.gethostname()}
    resource.update(attrs_from_env(env))
    # One host is one row on a board, whichever source spelled its name (COI-5471).
    resource["host.name"] = resource["host.name"].lower()
    span_attrs = {
        "umbra.verb": ".".join(part for part in (layer, tool, verb) if part),
        "umbra.outcome": "refused",
        "umbra.refused": True,
        "umbra.exit_code": 2,
        "guard.layer": layer,
        "guard.rule": rule,
    }
    if tool:
        span_attrs["guard.tool"] = tool
    if verb:
        span_attrs["guard.verb"] = verb
    span = {
        "traceId": secrets.token_hex(16),
        "spanId": secrets.token_hex(8),
        "name": f"{layer} refused",
        "kind": 1,
        "startTimeUnixNano": str(now),
        "endTimeUnixNano": str(now),
        # A refusal is a successful boundary, so the status stays OK as in umbra.
        "status": {"code": 1},
        "attributes": _pairs(span_attrs),
    }
    return {
        "resourceSpans": [
            {
                "resource": {"attributes": _pairs(resource)},
                "scopeSpans": [{"scope": {"name": SCOPE}, "spans": [span]}],
            }
        ]
    }


def _headers(env) -> dict[str, str]:
    headers = {"Content-Type": "application/json"}
    for pair in env.get("OTEL_EXPORTER_OTLP_HEADERS", "").split(","):
        key, _, value = pair.strip().partition("=")
        if key.strip() and value:
            headers[key.strip()] = value.strip()
    return headers


def _send() -> int:
    """Child entry: post the body on stdin. The result is discarded by design."""
    try:
        url = endpoint()
        if url:
            request = urllib.request.Request(
                url, data=sys.stdin.buffer.read(), headers=_headers(os.environ), method="POST"
            )
            urllib.request.urlopen(request, timeout=SEND_TIMEOUT).close()  # noqa: S310
    except BaseException:  # noqa: BLE001 - telemetry is best effort
        pass
    return 0


def emit(layer: str, rule: str, tool: str = "", verb: str = "") -> None:
    """Record one refusal. Returns at once and never raises."""
    try:
        if not endpoint():
            return
        child = subprocess.Popen(  # noqa: S603
            [sys.executable, "-I", os.path.abspath(__file__), "--send"],
            stdin=subprocess.PIPE,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            start_new_session=True,
            close_fds=True,
        )
        child.stdin.write(json.dumps(payload(layer, rule, tool, verb)).encode())
        child.stdin.close()
    except BaseException:  # noqa: BLE001 - a guard must refuse the same with or without telemetry
        return


def classify(guard: str, reason: str) -> str:
    """A stable rule slug for a free-text refusal reason, so the board groups by rule."""
    for needle, slug in RULES.get(guard, ()):
        if needle in reason:
            return slug
    return "other"


# Ordered: the first needle found in the reason names the rule.
RULES = {
    "git": (
        ("--no-verify", "no-verify"),
        ("hooksPath", "hooks-path"),
        ("alias", "alias"),
        ("--mirror", "mirror"),
        ("mirror remote", "mirror"),
        ("forcing refspec", "force"),
        ("a write to", "config-write"),
        ("-f", "force"),
        ("-n", "no-verify"),
    ),
    "aws": (("delete-parameter", "ssm-delete-parameter"),),
    "kube": (
        ("admin", "admin-credential"),
        ("cannot be read", "unreadable-config"),
        ("role is", "role-gated"),
    ),
    "ssh": (("cannot be read", "unreadable-config"), ("fleet host", "fleet-host-role")),
}


if __name__ == "__main__":
    sys.exit(_send() if sys.argv[1:] == ["--send"] else 0)
