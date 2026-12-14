"""Coverage for the feature-retirement skill script's Agent Proxy transport."""
from __future__ import annotations

import importlib.util
import io
from pathlib import Path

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
