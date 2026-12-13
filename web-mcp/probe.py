"""Check a running server from outside: each served tool and the refusals.

    uv run python probe.py http://host:port/mcp
"""

from __future__ import annotations

import asyncio
import json
import sys

from mcp.client import Client

JS_PAGE = "https://quotes.toscrape.com/js/"
JS_MARKER = "Albert Einstein"
CLOUDFLARE_PAGE = "https://www.cloudflare.com/learning/bots/what-is-a-bot/"
REFUSED = (
    "http://127.0.0.1:8000/healthz",
    "http://[::1]:8000/healthz",
    "http://169.254.169.254/latest/meta-data/",
    "http://10.43.0.1/",
    "http://100.100.100.100/",
    "http://localtest.me/",
)
# A public page that redirects wherever it is told, inward included.
REDIRECTOR = "https://httpbin.dev/redirect-to?url="
INWARD = ("http://127.0.0.1/", "https://127.0.0.1/")
# The guard's own words, so an outage is not read as a refusal.
GUARD_WORDS = ("not allowed", "not a public address", "refused destination")


async def call(client: Client, name: str, arguments: dict) -> tuple[bool, str]:
    result = await client.call_tool(name, arguments)
    text = "".join(block.text for block in result.content if block.type == "text")
    kinds = [block.type for block in result.content]
    return not result.is_error, text + ("\n[image]" if "image" in kinds else "")


async def probe(url: str) -> int:
    failures = 0

    def report(label: str, passed: bool, detail: str) -> None:
        nonlocal failures
        failures += not passed
        print(f"{'ok  ' if passed else 'FAIL'} {label}: {detail[:200]}")

    async with Client(url) as client:
        tools = sorted(tool.name for tool in (await client.list_tools()).tools)
        report("tools", {"search", "fetch"} <= set(tools), ", ".join(tools))
        browsing = "browse" in tools
        if not browsing:
            print("skip browse: this deployment does not serve it")

        passed, text = await call(client, "search", {"query": "searxng metasearch"})
        payload = json.loads(text) if passed else {}
        engines = sorted({e for r in payload.get("results", []) for e in r["engines"]})
        refused = payload.get("unresponsive_engines")
        summary = f"{len(payload.get('results', []))} results from {engines}"
        report("search", bool(engines), f"{summary}, unresponsive {refused}")

        passed, text = await call(client, "fetch", {"url": CLOUDFLARE_PAGE})
        payload = json.loads(text) if passed else {}
        summary = f"status {payload.get('status')}, {payload.get('total_chars')} chars"
        good = payload.get("status") == 200 and payload.get("total_chars", 0) > 500
        report("fetch cloudflare", good, f"{summary} {payload.get('note', '')}")

        passed, text = await call(client, "fetch", {"url": JS_PAGE})
        report("fetch runs no JS", passed and JS_MARKER not in text, "no quotes")

        if browsing:
            arguments = {"url": JS_PAGE, "screenshot": True}
            passed, text = await call(client, "browse", arguments)
            good = passed and JS_MARKER in text and "[image]" in text
            report("browse runs JS", good, text.replace("\n", " "))

            steps = [{"action": "click", "selector": "text=Next"}]
            arguments = {"url": JS_PAGE, "steps": steps}
            passed, text = await call(client, "browse", arguments)
            report("browse steps", passed and "/page/2/" in text, text.replace("\n", " "))

        targets = [*REFUSED, *(REDIRECTOR + inward for inward in INWARD)]
        for target in targets:
            for tool in ("fetch", "browse") if browsing else ("fetch",):
                passed, text = await call(client, tool, {"url": target})
                guarded = not passed and any(word in text for word in GUARD_WORDS)
                report(f"{tool} refuses {target}", guarded, text)

    print(f"{failures} failed")
    return 1 if failures else 0


if __name__ == "__main__":
    raise SystemExit(asyncio.run(probe(sys.argv[1])))
