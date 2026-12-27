"""What can be seen of the card from here, for a caller deciding whether to run now.

It reads only. It unloads and stops nothing. docs/web-mcp.md says what it cannot see.
"""

from __future__ import annotations

import json
import urllib.request

from comfyui_mcp import comfy as api

# Short, since this runs inside a tool call that a proxy cuts at 60s.
TIMEOUT_SECONDS = 4.0
NOTE = (
    "Free memory is ComfyUI's own reading, which can differ from the card's driver. Games, "
    "the desktop and other programs on that machine also use the card, and this server "
    "cannot list them. Nothing was unloaded or stopped."
)


def _gb(value: int) -> float:
    return round(value / 1e9, 1)


def _ollama_models(base: str) -> dict[str, float] | str:
    """Each model Ollama has on the card and its size, or why that is not known."""
    if not base:
        return "not configured"
    try:
        with urllib.request.urlopen(base.rstrip("/") + "/api/ps", timeout=TIMEOUT_SECONDS) as reply:
            models = json.loads(reply.read()).get("models", [])
        return {model["name"]: _gb(model.get("size_vram", 0)) for model in models}
    except (OSError, ValueError, KeyError):
        return "did not answer"


def report(client: api.Comfy, ollama_url: str) -> dict:
    device = client.system_stats()["devices"][0]
    return {
        "vram_total_gb": _gb(device["vram_total"]),
        "vram_free_gb": _gb(device["vram_free"]),
        "ollama_models_gb": _ollama_models(ollama_url),
        "note": NOTE,
    }
