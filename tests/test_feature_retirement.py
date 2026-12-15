"""Coverage for the feature-retirement skill script's Jev transport."""
from __future__ import annotations

import importlib.util
import io
from pathlib import Path

import pytest

SCRIPT = Path(__file__).resolve().parents[1] / ".agents/skills/tooling-jev-decisions/scripts/feature-retirement.py"
_spec = importlib.util.spec_from_file_location("feature_retirement", SCRIPT)
fr = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(fr)


def test_ask_names_itself_to_agent_proxy(monkeypatch):
    sent = []

    def fake_urlopen(req, timeout):
        sent.append(req.get_header("X-agent-origin"))
        return io.BytesIO(b"{}")

    monkeypatch.setattr(fr.urllib.request, "urlopen", fake_urlopen)
    fr.ask("http://proxy.invalid", {})
    assert sent == ["feature-retirement"]


def test_ask_sends_a_bearer_key_only_when_given(monkeypatch):
    sent = []

    def fake_urlopen(req, timeout):
        sent.append(req.get_header("Authorization"))
        return io.BytesIO(b"{}")

    monkeypatch.setattr(fr.urllib.request, "urlopen", fake_urlopen)
    fr.ask("http://jev.invalid", {}, "test-key")
    fr.ask("http://jev.invalid", {})
    assert sent == ["Bearer test-key", None]


def test_endpoint_prefers_jev_url_and_needs_its_key():
    both = {"JEV_URL": "http://jev.invalid", "JEV_API_KEY": "k", "JEV_PROXY_URL": "http://proxy.invalid"}
    assert fr.endpoint(both) == ("http://jev.invalid", "k")
    assert fr.endpoint({"JEV_PROXY_URL": "http://proxy.invalid", "JEV_API_KEY": "k"}) == ("http://proxy.invalid", None)
    with pytest.raises(SystemExit):
        fr.endpoint({"JEV_URL": "http://jev.invalid"})
