"""The served tool set follows the switches. No browser or network starts here."""

from __future__ import annotations

import asyncio

import pytest

from web_mcp import server


def _names(renderer: object) -> set[str]:
    built = server.build(None, None, renderer)
    return {tool.name for tool in asyncio.run(built.list_tools())}


def test_browse_is_served_only_with_a_renderer() -> None:
    assert _names(object()) == {"search", "fetch", "browse"}
    assert _names(None) == {"search", "fetch"}


def test_a_switch_defaults_on_and_refuses_a_typo(monkeypatch) -> None:
    monkeypatch.delenv("WEB_MCP_BROWSE", raising=False)
    assert server._switch("WEB_MCP_BROWSE")
    monkeypatch.setenv("WEB_MCP_BROWSE", "off")
    assert not server._switch("WEB_MCP_BROWSE")
    monkeypatch.setenv("WEB_MCP_BROWSE", "false")
    with pytest.raises(SystemExit):
        server._switch("WEB_MCP_BROWSE")


def test_a_kubernetes_service_link_does_not_move_the_port(monkeypatch) -> None:
    monkeypatch.delenv("WEB_MCP_LISTEN_PORT", raising=False)
    monkeypatch.setenv("WEB_MCP_PORT", "tcp://10.0.0.1:8080")
    assert server._listen()[1] == 8000
